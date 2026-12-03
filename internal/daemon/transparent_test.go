package daemon

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rproxy/internal/config"
)

func boolValue(v bool) *bool { return &v }

func TestListRuleDTOsTransparentOptions(t *testing.T) {
	cfg, err := config.ParseString(`
[server]
[[rules]]
name = "site"
local_addr = "127.0.0.1:0"
upstream = "http://127.0.0.1:1"
protocol = "http"
enabled = false
rewrite_referer = false
rewrite_origin = true
rewrite_location = false
rewrite_cookie = true
forward_ws_headers = false
`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	dtos := d.ListRuleDTOs()
	if len(dtos) != 1 {
		t.Fatalf("got %d rules, want 1", len(dtos))
	}
	dto := dtos[0]
	if dto.RewriteReferer {
		t.Error("RewriteReferer = true, want false")
	}
	if !dto.RewriteOrigin {
		t.Error("RewriteOrigin = false, want true")
	}
	if dto.RewriteLocation {
		t.Error("RewriteLocation = true, want false")
	}
	if !dto.RewriteCookie {
		t.Error("RewriteCookie = false, want true")
	}
	if dto.ForwardWSHeaders {
		t.Error("ForwardWSHeaders = true, want false")
	}
}

func TestExportConfigTransparentOptions(t *testing.T) {
	cfg, err := config.ParseString(`
[server]
[[rules]]
name = "site"
local_addr = "127.0.0.1:0"
upstream = "http://127.0.0.1:1"
protocol = "http"
enabled = false
rewrite_referer = false
rewrite_origin = true
rewrite_location = false
rewrite_cookie = true

[[rules]]
name = "ws"
local_addr = "127.0.0.1:0"
upstream = "ws://127.0.0.1:1/ws"
protocol = "ws"
enabled = false
rewrite_referer = true
rewrite_origin = false
rewrite_cookie = false
forward_ws_headers = false
`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	content, err := d.ExportConfig()
	if err != nil {
		t.Fatalf("ExportConfig: %v", err)
	}
	for _, want := range []string{
		"rewrite_referer = false",
		"rewrite_origin = true",
		"rewrite_location = false",
		"rewrite_cookie = true",
		"rewrite_cookie = false",
		"forward_ws_headers = false",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("ExportConfig missing %q:\n%s", want, content)
		}
	}

	roundTrip, err := config.ParseString(content)
	if err != nil {
		t.Fatalf("ParseString(ExportConfig): %v\n%s", err, content)
	}
	byName := map[string]config.Rule{}
	for _, r := range roundTrip.Rules {
		byName[r.Name] = r
	}
	site := byName["site"]
	if site.IsRewriteReferer() || !site.IsRewriteOrigin() || site.IsRewriteLocation() || !site.IsRewriteCookie() {
		t.Fatalf("site options after round-trip: %+v", site)
	}
	ws := byName["ws"]
	if !ws.IsRewriteReferer() || ws.IsRewriteOrigin() || ws.IsRewriteCookie() || ws.IsForwardWSHeaders() {
		t.Fatalf("ws options after round-trip: %+v", ws)
	}
}

func TestUpdateRulePreservesTransparentOptions(t *testing.T) {
	cfg, _ := config.ParseString(`[server]`)
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	original := config.Rule{
		Name:            "site",
		LocalAddr:       "127.0.0.1:0",
		Upstream:        "http://127.0.0.1:1",
		Protocol:        "http",
		RewriteReferer:  boolValue(false),
		RewriteOrigin:   boolValue(false),
		RewriteLocation: boolValue(false),
		RewriteCookie:   boolValue(false),
	}
	if err := d.AddRule(original); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let the proxy goroutine start

	// A CLI update that omits the new flags leaves the pointers nil; the daemon
	// must inherit the previous values instead of resetting them to true.
	updated := config.Rule{
		Name:      "site",
		LocalAddr: "127.0.0.1:0",
		Upstream:  "http://127.0.0.1:2",
		Protocol:  "http",
	}
	if err := d.UpdateRule("site", updated); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let the new proxy goroutine start

	rules := d.ListRules()
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	got := rules[0].Rule
	if got.IsRewriteReferer() || got.IsRewriteOrigin() || got.IsRewriteLocation() || got.IsRewriteCookie() {
		t.Fatalf("options were reset on update: %+v", got)
	}
}

func TestAddRuleDefaultsTransparentOptionsToTrue(t *testing.T) {
	cfg, _ := config.ParseString(`[server]`)
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	if err := d.AddRule(config.Rule{
		Name:      "site",
		LocalAddr: "127.0.0.1:0",
		Upstream:  "http://127.0.0.1:1",
		Protocol:  "http",
	}); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let the proxy goroutine start before shutdown
	dtos := d.ListRuleDTOs()
	if len(dtos) != 1 {
		t.Fatalf("got %d rules, want 1", len(dtos))
	}
	dto := dtos[0]
	if !dto.RewriteReferer || !dto.RewriteOrigin || !dto.RewriteLocation || !dto.RewriteCookie || !dto.ForwardWSHeaders {
		t.Fatalf("defaults not true: %+v", dto)
	}
}

func TestDaemonHTTPTransparentWiring(t *testing.T) {
	var gotReferer, gotXFF string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReferer = r.Header.Get("Referer")
		gotXFF = r.Header.Get("X-Forwarded-For")
		w.Header().Set("Location", "http://"+r.Host+"/next?x=1")
		w.Header().Add("Set-Cookie", "sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()

	cfg, err := config.ParseString(fmt.Sprintf(`
[server]
[[rules]]
name = "site"
local_addr = "127.0.0.1:0"
upstream = %q
protocol = "http"
`, upstream.URL))
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	rules := d.ListRules()
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	ln, ok := rules[0].Listener.(net.Listener)
	if !ok {
		t.Fatalf("listener type = %T, want net.Listener", rules[0].Listener)
	}
	proxyAddr := ln.Addr().String()
	time.Sleep(50 * time.Millisecond)

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("GET", "http://"+proxyAddr+"/old", nil)
	req.Host = "proxy.example:8080"
	req.Header.Set("Referer", "http://proxy.example:8080/page")
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	upstreamHost := upstream.Listener.Addr().String()
	wantReferer := "http://" + upstreamHost + "/page"
	if gotReferer != wantReferer {
		t.Fatalf("upstream Referer = %q, want %q", gotReferer, wantReferer)
	}
	if gotXFF != "1.2.3.4" {
		t.Fatalf("upstream X-Forwarded-For = %q, want 1.2.3.4", gotXFF)
	}
	if got := resp.Header.Get("Location"); got != "http://proxy.example:8080/next?x=1" {
		t.Fatalf("Location = %q", got)
	}
	if got := resp.Header.Get("Set-Cookie"); got != "sid=1; Path=/; Domain=.proxy.example; HttpOnly" {
		t.Fatalf("Set-Cookie = %q", got)
	}
}

func TestIPCMessageTransparentOptionsJSON(t *testing.T) {
	no := false
	msg := IPCMessage{
		Type:           "update",
		RewriteReferer: &no,
	}
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var got IPCMessage
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.RewriteReferer == nil || *got.RewriteReferer {
		t.Fatalf("RewriteReferer = %v, want explicit false", got.RewriteReferer)
	}
	if got.RewriteOrigin != nil {
		t.Fatalf("RewriteOrigin = %v, want nil (omitted)", got.RewriteOrigin)
	}
}
