package proxy

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"nhooyr.io/websocket"
)

// startWSProxy wires a WSProxy in front of upstreamURL and returns its address
// plus a cancel func. Close is exercised by the individual tests.
func startWSProxy(t *testing.T, p *WSProxy, upstreamURL string) (addr string) {
	t.Helper()
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.LocalAddr = local.Addr().String()
	p.Upstream = upstreamURL
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Serve(ctx, local)
	}()
	t.Cleanup(func() {
		cancel()
		if p.Close() == nil {
			<-done
		}
	})
	return local.Addr().String()
}

// wsEchoServer accepts WebSocket connections and echoes every message back.
// The read limit is raised above the nhooyr default so large payloads can be
// exercised.
func wsEchoServer(t *testing.T) *httptest.Server {
	t.Helper()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		c.SetReadLimit(8 << 20)
		for {
			mt, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), mt, data); err != nil {
				return
			}
		}
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

// Close must terminate the hijacked WebSocket handlers instead of waiting for
// the peers to disconnect.
func TestWSProxyCloseTerminatesActiveConn(t *testing.T) {
	upstream := wsEchoServer(t)
	p := &WSProxy{Name: "ws-close"}
	addr := startWSProxy(t, p, "ws"+strings.TrimPrefix(upstream.URL, "http"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws://"+addr+"/chat", nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer client.CloseNow()

	// Round-trip once so both relay goroutines are certainly running.
	if err := client.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Read(ctx); err != nil {
		t.Fatalf("echo through proxy: %v", err)
	}

	if err := waitAtMost(t, 3*time.Second, "WSProxy.Close with a live client", p.Close); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readCancel()
	if _, _, err := client.Read(readCtx); err == nil {
		t.Fatal("client connection still alive after Close")
	}
}

// The library default message limit is 32 KiB; a proxy must not impose that on
// payloads the upstream is happy to carry.
func TestWSProxyRelaysLargeMessage(t *testing.T) {
	upstream := wsEchoServer(t)
	p := &WSProxy{Name: "ws-large"}
	addr := startWSProxy(t, p, "ws"+strings.TrimPrefix(upstream.URL, "http"))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws://"+addr+"/large", nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer client.CloseNow()

	// The test client needs the same raised ceiling; its own default is 32 KiB.
	client.SetReadLimit(8 << 20)
	payload := strings.Repeat("x", 512<<10) // 512 KiB, well over 32 KiB
	if err := client.Write(ctx, websocket.MessageBinary, []byte(payload)); err != nil {
		t.Fatalf("write large message: %v", err)
	}
	_, got, err := client.Read(ctx)
	if err != nil {
		t.Fatalf("read large echo: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("echo length = %d, want %d", len(got), len(payload))
	}
}

// recordingDialer records the addresses it is asked to dial and forwards to the
// real network.
type recordingDialer struct {
	mu    sync.Mutex
	addrs []string
}

func (r *recordingDialer) Dial(network, addr string) (net.Conn, error) {
	r.mu.Lock()
	r.addrs = append(r.addrs, addr)
	r.mu.Unlock()
	return net.Dial(network, addr)
}

// A rule-level upstream proxy must be honored for WS rules too; otherwise the
// dial silently bypasses the configured proxy.
func TestWSProxyUsesConfiguredDialer(t *testing.T) {
	upstream := wsEchoServer(t)
	dialer := &recordingDialer{}
	p := &WSProxy{Name: "ws-dialer", Dialer: dialer}
	addr := startWSProxy(t, p, "ws"+strings.TrimPrefix(upstream.URL, "http"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws://"+addr+"/dialer", nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer client.CloseNow()

	if err := client.Write(ctx, websocket.MessageText, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Read(ctx); err != nil {
		t.Fatalf("echo through proxy: %v", err)
	}

	dialer.mu.Lock()
	calls := append([]string(nil), dialer.addrs...)
	dialer.mu.Unlock()
	if len(calls) == 0 {
		t.Fatal("WSProxy ignored the configured ProxyDialer")
	}
	want := strings.TrimPrefix(strings.TrimPrefix(upstream.URL, "http://"), "https://")
	if calls[0] != want {
		t.Fatalf("dialed %q, want %q", calls[0], want)
	}
}

// The upstream's own query string must survive path concatenation.
func TestWSProxyForwardsUpstreamQuery(t *testing.T) {
	var mu sync.Mutex
	var seenQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenQuery = r.URL.RawQuery
		mu.Unlock()
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		<-r.Context().Done()
	}))
	defer upstream.Close()

	p := &WSProxy{Name: "ws-query"}
	addr := startWSProxy(t, p, "ws"+strings.TrimPrefix(upstream.URL, "http")+"/base?token=abc")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, _, err := websocket.Dial(ctx, "ws://"+addr+"/app?client=1", nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer client.CloseNow()

	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		got := seenQuery
		mu.Unlock()
		if got != "" {
			if !strings.Contains(got, "token=abc") || !strings.Contains(got, "client=1") {
				t.Fatalf("upstream saw query %q, want both token=abc and client=1", got)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("upstream never received the handshake")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
