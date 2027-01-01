package config

import (
	"strings"
	"testing"
)

func TestParseReadsServerAuth(t *testing.T) {
	cfg, err := ParseString(`
[server]
auth_username = "admin"
auth_password = "s3cret"
`)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if !cfg.Server.AuthEnabled() {
		t.Fatal("AuthEnabled = false, want true")
	}
	if cfg.Server.AuthUsername != "admin" || cfg.Server.AuthPassword != "s3cret" {
		t.Fatalf("credentials = %q/%q", cfg.Server.AuthUsername, cfg.Server.AuthPassword)
	}
}

func TestParseRejectsHalfConfiguredAuth(t *testing.T) {
	for _, content := range []string{
		"[server]\nauth_username = \"admin\"\n",
		"[server]\nauth_password = \"s3cret\"\n",
	} {
		if _, err := ParseString(content); err == nil {
			t.Fatalf("ParseString(%q) succeeded, want error", content)
		} else if !strings.Contains(err.Error(), "auth_username and auth_password must be set together") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestParseLeavesAuthDisabledWhenUnset(t *testing.T) {
	cfg, err := ParseString("[server]\ncontrol_addr = \"127.0.0.1:9527\"\n")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if cfg.Server.AuthEnabled() {
		t.Fatal("AuthEnabled = true without credentials")
	}
}
