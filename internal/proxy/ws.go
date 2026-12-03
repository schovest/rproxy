package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"nhooyr.io/websocket"

	"rproxy/internal/logger"
	"rproxy/internal/plugin"
)

type WSProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain

	KeepAlive     bool
	KeepAliveIdle time.Duration
	Dialer        ProxyDialer
	Rewrite       RewriteConfig

	mu     sync.Mutex
	server *http.Server
	stats  ProxyStats
	wg     sync.WaitGroup
}

func (p *WSProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *WSProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *WSProxy) Serve(ctx context.Context, listener net.Listener) error {
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		listener = &keepAliveListener{Listener: listener, idle: idle}
	}

	upstreamURL, err := url.Parse(p.Upstream)
	if err != nil {
		return err
	}

	var dialOpts *websocket.DialOptions
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		dialOpts = &websocket.DialOptions{
			HTTPClient: &http.Client{
				Transport: &http.Transport{
					DialContext: (&net.Dialer{
						KeepAlive: idle,
					}).DialContext,
					TLSClientConfig: &tls.Config{
						MinVersion: tls.VersionTLS12,
					},
				},
			},
		}
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.stats.IncConn()
		p.stats.IncTotal()
		defer p.stats.DecConn()

		p.wg.Add(1)
		defer p.wg.Done()

		// Build upstream URL with client path.
		targetURL := buildWSUpstreamURL(upstreamURL, r.URL)

		// Forward the client handshake headers when transparency is enabled.
		opts := dialOpts
		if p.Rewrite.WSHeaders {
			if opts == nil {
				opts = &websocket.DialOptions{}
			} else {
				cloned := *opts
				opts = &cloned
			}
			opts.HTTPHeader = buildWSHandshakeHeaders(r, upstreamURL, p.Rewrite)
			opts.Subprotocols = parseWSSubprotocols(r.Header)
		}

		// Dial the upstream first so the selected subprotocol and any
		// upstream handshake cookies are known before accepting the client.
		upstreamConn, upstreamResp, err := websocket.Dial(ctx, targetURL, opts)
		if err != nil {
			logger.Warnf(p.Name, "ws dial %s: %v", targetURL, err)
			http.Error(w, "upstream websocket unavailable", http.StatusBadGateway)
			return
		}
		defer upstreamConn.CloseNow()

		public := requestOrigin(r)
		forwardWSSetCookies(w.Header(), upstreamResp, p.Rewrite.Cookie, public)

		// Accept client WS connection (skip origin check — same-origin
		// policy is the upstream service's responsibility, not the proxy's).
		// Echo the upstream-selected subprotocol back to the client.
		acceptOpts := &websocket.AcceptOptions{InsecureSkipVerify: true}
		if subprotocol := upstreamConn.Subprotocol(); subprotocol != "" {
			acceptOpts.Subprotocols = []string{subprotocol}
		}
		clientConn, err := websocket.Accept(w, r, acceptOpts)
		if err != nil {
			logger.Warnf(p.Name, "ws accept: %v", err)
			return
		}
		defer clientConn.CloseNow()

		// Bidirectional message proxy
		var proxyWg sync.WaitGroup
		proxyWg.Add(2)

		go func() {
			defer proxyWg.Done()
			defer upstreamConn.Close(websocket.StatusNormalClosure, "")
			for {
				msgType, msg, err := clientConn.Read(ctx)
				if err != nil {
					break
				}
				if err := upstreamConn.Write(ctx, msgType, msg); err != nil {
					break
				}
				p.stats.AddBytesIn(int64(len(msg)))
			}
		}()

		go func() {
			defer proxyWg.Done()
			defer clientConn.Close(websocket.StatusNormalClosure, "")
			for {
				msgType, msg, err := upstreamConn.Read(ctx)
				if err != nil {
					break
				}
				if err := clientConn.Write(ctx, msgType, msg); err != nil {
					break
				}
				p.stats.AddBytesOut(int64(len(msg)))
			}
		}()

		proxyWg.Wait()
	})

	srv := &http.Server{Handler: handler}
	p.mu.Lock()
	p.server = srv
	p.mu.Unlock()

	go func() {
		<-ctx.Done()
		srv.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	logger.Infof(p.Name, "WS proxy started: %s -> %s", p.LocalAddr, p.Upstream)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *WSProxy) Close() error {
	p.mu.Lock()
	srv := p.server
	p.mu.Unlock()
	if srv != nil {
		err := srv.Close()
		p.wg.Wait()
		return err
	}
	return nil
}

func buildWSUpstreamURL(upstream *url.URL, clientURL *url.URL) string {
	var buf strings.Builder
	buf.WriteString(upstream.Scheme)
	buf.WriteString("://")
	buf.WriteString(upstream.Host)
	if upstream.Path != "" && upstream.Path != "/" {
		buf.WriteString(singleJoiningSlash(upstream.Path, clientURL.Path))
	} else {
		buf.WriteString(clientURL.Path)
	}
	if clientURL.RawQuery != "" {
		buf.WriteByte('?')
		buf.WriteString(clientURL.RawQuery)
	}
	return buf.String()
}

var (
	wsHopByHopHeaders = map[string]bool{
		"connection":          true,
		"proxy-connection":    true,
		"keep-alive":          true,
		"proxy-authenticate":  true,
		"proxy-authorization": true,
		"te":                  true,
		"trailer":             true,
		"transfer-encoding":   true,
		"upgrade":             true,
	}

	wsHandshakeHeaders = map[string]bool{
		"sec-websocket-key":        true,
		"sec-websocket-version":    true,
		"sec-websocket-accept":     true,
		"sec-websocket-extensions": true,
		"sec-websocket-protocol":   true,
	}

	wsContentHeaders = map[string]bool{
		"content-length":   true,
		"content-type":     true,
		"content-encoding": true,
	}
)

// buildWSHandshakeHeaders copies the client's handshake headers for the
// upstream request, skipping hop-by-hop, content, and WebSocket handshake
// headers. Referer/Origin are rewritten when enabled.
func buildWSHandshakeHeaders(r *http.Request, upstream *url.URL, rewrite RewriteConfig) http.Header {
	skipped := make(map[string]bool, len(wsHopByHopHeaders)+4)
	for name := range wsHopByHopHeaders {
		skipped[name] = true
	}
	for _, value := range r.Header.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			name = strings.ToLower(strings.TrimSpace(name))
			if name != "" {
				skipped[name] = true
			}
		}
	}

	out := make(http.Header, len(r.Header))
	for name, values := range r.Header {
		lower := strings.ToLower(name)
		if skipped[lower] || wsHandshakeHeaders[lower] || wsContentHeaders[lower] {
			continue
		}
		out[name] = append([]string(nil), values...)
	}

	public := requestOrigin(r)
	upstreamHTTP := upstreamHTTPOrigin(upstream)
	if rewrite.Referer {
		rewriteHeaderValues(out, "Referer", func(v string) string {
			return rewriteRefererValue(v, public, upstreamHTTP)
		})
	}
	if rewrite.Origin {
		rewriteHeaderValues(out, "Origin", func(v string) string {
			return rewriteOriginValue(v, public, upstreamHTTP)
		})
	}
	return out
}

func parseWSSubprotocols(h http.Header) []string {
	var out []string
	for _, value := range h.Values("Sec-WebSocket-Protocol") {
		for _, protocol := range strings.Split(value, ",") {
			protocol = strings.TrimSpace(protocol)
			if protocol != "" {
				out = append(out, protocol)
			}
		}
	}
	return out
}

func forwardWSSetCookies(dst http.Header, resp *http.Response, rewrite bool, public *url.URL) {
	if resp == nil {
		return
	}
	for _, value := range resp.Header.Values("Set-Cookie") {
		if rewrite {
			value = rewriteSetCookieValue(value, public)
		}
		dst.Add("Set-Cookie", value)
	}
}
