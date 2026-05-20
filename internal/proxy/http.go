package proxy

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"rproxy/internal/plugin"
)

type HTTPProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain
	Transport *http.Transport

	server    *http.Server
	connCount atomic.Int64
	wg        sync.WaitGroup
}

func (p *HTTPProxy) ConnCount() int64 {
	return p.connCount.Load()
}

func (p *HTTPProxy) Serve(ctx context.Context, listener net.Listener) error {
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
		rp.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
		}
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.connCount.Add(1)
		defer p.connCount.Add(-1)
		rp.ServeHTTP(w, r)
	})

	p.server = &http.Server{Handler: handler}

	go func() {
		<-ctx.Done()
		p.server.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	log.Printf("[%s] HTTP proxy started: %s -> %s", p.Name, p.LocalAddr, p.Upstream)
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
