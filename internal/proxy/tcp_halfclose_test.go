package proxy

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// A client that half-closes its write side (request/response protocols, HTTP
// upgrades, `echo req | nc`) must still receive the upstream's reply. The proxy
// may not tear both directions down on the first EOF.
func TestTCPProxyHalfCloseForwardsUpstreamReply(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		conn, err := upstream.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		if _, err := io.ReadAll(conn); err != nil {
			return
		}
		conn.Write([]byte("pong"))
	}()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &TCPProxy{Name: "half-close", LocalAddr: local.Addr().String(), RemoteAddr: upstream.Addr().String()}
	go p.Serve(ctx, local)

	client, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(5 * time.Second))

	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	tcpClient := client.(*net.TCPConn)
	if err := tcpClient.CloseWrite(); err != nil {
		t.Fatal(err)
	}

	got, err := io.ReadAll(client)
	if err != nil {
		t.Fatalf("read reply after half-close: %v", err)
	}
	if string(got) != "pong" {
		t.Fatalf("reply = %q, want %q", got, "pong")
	}
}
