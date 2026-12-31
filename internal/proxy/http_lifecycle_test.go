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
)

func startHTTPProxy(t *testing.T, p *HTTPProxy, upstream string) string {
	t.Helper()
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.LocalAddr = local.Addr().String()
	p.Upstream = upstream
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Serve(ctx, local)
	}()
	t.Cleanup(func() {
		cancel()
		p.Close()
		<-done
	})
	return local.Addr().String()
}

// The upstream's own query string must survive; otherwise a rule pointing at
// "https://api.example.com/v1?key=x" silently loses its credentials.
func TestHTTPProxyKeepsUpstreamQuery(t *testing.T) {
	var mu sync.Mutex
	var got string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.URL.RawQuery
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	p := &HTTPProxy{Name: "http-query"}
	addr := startHTTPProxy(t, p, upstream.URL+"/base?token=abc")

	resp, err := http.Get("http://" + addr + "/app?client=1")
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	resp.Body.Close()

	mu.Lock()
	query := got
	mu.Unlock()
	if !strings.Contains(query, "token=abc") || !strings.Contains(query, "client=1") {
		t.Fatalf("upstream saw query %q, want token=abc and client=1", query)
	}
}

// Close has to return even while a request is in flight against a slow
// upstream, and it has to actually drop the listener.
func TestHTTPProxyCloseWhileRequestInFlight(t *testing.T) {
	var release chan struct{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer upstream.Close()
	// Release before upstream.Close (defers run last-in-first-out), otherwise
	// the test server waits forever for its blocked handler.
	release = make(chan struct{})
	defer close(release)

	p := &HTTPProxy{Name: "http-close"}
	addr := startHTTPProxy(t, p, upstream.URL)

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := http.Get("http://" + addr + "/slow")
		if err == nil {
			resp.Body.Close()
		}
	}()
	// Let the request reach the upstream.
	time.Sleep(150 * time.Millisecond)

	if err := waitAtMost(t, 3*time.Second, "HTTPProxy.Close with an in-flight request", p.Close); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	// The listen address must be free for a replacement rule.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen address %s still bound after Close: %v", addr, err)
	}
	ln.Close()
}

// Close before Serve must release the passed listener instead of leaking it.
func TestHTTPProxyCloseBeforeServe(t *testing.T) {
	p := &HTTPProxy{Name: "http-preserve", Upstream: "http://127.0.0.1:1"}
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := local.Addr().String()
	if err := p.Close(); err != nil {
		t.Fatalf("Close before Serve: %v", err)
	}
	done := make(chan struct{})
	go func() {
		p.Serve(context.Background(), local)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after an earlier Close")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listener %s not released: %v", addr, err)
	}
	ln.Close()
}
