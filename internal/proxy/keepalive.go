package proxy

import (
	"net"
	"time"
)

// defaultKeepAliveIdle is the TCP keep-alive idle time hardcoded to 15 seconds.
// Linux default tcp_keepalive_intvl=75s and tcp_keepalive_probes=9 give:
// 15 + 75x9 = 690s total before disconnect, covering common NAT timeouts (60-300s).
const defaultKeepAliveIdle = 15 * time.Second

// keepAliveListener wraps a net.Listener and enables TCP keep-alive on every
// accepted connection.
type keepAliveListener struct {
	net.Listener
	idle time.Duration
}

// Accept calls the underlying Listener.Accept, then enables TCP keep-alive
// on the returned connection if it is a *net.TCPConn.
func (l *keepAliveListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetKeepAlive(true)
		tc.SetKeepAlivePeriod(l.idle)
	}
	return conn, nil
}
