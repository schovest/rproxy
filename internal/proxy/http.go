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
	stats  ProxyStats
	wg     sync.WaitGroup
}

func (p *HTTPProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *HTTPProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *HTTPProxy) Serve(ctx context.Context, listener net.Listener) error {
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
		p.stats.IncConn()
		p.stats.IncTotal()
		defer p.stats.DecConn()
		if r.ContentLength > 0 {
			p.stats.AddBytesIn(r.ContentLength)
		}
		r = withPublicOrigin(r, requestOrigin(r))
		rp.ServeHTTP(w, r)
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

	logger.Infof(p.Name, "HTTP proxy started: %s -> %s", p.LocalAddr, p.Upstream)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *HTTPProxy) Close() error {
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
