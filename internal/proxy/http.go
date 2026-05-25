package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
	"sync"

	"rproxy/internal/logger"
	"rproxy/internal/plugin"
)

type HTTPProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain
	Transport     *http.Transport
	KeepAlive     bool
	KeepAliveIdle time.Duration
	Dialer        ProxyDialer

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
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
	rp.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host
		if target.Path != "" && target.Path != "/" {
			req.URL.Path = singleJoiningSlash(target.Path, req.URL.Path)
			req.URL.RawPath = singleJoiningSlash(target.RawPath, req.URL.RawPath)
		}
		if _, ok := req.Header["User-Agent"]; !ok {
			req.Header.Set("User-Agent", "")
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
		return nil
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.stats.IncConn()
		p.stats.IncTotal()
		defer p.stats.DecConn()
		if r.ContentLength > 0 {
			p.stats.AddBytesIn(r.ContentLength)
		}
		rp.ServeHTTP(w, r)
	})

	p.server = &http.Server{Handler: handler}

	go func() {
		<-ctx.Done()
		p.server.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	logger.Infof(p.Name, "HTTP proxy started: %s -> %s", p.LocalAddr, p.Upstream)
	if err := p.server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *HTTPProxy) Close() error {
	if p.server != nil {
		err := p.server.Close()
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
