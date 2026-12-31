package proxy

import (
	"context"
	"net"
	"testing"
	"time"
)

func startUDPProxy(t *testing.T, p *UDPProxy, upstreamAddr string) (addr string) {
	t.Helper()
	udpAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		t.Fatal(err)
	}
	p.LocalAddr = conn.LocalAddr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Serve(ctx, conn)
	}()
	t.Cleanup(func() {
		cancel()
		p.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	})
	return conn.LocalAddr().String()
}

func udpEchoServer(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], addr)
		}
	}()
	return conn.LocalAddr().String()
}

// Close must not wait for the upstream read deadline when sessions are active.
func TestUDPProxyCloseTerminatesActiveSessions(t *testing.T) {
	upstream := udpEchoServer(t)
	p := &UDPProxy{Name: "udp", RemoteAddr: upstream}
	addr := startUDPProxy(t, p, upstream)

	client, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	if _, err := client.Read(buf); err != nil {
		t.Fatalf("no echo through proxy: %v", err)
	}

	start := time.Now()
	p.Close()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("UDPProxy.Close took %v with an active session", elapsed)
	}
}

// ConnCount reports live sessions, not in-flight packets.
func TestUDPProxyConnCountCountsSessions(t *testing.T) {
	upstream := udpEchoServer(t)
	p := &UDPProxy{Name: "udp", RemoteAddr: upstream}
	addr := startUDPProxy(t, p, upstream)

	client, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	for i := 0; i < 3; i++ {
		client.Write([]byte("ping"))
		waitAtMost(t, 2*time.Second, "echo", func() error {
			client.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
			buf := make([]byte, 64)
			_, err := client.Read(buf)
			return err
		})
	}

	if got := p.ConnCount(); got != 1 {
		t.Fatalf("ConnCount = %d, want 1 session", got)
	}
}

// A capped clientMap drops new sources instead of growing without bound.
func TestUDPProxySessionLimit(t *testing.T) {
	old := udpMaxSessions
	udpMaxSessions = 1
	defer func() { udpMaxSessions = old }()

	upstream := udpEchoServer(t)
	p := &UDPProxy{Name: "udp", RemoteAddr: upstream}
	addr := startUDPProxy(t, p, upstream)

	first, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	first.Write([]byte("ping"))
	waitAtMost(t, 2*time.Second, "first echo", func() error {
		first.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		_, err := first.Read(make([]byte, 64))
		return err
	})

	second, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	second.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	second.Write([]byte("ping"))
	if _, err := second.Read(make([]byte, 64)); err == nil {
		t.Fatal("second source was served despite the session cap")
	}

	// The first session must keep working.
	first.Write([]byte("ping"))
	waitAtMost(t, 2*time.Second, "first echo after cap", func() error {
		first.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		_, err := first.Read(make([]byte, 64))
		return err
	})
}
