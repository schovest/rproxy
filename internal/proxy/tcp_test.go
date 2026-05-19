package proxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestTCPProxy(t *testing.T) {
	// Start an echo server as the remote upstream
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			conn, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				io.Copy(c, c)
				c.Close()
			}(conn)
		}
	}()

	// Start rproxy TCP listener
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		Name:       "test-tcp",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	// Connect client to rproxy, send data, verify echo
	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	msg := "hello rproxy"
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatal(err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	if string(buf[:n]) != msg {
		t.Errorf("got %q, want %q", string(buf[:n]), msg)
	}
}

func TestTCPProxyMultipleConnections(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			conn, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				io.Copy(c, c)
				c.Close()
			}(conn)
		}
	}()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		Name:       "test-tcp-multi",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	// Open multiple concurrent connections
	done := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func() {
			conn, err := net.Dial("tcp", local.Addr().String())
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()

			msg := "ping"
			conn.Write([]byte(msg))
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 1024)
			n, err := conn.Read(buf)
			if err != nil {
				done <- err
				return
			}
			if string(buf[:n]) != msg {
				done <- fmt.Errorf("data mismatch: got %q, want %q", string(buf[:n]), msg)
				return
			}
			done <- nil
		}()
	}
	for i := 0; i < 5; i++ {
		if err := <-done; err != nil {
			t.Errorf("connection %d: %v", i, err)
		}
	}
}

func TestTCPProxyUpstreamRefused(t *testing.T) {
	// Use a port that nobody listens on
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		Name:       "test-tcp-refused",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: "127.0.0.1:19999",
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, err = conn.Write([]byte("data"))
	if err != nil {
		return
	}
	buf := make([]byte, 1024)
	_, err = conn.Read(buf)
	if err == nil {
		t.Log("unexpected: got data from refused upstream")
	}
}
