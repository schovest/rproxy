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

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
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

		// Accept client WS connection (skip origin check — same-origin
		// policy is the upstream service's responsibility, not the proxy's)
		clientConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			logger.Warnf(p.Name, "ws accept: %v", err)
			return
		}
		defer clientConn.CloseNow()

		// Build upstream URL with client path
		targetURL := buildWSUpstreamURL(upstreamURL, r.URL)

		// Dial upstream WS connection
		upstreamConn, _, err := websocket.Dial(ctx, targetURL, dialOpts)
		if err != nil {
			logger.Warnf(p.Name, "ws dial %s: %v", targetURL, err)
			return
		}
		defer upstreamConn.CloseNow()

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

	p.server = &http.Server{Handler: handler}

	go func() {
		<-ctx.Done()
		p.server.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	logger.Infof(p.Name, "WS proxy started: %s -> %s", p.LocalAddr, p.Upstream)
	if err := p.server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *WSProxy) Close() error {
	if p.server != nil {
		err := p.server.Close()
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
