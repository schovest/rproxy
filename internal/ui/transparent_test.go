package ui

import (
	"testing"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
)

func newTestRuleWebServer(t *testing.T) (*WebServer, *daemon.Daemon) {
	t.Helper()
	cfg, err := config.ParseString(`[server]`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	d := daemon.New(cfg)
	app := NewApp(cfg, "test")
	return &WebServer{ruleSvc: NewRuleService(d, app)}, d
}

func TestDispatchAddRuleTransparentOptions(t *testing.T) {
	ws, d := newTestRuleWebServer(t)
	defer d.Shutdown()

	args := []interface{}{
		"site", "127.0.0.1:0", "", "http://127.0.0.1:1", "http", "",
		false, true, false, true, false,
	}
	if _, err := ws.dispatch("RuleService", "AddRule", args); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let the proxy goroutine start before shutdown
	dtos := d.ListRuleDTOs()
	if len(dtos) != 1 {
		t.Fatalf("got %d rules, want 1", len(dtos))
	}
	dto := dtos[0]
	if dto.RewriteReferer || !dto.RewriteOrigin || dto.RewriteLocation || !dto.RewriteCookie || dto.ForwardWSHeaders {
		t.Fatalf("options = %+v", dto)
	}
}

func TestDispatchAddRuleDefaultsTransparentOptions(t *testing.T) {
	ws, d := newTestRuleWebServer(t)
	defer d.Shutdown()

	// Legacy 6-argument call: the new trailing options default to true.
	args := []interface{}{
		"site", "127.0.0.1:0", "", "http://127.0.0.1:1", "http", "",
	}
	if _, err := ws.dispatch("RuleService", "AddRule", args); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let the proxy goroutine start before shutdown
	dto := d.ListRuleDTOs()[0]
	if !dto.RewriteReferer || !dto.RewriteOrigin || !dto.RewriteLocation || !dto.RewriteCookie || !dto.ForwardWSHeaders {
		t.Fatalf("defaults = %+v", dto)
	}
}
