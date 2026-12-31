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
	cancel context.CancelFunc
	closed bool
	stats  ProxyStats
	wg     sync.WaitGroup
}

const (
	// dialTimeout bounds upstream TCP connect + TLS + WebSocket handshake, so
	// a black-holed upstream cannot pin a handler (and therefore Close) forever.
	dialTimeout = 10 * time.Second
	// wsReadLimit is the per-message ceiling for relayed frames. The library
	// default is 32 KiB, which silently closes the connection on larger frames.
	wsReadLimit = 32 << 20
)

// wsReadHeaderTimeout bounds the handshake header phase; without it a stalled
// client holds a goroutine and an fd forever.
var wsReadHeaderTimeout = 10 * time.Second

func (p *WSProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *WSProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *WSProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.mu.Lock()
	if p.closed {
		// Close ran before Serve: release the listener instead of leaking it.
		p.mu.Unlock()
		listener.Close()
		return nil
	}
	// Per-proxy context: Close cancels it so in-flight dials and websocket
	// reads abort instead of keeping Close blocked.
	ctx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.mu.Unlock()
	defer cancel()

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

	idle := p.KeepAliveIdle
	if idle == 0 {
		idle = defaultKeepAliveIdle
	}
	dialFunc := func(dctx context.Context, network, addr string) (net.Conn, error) {
		dctx, cancel := context.WithTimeout(dctx, dialTimeout)
		defer cancel()
		if p.Dialer != nil {
			if cd, ok := p.Dialer.(interface {
				DialContext(context.Context, string, string) (net.Conn, error)
			}); ok {
				return cd.DialContext(dctx, network, addr)
			}
			return p.Dialer.Dial(network, addr)
		}
		d := &net.Dialer{KeepAlive: -1}
		if p.KeepAlive {
			d.KeepAlive = idle
		}
		return d.DialContext(dctx, network, addr)
	}
	// The rule-level/global upstream proxy must apply to WS rules too.
	dialOpts := &websocket.DialOptions{
		HTTPClient: &http.Client{
			Transport: &http.Transport{
				DialContext: dialFunc,
				TLSClientConfig: &tls.Config{
					MinVersion: tls.VersionTLS12,
				},
			},
		},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			http.Error(w, "proxy shutting down", http.StatusServiceUnavailable)
			return
		}
		p.wg.Add(1)
		p.mu.Unlock()
		defer p.wg.Done()

		p.stats.IncConn()
		p.stats.IncTotal()
		defer p.stats.DecConn()

		// Build upstream URL with client path.
		targetURL := buildWSUpstreamURL(upstreamURL, r.URL)

		// Forward the client handshake headers when transparency is enabled.
		opts := *dialOpts
		if p.Rewrite.WSHeaders {
			opts.HTTPHeader = buildWSHandshakeHeaders(r, upstreamURL, p.Rewrite)
			opts.Subprotocols = parseWSSubprotocols(r.Header)
		}

		// Dial the upstream first so the selected subprotocol and any
		// upstream handshake cookies are known before accepting the client.
		dialCtx, dialCancel := context.WithTimeout(ctx, dialTimeout)
		upstreamConn, upstreamResp, err := websocket.Dial(dialCtx, targetURL, &opts)
		dialCancel()
		if err != nil {
			logger.Warnf(p.Name, "ws dial %s: %v", targetURL, err)
			http.Error(w, "upstream websocket unavailable", http.StatusBadGateway)
			return
		}
		defer upstreamConn.CloseNow()
		// Raise the per-message ceiling on both legs; a proxy must not be the
		// component that caps payload size.
		upstreamConn.SetReadLimit(wsReadLimit)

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
		clientConn.SetReadLimit(wsReadLimit)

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

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: wsReadHeaderTimeout,
	}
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

// Close stops the HTTP server and aborts in-flight handlers. Hijacked
// WebSocket connections are not tracked by http.Server, so cancelling the
// proxy context is what unblocks their reads; only then can wg.Wait return.
func (p *WSProxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		p.wg.Wait()
		return nil
	}
	p.closed = true
	srv := p.server
	cancel := p.cancel
	p.server = nil
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	var err error
	if srv != nil {
		err = srv.Close()
	}
	p.wg.Wait()
	return err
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
	query := upstream.RawQuery
	if clientURL.RawQuery != "" {
		if query != "" {
			query += "&"
		}
		query += clientURL.RawQuery
	}
	if query != "" {
		buf.WriteByte('?')
		buf.WriteString(query)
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
