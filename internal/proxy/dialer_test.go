package proxy

import (
	"testing"

	"rproxy/internal/config"
)

func TestResolveProxyDialer(t *testing.T) {
	t.Run("empty rule proxy, no global proxy", func(t *testing.T) {
		global := config.ProxyConfig{}
		d, err := ResolveProxyDialer(global, "")
		if err != nil {
			t.Fatal(err)
		}
		if d != nil {
			t.Error("expected nil dialer (direct) when no global proxy")
		}
	})

	t.Run("empty rule proxy, global socks5 proxy", func(t *testing.T) {
		global := config.ProxyConfig{
			Type:    "socks5",
			Address: "127.0.0.1:1080",
		}
		d, err := ResolveProxyDialer(global, "")
		if err != nil {
			t.Fatal(err)
		}
		if d == nil {
			t.Error("expected non-nil dialer when global proxy is enabled")
		}
	})

	t.Run("direct rule proxy", func(t *testing.T) {
		global := config.ProxyConfig{
			Type:    "socks5",
			Address: "127.0.0.1:1080",
		}
		d, err := ResolveProxyDialer(global, "direct")
		if err != nil {
			t.Fatal(err)
		}
		if d != nil {
			t.Error("expected nil dialer for direct override")
		}
	})

	t.Run("custom socks5 url override", func(t *testing.T) {
		global := config.ProxyConfig{}
		d, err := ResolveProxyDialer(global, "socks5://10.0.0.1:1080")
		if err != nil {
			t.Fatal(err)
		}
		if d == nil {
			t.Error("expected non-nil dialer for custom proxy URL")
		}
	})

	t.Run("custom http url override", func(t *testing.T) {
		global := config.ProxyConfig{}
		d, err := ResolveProxyDialer(global, "http://10.0.0.1:8080")
		if err != nil {
			t.Fatal(err)
		}
		if d == nil {
			t.Error("expected non-nil dialer for custom HTTP proxy URL")
		}
	})

	t.Run("custom socks5 url with auth", func(t *testing.T) {
		global := config.ProxyConfig{}
		d, err := ResolveProxyDialer(global, "socks5://user:pass@10.0.0.1:1080")
		if err != nil {
			t.Fatal(err)
		}
		if d == nil {
			t.Error("expected non-nil dialer for custom proxy URL with auth")
		}
	})

	t.Run("unsupported proxy type in global", func(t *testing.T) {
		global := config.ProxyConfig{
			Type:    "ftp",
			Address: "127.0.0.1:1080",
		}
		_, err := ResolveProxyDialer(global, "")
		if err == nil {
			t.Error("expected error for unsupported proxy type")
		}
	})
}

func TestNewProxyDialer(t *testing.T) {
	t.Run("disabled proxy returns direct", func(t *testing.T) {
		cfg := config.ProxyConfig{}
		d, err := NewProxyDialer(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := d.(directDialer); !ok {
			t.Error("expected directDialer for disabled proxy")
		}
	})

	t.Run("socks5 type", func(t *testing.T) {
		cfg := config.ProxyConfig{Type: "socks5", Address: "127.0.0.1:1080"}
		d, err := NewProxyDialer(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := d.(*socks5Dialer); !ok {
			t.Errorf("expected *socks5Dialer, got %T", d)
		}
	})

	t.Run("http type", func(t *testing.T) {
		cfg := config.ProxyConfig{Type: "http", Address: "127.0.0.1:8080"}
		d, err := NewProxyDialer(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := d.(*httpConnectDialer); !ok {
			t.Errorf("expected *httpConnectDialer, got %T", d)
		}
	})

	t.Run("unsupported type", func(t *testing.T) {
		cfg := config.ProxyConfig{Type: "ftp", Address: "127.0.0.1:1080"}
		_, err := NewProxyDialer(cfg)
		if err == nil {
			t.Error("expected error for unsupported proxy type")
		}
	})
}
