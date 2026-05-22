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

func TestWSProxy(t *testing.T) {
	// Start an echo WS server as the upstream
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Logf("upstream accept: %v", err)
			return
		}
		defer conn.CloseNow()

		// Echo loop: read each message and write it back
		ctx := context.Background()
		for {
			msgType, msg, err := conn.Read(ctx)
			if err != nil {
				break
			}
			if err := conn.Write(ctx, msgType, msg); err != nil {
				break
			}
		}
	}))
	defer upstreamServer.Close()

	// Convert http:// to ws://
	wsUpstream := "ws://" + strings.TrimPrefix(upstreamServer.URL, "http://")

	// Create local listener for proxy
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	serveCtx, serveCancel := context.WithCancel(context.Background())
	defer serveCancel()

	pxy := &WSProxy{
		Name:      "test-ws",
		LocalAddr: local.Addr().String(),
		Upstream:  wsUpstream,
	}
	go pxy.Serve(serveCtx, local)
	time.Sleep(100 * time.Millisecond)

	// Client connects to proxy
	clientCtx, clientCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer clientCancel()

	clientConn, _, err := websocket.Dial(clientCtx, "ws://"+local.Addr().String(), nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer clientConn.CloseNow()

	// Send "hello ws"
	sendMsg := "hello ws"
	if err := wsjson.Write(clientCtx, clientConn, sendMsg); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Read echo
	var recvMsg string
	if err := wsjson.Read(clientCtx, clientConn, &recvMsg); err != nil {
		t.Fatalf("read: %v", err)
	}

	if recvMsg != sendMsg {
		t.Errorf("got %q, want %q", recvMsg, sendMsg)
	}
}

func TestWSProxyWithPath(t *testing.T) {
	var mu sync.Mutex
	var receivedPath string

	// Start upstream that records the request path and echoes
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedPath = r.URL.Path
		mu.Unlock()

		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()

		// Echo loop
		ctx := context.Background()
		for {
			msgType, msg, err := conn.Read(ctx)
			if err != nil {
				break
			}
			if err := conn.Write(ctx, msgType, msg); err != nil {
				break
			}
		}
	}))
	defer upstreamServer.Close()

	// Upstream base URL + "/ws" path prefix
	wsUpstream := "ws://" + strings.TrimPrefix(upstreamServer.URL, "http://") + "/ws"

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	serveCtx, serveCancel := context.WithCancel(context.Background())
	defer serveCancel()

	pxy := &WSProxy{
		Name:      "test-ws-path",
		LocalAddr: local.Addr().String(),
		Upstream:  wsUpstream,
	}
	go pxy.Serve(serveCtx, local)
	time.Sleep(100 * time.Millisecond)

	// Client connects to proxy at /chat
	clientCtx, clientCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer clientCancel()

	clientConn, _, err := websocket.Dial(clientCtx, "ws://"+local.Addr().String()+"/chat", nil)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer clientConn.CloseNow()

	// Send and receive to exercise the WS proxy
	if err := wsjson.Write(clientCtx, clientConn, "ping"); err != nil {
		t.Fatalf("write: %v", err)
	}
	var resp string
	if err := wsjson.Read(clientCtx, clientConn, &resp); err != nil {
		t.Fatalf("read: %v", err)
	}

	mu.Lock()
	path := receivedPath
	mu.Unlock()

	if path != "/ws/chat" {
		t.Errorf("upstream received path %q, want %q", path, "/ws/chat")
	}
}

// TestWSProxyCrossOrigin ensures the proxy accepts WebSocket handshakes from
// clients whose Origin header does not match the proxy Host (e.g. Hoppscotch,
// browser extensions, native apps). A reverse proxy should not enforce
// same-origin policy — that decision belongs to the upstream service.
func TestWSProxyCrossOrigin(t *testing.T) {
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := context.Background()
		for {
			msgType, msg, err := conn.Read(ctx)
			if err != nil {
				break
			}
			if err := conn.Write(ctx, msgType, msg); err != nil {
				break
			}
		}
	}))
	defer upstreamServer.Close()

	wsUpstream := "ws://" + strings.TrimPrefix(upstreamServer.URL, "http://")

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	serveCtx, serveCancel := context.WithCancel(context.Background())
	defer serveCancel()

	pxy := &WSProxy{
		Name:      "test-ws-crossorigin",
		LocalAddr: local.Addr().String(),
		Upstream:  wsUpstream,
	}
	go pxy.Serve(serveCtx, local)
	time.Sleep(100 * time.Millisecond)

	clientCtx, clientCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer clientCancel()

	hdr := http.Header{}
	hdr.Set("Origin", "http://app.hoppscotch")
	clientConn, _, err := websocket.Dial(clientCtx, "ws://"+local.Addr().String(), &websocket.DialOptions{
		HTTPHeader: hdr,
	})
	if err != nil {
		t.Fatalf("dial proxy with cross-origin header: %v", err)
	}
	defer clientConn.CloseNow()

	if err := wsjson.Write(clientCtx, clientConn, "hi"); err != nil {
		t.Fatalf("write: %v", err)
	}
	var resp string
	if err := wsjson.Read(clientCtx, clientConn, &resp); err != nil {
		t.Fatalf("read: %v", err)
	}
	if resp != "hi" {
		t.Errorf("got %q, want %q", resp, "hi")
	}
}
