package proxy

import (
	"context"
	"net"
	"testing"
	"time"
)

// waitAtMost runs fn in a goroutine and fails the test if it does not return
// within the given budget. It returns fn's error (nil when fn is void-like).
func waitAtMost(t *testing.T, budget time.Duration, what string, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(budget):
		t.Fatalf("%s did not return within %s", what, budget)
		return nil
	}
}

// Close must unblock and terminate live connections instead of waiting for the
// peer to disconnect. Operators remove rules while traffic is flowing, so a
// Close that only waits leaves the daemon frozen.
func TestTCPProxyCloseTerminatesActiveConn(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			c, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 1024)
				for {
					if _, err := c.Read(buf); err != nil {
						return
					}
				}
			}(c)
		}
	}()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := local.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &TCPProxy{Name: "close-test", LocalAddr: addr, RemoteAddr: upstream.Addr().String()}
	go p.Serve(ctx, local)

	client, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// Give the proxy a moment to accept and dial the upstream.
	time.Sleep(200 * time.Millisecond)

	if err := waitAtMost(t, 3*time.Second, "Close with an active connection", p.Close); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	// The client connection must be gone, not silently left open.
	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1)
	if _, err := client.Read(buf); err == nil {
		t.Fatal("client connection still readable after Close")
	}

	// The listen port must be released so a replacement rule can bind it.
	deadline := time.Now().Add(2 * time.Second)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			ln.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("listen address %s still bound after Close: %v", addr, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Close must be safe to call twice and before Serve has started.
func TestTCPProxyCloseIsIdempotentAndSafeBeforeServe(t *testing.T) {
	p := &TCPProxy{Name: "pre-serve", LocalAddr: "127.0.0.1:0", RemoteAddr: "127.0.0.1:1"}
	if err := waitAtMost(t, time.Second, "Close before Serve", p.Close); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := waitAtMost(t, time.Second, "second Close", p.Close); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	// Serve after Close must return immediately and release the listener.
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := local.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.Serve(ctx, local)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after Close was called first")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listener %s not released after Serve returned: %v", addr, err)
	}
	ln.Close()
}
