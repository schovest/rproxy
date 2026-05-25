package proxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"rproxy/internal/logger"
	"rproxy/internal/plugin"
)

type TCPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	KeepAlive     bool
	KeepAliveIdle time.Duration
	Dialer        ProxyDialer

	listener  net.Listener
	stats     ProxyStats
	wg        sync.WaitGroup
}

func (p *TCPProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *TCPProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *TCPProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.listener = listener
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		listener = &keepAliveListener{Listener: listener, idle: idle}
	}
	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	logger.Infof(p.Name, "TCP proxy started: %s -> %s", p.LocalAddr, p.RemoteAddr)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return fmt.Errorf("accept: %w", err)
			}
		}

		p.wg.Add(1)
		go p.handleConn(ctx, conn)
	}
}

func (p *TCPProxy) handleConn(ctx context.Context, local net.Conn) {
	defer p.wg.Done()
	defer local.Close()

	p.stats.IncConn()
	p.stats.IncTotal()
	defer p.stats.DecConn()

	var upstream net.Conn
	var err error
	if p.Dialer != nil {
		upstream, err = p.Dialer.Dial("tcp", p.RemoteAddr)
	} else {
		upstream, err = net.Dial("tcp", p.RemoteAddr)
	}
	if err != nil {
		logger.Warnf(p.Name, "upstream dial %s: %v", p.RemoteAddr, err)
		return
	}
	defer upstream.Close()
	if p.KeepAlive {
		if tc, ok := upstream.(*net.TCPConn); ok {
			idle := p.KeepAliveIdle
			if idle == 0 {
				idle = defaultKeepAliveIdle
			}
			tc.SetKeepAlive(true)
			tc.SetKeepAlivePeriod(idle)
		}
	}

	if err := p.Plugins.OnConnect(local.RemoteAddr(), upstream.RemoteAddr()); err != nil {
		logger.Warnf(p.Name, "plugin OnConnect: %v", err)
		return
	}
	defer func() {
		p.Plugins.OnClose(local.RemoteAddr(), upstream.RemoteAddr(), nil)
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		select {
		case <-ctx.Done():
			local.Close()
			upstream.Close()
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer cancel()
		n, err := copyCount(upstream, local, &p.stats, "in")
		if err != nil && err != io.EOF {
			logger.Warnf(p.Name, "copy local->upstream: %v (bytes=%d)", err, n)
		}
	}()

	go func() {
		defer wg.Done()
		defer cancel()
		n, err := copyCount(local, upstream, &p.stats, "out")
		if err != nil && err != io.EOF {
			logger.Warnf(p.Name, "copy upstream->local: %v (bytes=%d)", err, n)
		}
	}()

	wg.Wait()
}

// Close shuts down the listener and waits for all active connections to drain.
func (p *TCPProxy) Close() error {
	if p.listener != nil {
		err := p.listener.Close()
		p.wg.Wait()
		return err
	}
	return nil
}
