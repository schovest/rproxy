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

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
	closed   bool
	stats    ProxyStats
	wg       sync.WaitGroup
}

func (p *TCPProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *TCPProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *TCPProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.mu.Lock()
	if p.closed {
		// Close ran before Serve: release the listener instead of leaking the
		// port and blocking forever on Accept.
		p.mu.Unlock()
		listener.Close()
		return nil
	}
	p.listener = listener
	if p.conns == nil {
		p.conns = make(map[net.Conn]struct{})
	}
	p.mu.Unlock()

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

		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			conn.Close()
			return nil
		}
		p.conns[conn] = struct{}{}
		p.wg.Add(1)
		p.mu.Unlock()
		go p.handleConn(ctx, conn)
	}
}

func (p *TCPProxy) handleConn(ctx context.Context, local net.Conn) {
	defer p.wg.Done()
	defer func() {
		p.mu.Lock()
		delete(p.conns, local)
		p.mu.Unlock()
	}()
	defer local.Close()

	p.stats.IncConn()
	p.stats.IncTotal()
	defer p.stats.DecConn()

	upstream, err := dialContext(p.Dialer)(ctx, "tcp", p.RemoteAddr)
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
		n, err := copyCount(upstream, local, &p.stats, "in")
		if err != nil && err != io.EOF {
			logger.Warnf(p.Name, "copy local->upstream: %v (bytes=%d)", err, n)
		}
		// Half-close instead of tearing down both directions: the upstream may
		// still owe us a reply after the client finished sending.
		closeWrite(upstream)
	}()

	go func() {
		defer wg.Done()
		n, err := copyCount(local, upstream, &p.stats, "out")
		if err != nil && err != io.EOF {
			logger.Warnf(p.Name, "copy upstream->local: %v (bytes=%d)", err, n)
		}
		closeWrite(local)
	}()

	wg.Wait()
}

// closeWrite half-closes a connection when the transport supports it so the
// peer keeps the chance to deliver an in-flight reply. Non-stream transports
// fall back to a full close.
func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
		return
	}
	c.Close()
}

// Close shuts down the listener, terminates every live connection so in-flight
// copies unblock, and waits for the handlers to finish. It is safe to call more
// than once and before Serve.
func (p *TCPProxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		p.wg.Wait()
		return nil
	}
	p.closed = true
	ln := p.listener
	p.listener = nil
	conns := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		conns = append(conns, c)
	}
	p.mu.Unlock()

	var err error
	if ln != nil {
		err = ln.Close()
	}
	for _, c := range conns {
		c.Close()
	}
	p.wg.Wait()
	return err
}
