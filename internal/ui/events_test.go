package ui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
)

// waitForSubscriber blocks until the WebSocket handler registered with the hub,
// so tests do not race the handshake.
func waitForSubscriber(t *testing.T, hub *EventHub) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hub.mu.Lock()
		n := len(hub.subs)
		hub.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("websocket handler never subscribed to the event hub")
}

// readEventOfType reads frames until one with the wanted event name arrives.
func readEventOfType(t *testing.T, ctx context.Context, conn *websocket.Conn, want string) bool {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rctx, rcancel := context.WithTimeout(ctx, 500*time.Millisecond)
		_, data, err := conn.Read(rctx)
		rcancel()
		if err != nil {
			continue
		}
		var msg struct {
			Event string `json:"event"`
		}
		if json.Unmarshal(data, &msg) == nil && msg.Event == want {
			return true
		}
	}
	return false
}

func newTestServer(t *testing.T) (*App, *WebServer, string) {
	t.Helper()
	cfg := &config.Config{}
	d := daemon.New(cfg)
	app := NewApp(cfg, "test")
	app.daemon = d
	t.Cleanup(app.cancel)
	ws := NewWebServer(NewRuleService(d, app), NewStatsService(d, app), NewLogService(app), NewSystemService(d, app), app)
	srv := httptest.NewServer(ws.Handler())
	t.Cleanup(srv.Close)

	app.mu.Lock()
	app.hub = ws.hub
	app.mu.Unlock()
	return app, ws, "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

func dialWS(t *testing.T, ctx context.Context, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// The frontend subscribes to rules:changed; the API must deliver it, otherwise
// the rules table goes stale after mutations made elsewhere.
func TestRuleChangeReachesWebSocketClients(t *testing.T) {
	app, ws, url := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn := dialWS(t, ctx, url)
	waitForSubscriber(t, ws.hub)

	app.EmitEvent(EventRulesChanged, nil)
	if !readEventOfType(t, ctx, conn, EventRulesChanged) {
		t.Fatal("no rules:changed event reached the WebSocket client")
	}
}

// The monitor page relies on pushed stats; without them it samples once on mount.
func TestWebSocketPushesStats(t *testing.T) {
	oldInterval := statsPushInterval
	statsPushInterval = 100 * time.Millisecond
	defer func() { statsPushInterval = oldInterval }()

	_, ws, url := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn := dialWS(t, ctx, url)
	waitForSubscriber(t, ws.hub)

	if !readEventOfType(t, ctx, conn, EventStatsUpdate) {
		t.Fatal("no stats:update event reached the WebSocket client")
	}
}

// End-to-end: startAPIServer must wire the event hub so API mutations reach the
// browser, and cancelling the app must stop the listener.
func TestStartAPIServerWiresEventHub(t *testing.T) {
	cfg := &config.Config{}
	app := NewApp(cfg, "test")
	app.daemon = daemon.New(cfg)

	ready := make(chan struct{})
	go app.startAPIServer("127.0.0.1:0", ready)
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("API server did not report ready")
	}
	defer app.cancel()

	addr := app.APIAddr()
	if addr == "" {
		t.Fatal("APIAddr is empty after start")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn := dialWS(t, ctx, "ws://"+addr+"/ws")

	app.mu.Lock()
	hub := app.hub
	app.mu.Unlock()
	waitForSubscriber(t, hub)

	app.EmitEvent(EventRulesChanged, nil)
	if !readEventOfType(t, ctx, conn, EventRulesChanged) {
		t.Fatal("events are not wired through startAPIServer")
	}
}
