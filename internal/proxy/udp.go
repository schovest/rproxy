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

type UDPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	conn      *net.UDPConn
	stats     ProxyStats
	wg        sync.WaitGroup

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
	p.conn = conn
	p.clientMap = make(map[string]*udpSession)

	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	logger.Infof(p.Name, "UDP proxy started: %s -> %s", p.LocalAddr, p.RemoteAddr)

	buf := make([]byte, 65535)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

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

		p.stats.IncConn()
		p.stats.IncTotal()
		p.wg.Add(1)
		go p.handlePacket(ctx, conn, clientAddr, data)
	}
}

func (p *UDPProxy) handlePacket(ctx context.Context, localConn *net.UDPConn, clientAddr *net.UDPAddr, data []byte) {
	defer p.wg.Done()
	defer p.stats.DecConn()

	key := clientAddr.String()

	p.clientMapMu.Lock()
	session, exists := p.clientMap[key]
	if !exists {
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
		session = &udpSession{
			remoteConn: remoteConn,
		}
		p.clientMap[key] = session

		go p.readFromUpstream(localConn, clientAddr, remoteConn, key)
	}
	p.clientMapMu.Unlock()

	if _, err := session.remoteConn.Write(data); err != nil {
		logger.Warnf(p.Name, "udp write upstream: %v", err)
	} else {
		p.stats.AddBytesIn(int64(len(data)))
	}
}

func (p *UDPProxy) readFromUpstream(localConn *net.UDPConn, clientAddr *net.UDPAddr, remoteConn *net.UDPConn, key string) {
	buf := make([]byte, 65535)
	for {
		remoteConn.SetReadDeadline(time.Now().Add(60 * time.Second))
		n, err := remoteConn.Read(buf)
		if err != nil {
			break
		}
		localConn.WriteToUDP(buf[:n], clientAddr)
		p.stats.AddBytesOut(int64(n))

		p.clientMapMu.Lock()
		// session exists: read deadline is still active
		p.clientMapMu.Unlock()
	}

	remoteConn.Close()
	p.clientMapMu.Lock()
	delete(p.clientMap, key)
	p.clientMapMu.Unlock()
}

// Close shuts down the listener and waits for all active packet handlers to drain.
// Note: readFromUpstream goroutines are not tracked by the WaitGroup. In a race
// where handlePacket creates a new session between Close() clearing clientMap and
// Close() calling wg.Wait(), the readFromUpstream goroutine may outlive Close() for
// up to its 60-second read deadline. This is an accepted bounded leak.
func (p *UDPProxy) Close() error {
	p.clientMapMu.Lock()
	for key, session := range p.clientMap {
		session.remoteConn.Close()
		delete(p.clientMap, key)
	}
	p.clientMapMu.Unlock()

	if p.conn != nil {
		err := p.conn.Close()
		p.wg.Wait()
		return err
	}
	return nil
}
