package proxy

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// A client that sends a partial request line and stalls must not keep a
// connection (and its goroutine) open indefinitely.
func TestHTTPProxyDropsStalledHeaderClient(t *testing.T) {
	old := httpReadHeaderTimeout
	httpReadHeaderTimeout = 200 * time.Millisecond
	defer func() { httpReadHeaderTimeout = old }()

	addr := startHTTPProxy(t, &HTTPProxy{Name: "slow"}, "http://127.0.0.1:1")

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: example.com\r\n")); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(conn)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil && strings.Contains(err.Error(), "i/o timeout") {
			t.Fatalf("server did not close the stalled connection: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stalled HTTP header kept the connection open")
	}
}

// Same guard for the WebSocket handshake path.
func TestWSProxyDropsStalledHandshake(t *testing.T) {
	old := wsReadHeaderTimeout
	wsReadHeaderTimeout = 200 * time.Millisecond
	defer func() { wsReadHeaderTimeout = old }()

	addr := startWSProxy(t, &WSProxy{Name: "slow"}, "ws://127.0.0.1:1")

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("GET /chat HTTP/1.1\r\nHost: example.com\r\nUpgrade: websocket\r\n")); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := io.ReadAll(conn)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil && strings.Contains(err.Error(), "i/o timeout") {
			t.Fatalf("server did not close the stalled handshake: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stalled WebSocket handshake kept the connection open")
	}
}
