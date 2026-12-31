package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"rproxy/internal/logger"
	"rproxy/internal/plugin"
)

type HTTPProxy struct {
	Name          string
	LocalAddr     string
	Upstream      string
	Plugins       *plugin.Chain
	Transport     *http.Transport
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

func (p *HTTPProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *HTTPProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

// httpReadHeaderTimeout bounds how long a client may take to send request
// headers; without it a stalled client holds a goroutine and an fd forever.
var httpReadHeaderTimeout = 10 * time.Second

func (p *HTTPProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.mu.Lock()
	if p.closed {
		// Close ran before Serve: release the listener instead of leaking it.
		p.mu.Unlock()
		listener.Close()
		return nil
	}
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

	target, err := url.Parse(p.Upstream)
	if err != nil {
		return err
	}

	rp := httputil.NewSingleHostReverseProxy(target)
	rp.Director = nil // Rewrite replaces the default Director.
	rp.Rewrite = func(pr *httputil.ProxyRequest) {
		req := pr.Out
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host
		if target.Path != "" && target.Path != "/" {
			req.URL.Path = singleJoiningSlash(target.Path, req.URL.Path)
			req.URL.RawPath = singleJoiningSlash(target.RawPath, req.URL.RawPath)
		}
		// Keep the upstream's own query (API keys, versions) and append the
		// client's on top of it.
		if target.RawQuery != "" {
			if req.URL.RawQuery != "" {
				req.URL.RawQuery = target.RawQuery + "&" + req.URL.RawQuery
			} else {
				req.URL.RawQuery = target.RawQuery
			}
		}

		// The Rewrite path strips forwarding headers; preserve exactly what
		// the client sent (no automatic X-Forwarded-For append).
		copyForwardingHeaders(req.Header, pr.In.Header)

		public := requestOrigin(pr.In)
		upstream := upstreamHTTPOrigin(target)
		if p.Rewrite.Referer {
			rewriteHeaderValues(req.Header, "Referer", func(v string) string {
				return rewriteRefererValue(v, public, upstream)
			})
		}
		if p.Rewrite.Origin {
			rewriteHeaderValues(req.Header, "Origin", func(v string) string {
				return rewriteOriginValue(v, public, upstream)
			})
		}
	}

	if p.Transport != nil {
		rp.Transport = p.Transport
	} else {
		keepAliveIdle := time.Duration(0)
		if p.KeepAlive {
			keepAliveIdle = p.KeepAliveIdle
			if keepAliveIdle == 0 {
				keepAliveIdle = defaultKeepAliveIdle
			}
		}
		transport := &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
		}
		if p.Dialer != nil {
			transport.DialContext = dialContext(p.Dialer)
		} else {
			transport.DialContext = (&net.Dialer{
				KeepAlive: keepAliveIdle,
			}).DialContext
		}
		rp.Transport = transport
	}

	rp.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.Warnf(p.Name, "http upstream %s: %v", p.Upstream, err)
		w.WriteHeader(http.StatusBadGateway)
	}

	rp.ModifyResponse = func(resp *http.Response) error {
		if resp.ContentLength > 0 {
			p.stats.AddBytesOut(resp.ContentLength)
		}
		if public := publicOriginFromContext(resp.Request); public != nil && public.Host != "" {
			if p.Rewrite.Location {
				rewriteLocationHeaders(resp.Header, target, public)
			}
			if p.Rewrite.Cookie {
				rewriteSetCookieHeaders(resp.Header, public)
			}
		}
		return nil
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
		if r.ContentLength > 0 {
			p.stats.AddBytesIn(r.ContentLength)
		}
		r = withPublicOrigin(r, requestOrigin(r))
		rp.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: httpReadHeaderTimeout,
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

	logger.Infof(p.Name, "HTTP proxy started: %s -> %s", p.LocalAddr, p.Upstream)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Close stops the listener and in-flight requests and waits for the handlers
// to unwind. It is safe to call more than once and before Serve.
func (p *HTTPProxy) Close() error {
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

// singleJoiningSlash joins two URL paths with a single slash.
func singleJoiningSlash(a, b string) string {
	aSlash := strings.HasSuffix(a, "/")
	bSlash := strings.HasPrefix(b, "/")
	switch {
	case aSlash && bSlash:
		return a + b[1:]
	case !aSlash && !bSlash:
		return a + "/" + b
	}
	return a + b
}
