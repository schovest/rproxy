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
	"nhooyr.io/websocket/wsjson"
)

// wsUpstreamState records the handshake as seen by the upstream.
type wsUpstreamState struct {
	mu     sync.Mutex
	header http.Header
	host   string
}

func (s *wsUpstreamState) snapshot() (http.Header, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.header.Clone(), s.host
}

func startWSTransparentUpstream(t *testing.T, state *wsUpstreamState, subprotocols []string, setCookies []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.header = r.Header.Clone()
		state.host = r.Host
		state.mu.Unlock()
		for _, c := range setCookies {
			w.Header().Add("Set-Cookie", c)
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
			Subprotocols:       subprotocols,
		})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := context.Background()
		for {
			typ, msg, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if err := conn.Write(ctx, typ, msg); err != nil {
				return
			}
		}
	}))
}

func startWSProxyForTest(t *testing.T, upstream string, cfg RewriteConfig) (string, func()) {
	t.Helper()
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	pxy := &WSProxy{
		Name:      "ws-transparent-test",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream,
		Rewrite:   cfg,
	}
	go func() { _ = pxy.Serve(ctx, local) }()
	time.Sleep(100 * time.Millisecond)
	return local.Addr().String(), func() {
		cancel()
		_ = pxy.Close()
	}
}

func TestWSProxyTransparentHeadersAndCookies(t *testing.T) {
	state := &wsUpstreamState{}
	upstream := startWSTransparentUpstream(t, state, []string{"chat"}, []string{
		"sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly",
	})
	defer upstream.Close()
	wsUpstream := "ws://" + strings.TrimPrefix(upstream.URL, "http://")

	addr, stop := startWSProxyForTest(t, wsUpstream, RewriteConfig{
		Referer: true, Origin: true, Cookie: true, WSHeaders: true,
	})
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	header := http.Header{}
	header.Set("Cookie", "a=b")
	header.Set("Authorization", "Bearer x")
	header.Set("Origin", "http://proxy.example:8080")
	header.Set("Referer", "http://proxy.example:8080/page")
	header.Set("X-Forwarded-For", "1.2.3.4")

	clientConn, resp, err := websocket.Dial(ctx, "ws://"+addr, &websocket.DialOptions{
		HTTPHeader:   header,
		Host:         "proxy.example:8080",
		Subprotocols: []string{"chat"},
	})
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer clientConn.CloseNow()

	if got := clientConn.Subprotocol(); got != "chat" {
		t.Fatalf("client subprotocol = %q, want chat", got)
	}

	gotHeader, gotHost := state.snapshot()
	upstreamHost := strings.TrimPrefix(upstream.URL, "http://")
	if gotHost != upstreamHost {
		t.Fatalf("upstream Host = %q, want %q", gotHost, upstreamHost)
	}
	if got := gotHeader.Get("Cookie"); got != "a=b" {
		t.Fatalf("upstream Cookie = %q", got)
	}
	if got := gotHeader.Get("Authorization"); got != "Bearer x" {
		t.Fatalf("upstream Authorization = %q", got)
	}
	if got := gotHeader.Values("X-Forwarded-For"); len(got) != 1 || got[0] != "1.2.3.4" {
		t.Fatalf("upstream X-Forwarded-For = %v", got)
	}
	wantOrigin := "http://" + upstreamHost
	if got := gotHeader.Get("Origin"); got != wantOrigin {
		t.Fatalf("upstream Origin = %q, want %q", got, wantOrigin)
	}
	if got := gotHeader.Get("Referer"); got != wantOrigin+"/page" {
		t.Fatalf("upstream Referer = %q, want %q", got, wantOrigin+"/page")
	}

	if resp == nil {
		t.Fatal("websocket.Dial response is nil")
	}
	if got := resp.Header.Get("Set-Cookie"); got != "sid=1; Path=/; Domain=.proxy.example; HttpOnly" {
		t.Fatalf("client Set-Cookie = %q", got)
	}

	if err := wsjson.Write(ctx, clientConn, "hi"); err != nil {
		t.Fatalf("write: %v", err)
	}
	var echo string
	if err := wsjson.Read(ctx, clientConn, &echo); err != nil {
		t.Fatalf("read: %v", err)
	}
	if echo != "hi" {
		t.Fatalf("echo = %q, want hi", echo)
	}
}

func TestWSProxyTransparentHeadersDisabled(t *testing.T) {
	state := &wsUpstreamState{}
	upstream := startWSTransparentUpstream(t, state, nil, nil)
	defer upstream.Close()
	wsUpstream := "ws://" + strings.TrimPrefix(upstream.URL, "http://")

	addr, stop := startWSProxyForTest(t, wsUpstream, RewriteConfig{})
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	header := http.Header{}
	header.Set("Cookie", "a=b")
	header.Set("Origin", "http://proxy.example:8080")
	conn, _, err := websocket.Dial(ctx, "ws://"+addr, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.CloseNow()

	gotHeader, _ := state.snapshot()
	if got := gotHeader.Get("Cookie"); got != "" {
		t.Fatalf("upstream Cookie = %q with forwarding disabled, want empty", got)
	}
	if got := gotHeader.Get("Origin"); got != "" {
		t.Fatalf("upstream Origin = %q with forwarding disabled, want empty", got)
	}

	if err := wsjson.Write(ctx, conn, "x"); err != nil {
		t.Fatalf("write: %v", err)
	}
	var echo string
	if err := wsjson.Read(ctx, conn, &echo); err != nil {
		t.Fatalf("read: %v", err)
	}
}
