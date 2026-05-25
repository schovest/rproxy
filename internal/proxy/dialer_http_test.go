package proxy

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestHTTPConnectDialer(t *testing.T) {
	// Start an echo upstream server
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

	// Start a minimal HTTP CONNECT proxy
	proxyListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyListener.Close()
	go func() {
		for {
			conn, err := proxyListener.Accept()
			if err != nil {
				return
			}
			go handleHTTPConnectProxy(conn)
		}
	}()

	// Create HTTP CONNECT dialer and test
	dialer, err := newHTTPConnectDialer(proxyListener.Addr().String(), "", "")
	if err != nil {
		t.Fatal(err)
	}

	conn, err := dialer.Dial("tcp", upstream.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	msg := "hello connect"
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

// handleHTTPConnectProxy is a minimal HTTP CONNECT proxy for testing.
func handleHTTPConnectProxy(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method != http.MethodConnect {
		return
	}

	targetConn, err := net.Dial("tcp", req.Host)
	if err != nil {
		fmt.Fprintf(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}

	fmt.Fprintf(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")

	go io.Copy(targetConn, conn)
	io.Copy(conn, targetConn)
	targetConn.Close()
}
