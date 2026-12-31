package proxy

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"rproxy/internal/logger"
	"rproxy/internal/plugin"
)

// udpMaxSessions bounds the number of tracked client sessions so a spoofed
// source flood cannot grow clientMap (and the upstream sockets it owns) without
// limit.
var udpMaxSessions = 1024

// udpSessionIdleTimeout closes the upstream socket of a silent client.
var udpSessionIdleTimeout = 60 * time.Second

type UDPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	stats ProxyStats
	wg    sync.WaitGroup

	mu     sync.Mutex
	conn   *net.UDPConn
	closed bool

	clientMap   map[string]*udpSession
	clientMapMu sync.Mutex
}

type udpSession struct {
	remoteConn *net.UDPConn
}

func (p *UDPProxy) ConnCount() int64 {
	return p.stats.ConnCount()
}

func (p *UDPProxy) Stats() ProxyStatsSnapshot {
	return p.stats.Snapshot()
}

func (p *UDPProxy) Serve(ctx context.Context, conn *net.UDPConn) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		conn.Close()
		return nil
	}
	p.conn = conn
	p.clientMap = make(map[string]*udpSession)
	p.mu.Unlock()

	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	logger.Infof(p.Name, "UDP proxy started: %s -> %s", p.LocalAddr, p.RemoteAddr)

	buf := make([]byte, 65535)
	for {
		n, clientAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return fmt.Errorf("udp read: %w", err)
			}
		}

		data := make([]byte, n)
		copy(data, buf[:n])
		p.handlePacket(ctx, conn, clientAddr, data)
	}
}

// handlePacket forwards one datagram synchronously. Handling packets inline
// keeps the goroutine count independent of incoming packet rate; only the
// per-session upstream reader runs in its own goroutine.
func (p *UDPProxy) handlePacket(ctx context.Context, localConn *net.UDPConn, clientAddr *net.UDPAddr, data []byte) {
	key := clientAddr.String()

	p.clientMapMu.Lock()
	session := p.clientMap[key]
	if session == nil {
		if len(p.clientMap) >= udpMaxSessions {
			p.clientMapMu.Unlock()
			logger.Warnf(p.Name, "udp session limit (%d) reached; dropping packet from %s", udpMaxSessions, key)
			return
		}
		remoteAddr, err := net.ResolveUDPAddr("udp", p.RemoteAddr)
		if err != nil {
			p.clientMapMu.Unlock()
			logger.Warnf(p.Name, "resolve remote: %v", err)
			return
		}
		remoteConn, err := net.DialUDP("udp", nil, remoteAddr)
		if err != nil {
			p.clientMapMu.Unlock()
			logger.Warnf(p.Name, "dial remote: %v", err)
			return
		}
		session = &udpSession{remoteConn: remoteConn}
		p.clientMap[key] = session
		p.stats.IncConn()
		p.stats.IncTotal()

		p.wg.Add(1)
		go p.readFromUpstream(localConn, clientAddr, session, key)
	}
	p.clientMapMu.Unlock()

	// ConnCount tracks live sessions, so count once per session.
	if _, err := session.remoteConn.Write(data); err != nil {
		logger.Warnf(p.Name, "udp write upstream: %v", err)
		return
	}
	p.stats.AddBytesIn(int64(len(data)))
}

func (p *UDPProxy) readFromUpstream(localConn *net.UDPConn, clientAddr *net.UDPAddr, session *udpSession, key string) {
	defer p.wg.Done()
	defer p.stats.DecConn()

	buf := make([]byte, 65535)
	for {
		session.remoteConn.SetReadDeadline(time.Now().Add(udpSessionIdleTimeout))
		n, err := session.remoteConn.Read(buf)
		if err != nil {
			break
		}
		localConn.WriteToUDP(buf[:n], clientAddr)
		p.stats.AddBytesOut(int64(n))
	}

	session.remoteConn.Close()
	p.clientMapMu.Lock()
	if cur, ok := p.clientMap[key]; ok && cur == session {
		delete(p.clientMap, key)
	}
	p.clientMapMu.Unlock()
}

// Close shuts down the listener, every upstream session socket, and waits for
// the session readers to exit. The wait is bounded by the socket close: the
// readers block in Read, not in a timeout.
func (p *UDPProxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		p.wg.Wait()
		return nil
	}
	p.closed = true
	conn := p.conn
	p.mu.Unlock()

	p.clientMapMu.Lock()
	for key, session := range p.clientMap {
		session.remoteConn.Close()
		delete(p.clientMap, key)
	}
	p.clientMapMu.Unlock()

	var err error
	if conn != nil {
		err = conn.Close()
	}
	p.wg.Wait()
	return err
}
