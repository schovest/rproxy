package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// The CONNECT handshake must send RFC 7617 base64 credentials; a percent-encoded
// "user:pass" string makes every authenticated upstream proxy answer 407.
func TestHTTPConnectDialerSendsBasicAuth(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	authCh := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		req, err := http.ReadRequest(br)
		if err != nil {
			authCh <- "read error: " + err.Error()
			return
		}
		authCh <- req.Header.Get("Proxy-Authorization")
		c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		io.Copy(io.Discard, br)
	}()

	d, err := newHTTPConnectDialer(ln.Addr().String(), "user", "p@ss:word")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := d.Dial("tcp", "example.com:80")
	if err != nil {
		t.Fatalf("Dial through proxy: %v", err)
	}
	conn.Close()

	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:p@ss:word"))
	select {
	case got := <-authCh:
		if got != want {
			t.Fatalf("Proxy-Authorization = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("proxy never received the CONNECT request")
	}
}

// Dialing must observe the caller's context: a cancelled request (client went
// away, rule removed) must not sit in a connect attempt.
func TestDialContextHonorsCancelledContext(t *testing.T) {
	fn := dialContext(directDialer{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	conn, err := fn(ctx, "tcp", "203.0.113.1:80") // TEST-NET-3, black hole
	if conn != nil {
		conn.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("dial took %s after cancellation", elapsed)
	}
}
