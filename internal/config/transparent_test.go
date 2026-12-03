package config

import "testing"

func TestRuleTransparentDefaults(t *testing.T) {
	r := &Rule{}
	if !r.IsRewriteReferer() {
		t.Error("RewriteReferer should default to true")
	}
	if !r.IsRewriteOrigin() {
		t.Error("RewriteOrigin should default to true")
	}
	if !r.IsRewriteLocation() {
		t.Error("RewriteLocation should default to true")
	}
	if !r.IsRewriteCookie() {
		t.Error("RewriteCookie should default to true")
	}
	if !r.IsForwardWSHeaders() {
		t.Error("ForwardWSHeaders should default to true")
	}
}

func TestRuleTransparentExplicitFalse(t *testing.T) {
	cfg, err := ParseString(`
[server]
[[rules]]
name = "site"
local_addr = "127.0.0.1:8080"
upstream = "https://example.com"
protocol = "http"
rewrite_referer = false
rewrite_origin = false
rewrite_location = false
rewrite_cookie = false
forward_ws_headers = false
`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	r := &cfg.Rules[0]
	if r.IsRewriteReferer() || r.IsRewriteOrigin() || r.IsRewriteLocation() ||
		r.IsRewriteCookie() || r.IsForwardWSHeaders() {
		t.Fatalf("explicit false values were not preserved: %+v", r)
	}
}

func TestRuleTransparentExplicitTrue(t *testing.T) {
	cfg, err := ParseString(`
[server]
[[rules]]
name = "site"
local_addr = "127.0.0.1:8080"
upstream = "https://example.com"
protocol = "http"
rewrite_referer = true
rewrite_origin = true
rewrite_location = true
rewrite_cookie = true
forward_ws_headers = true
`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	r := &cfg.Rules[0]
	if !r.IsRewriteReferer() || !r.IsRewriteOrigin() || !r.IsRewriteLocation() ||
		!r.IsRewriteCookie() || !r.IsForwardWSHeaders() {
		t.Fatalf("explicit true values were not preserved: %+v", r)
	}
}
