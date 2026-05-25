package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseValidConfig(t *testing.T) {
	tomlContent := `
			[server]
			control_addr = "127.0.0.1:9527"
			pid_file = "/tmp/rproxy.pid"

			[[rules]]
			name = "tcp-rule"
			local_addr = "127.0.0.1:8080"
			remote_addr = "192.168.1.100:80"
			protocol = "tcp"

			[[rules]]
			name = "domain-rule"
			local_addr = "127.0.0.1:8081"
			remote_addr = "example.com:443"
			protocol = "tcp"

			[[rules]]
			name = "udp-rule"
			local_addr = "127.0.0.1:5353"
			remote_addr = "8.8.8.8:53"
			protocol = "udp"

			[[rules]]
			name = "http-rule"
			local_addr = "127.0.0.1:8082"
			upstream = "https://google.com"
			protocol = "http"

			[[rules]]
			name = "ws-rule"
			local_addr = "127.0.0.1:8083"
			upstream = "wss://echo.example.com/ws"
			protocol = "ws"
			`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(tomlContent), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Parse(configPath)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	if cfg.Server.ControlAddr != "127.0.0.1:9527" {
		t.Errorf("ControlAddr = %q, want %q", cfg.Server.ControlAddr, "127.0.0.1:9527")
	}
	if len(cfg.Rules) != 5 {
		t.Fatalf("got %d rules, want 5", len(cfg.Rules))
	}

	tcpRule := cfg.Rules[0]
	if tcpRule.Name != "tcp-rule" {
		t.Errorf("rule[0].Name = %q, want tcp-rule", tcpRule.Name)
	}
	if tcpRule.Protocol != "tcp" {
		t.Errorf("rule[0].Protocol = %q, want tcp", tcpRule.Protocol)
	}
	if tcpRule.RemoteAddr != "192.168.1.100:80" {
		t.Errorf("rule[0].RemoteAddr = %q", tcpRule.RemoteAddr)
	}

	domainRule := cfg.Rules[1]
	if domainRule.Name != "domain-rule" {
		t.Errorf("rule[1].Name = %q, want domain-rule", domainRule.Name)
	}
	if domainRule.RemoteAddr != "example.com:443" {
		t.Errorf("rule[1].RemoteAddr = %q", domainRule.RemoteAddr)
	}

	udpRule := cfg.Rules[2]
	if udpRule.Protocol != "udp" {
		t.Errorf("rule[2].Protocol = %q, want udp", udpRule.Protocol)
	}
	if udpRule.RemoteAddr != "8.8.8.8:53" {
		t.Errorf("rule[2].RemoteAddr = %q", udpRule.RemoteAddr)
	}

	httpRule := cfg.Rules[3]
	if httpRule.Name != "http-rule" {
		t.Errorf("rule[3].Name = %q, want http-rule", httpRule.Name)
	}
	if httpRule.Protocol != "http" {
		t.Errorf("rule[3].Protocol = %q, want http", httpRule.Protocol)
	}
	if httpRule.Upstream != "https://google.com" {
		t.Errorf("rule[3].Upstream = %q, want https://google.com", httpRule.Upstream)
	}

	wsRule := cfg.Rules[4]
	if wsRule.Name != "ws-rule" {
		t.Errorf("rule[4].Name = %q, want ws-rule", wsRule.Name)
	}
	if wsRule.Protocol != "ws" {
		t.Errorf("rule[4].Protocol = %q, want ws", wsRule.Protocol)
	}
	if wsRule.Upstream != "wss://echo.example.com/ws" {
		t.Errorf("rule[4].Upstream = %q, want wss://echo.example.com/ws", wsRule.Upstream)
	}
}

func TestParseMissingFile(t *testing.T) {
	_, err := Parse("/nonexistent/config.toml")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestParseInvalidProtocol(t *testing.T) {
	tomlContent := `
			[server]
			control_addr = "127.0.0.1:9527"

			[[rules]]
			name = "bad"
			local_addr = "127.0.0.1:8080"
			remote_addr = "1.2.3.4:80"
			protocol = "invalid"
			`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(tomlContent), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Parse(configPath)
	if err == nil {
		t.Error("expected error for invalid protocol")
	}
}

func TestEnabledField(t *testing.T) {
	t.Run("omitted defaults to true", func(t *testing.T) {
		tomlContent := `
			[server]
			control_addr = "127.0.0.1:9527"

			[[rules]]
			name = "test"
			local_addr = "127.0.0.1:8080"
			remote_addr = "1.2.3.4:80"
			protocol = "tcp"
			`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if len(cfg.Rules) != 1 {
			t.Fatalf("got %d rules, want 1", len(cfg.Rules))
		}
		if !cfg.Rules[0].IsEnabled() {
			t.Error("expected rule to be enabled when omitted from TOML")
		}
		if cfg.Rules[0].Enabled == nil {
			t.Error("expected Enabled to be non-nil after parsing (default applied)")
		}
		if !*cfg.Rules[0].Enabled {
			t.Error("expected *Enabled to be true")
		}
	})

	t.Run("explicit false", func(t *testing.T) {
		tomlContent := `
			[server]
			control_addr = "127.0.0.1:9527"

			[[rules]]
			name = "test"
			local_addr = "127.0.0.1:8080"
			remote_addr = "1.2.3.4:80"
			protocol = "tcp"
			enabled = false
			`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if len(cfg.Rules) != 1 {
			t.Fatalf("got %d rules, want 1", len(cfg.Rules))
		}
		if cfg.Rules[0].IsEnabled() {
			t.Error("expected rule to be disabled when enabled = false in TOML")
		}
		if cfg.Rules[0].Enabled == nil {
			t.Error("expected Enabled to be non-nil when explicitly set to false")
		}
		if *cfg.Rules[0].Enabled {
			t.Error("expected *Enabled to be false")
		}
	})

	t.Run("explicit true", func(t *testing.T) {
		tomlContent := `
			[server]
			control_addr = "127.0.0.1:9527"

			[[rules]]
			name = "test"
			local_addr = "127.0.0.1:8080"
			remote_addr = "1.2.3.4:80"
			protocol = "tcp"
			enabled = true
			`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if len(cfg.Rules) != 1 {
			t.Fatalf("got %d rules, want 1", len(cfg.Rules))
		}
		if !cfg.Rules[0].IsEnabled() {
			t.Error("expected rule to be enabled when enabled = true in TOML")
		}
	})
}

func TestRuleValidate(t *testing.T) {
	tests := []struct {
		name    string
		rule    Rule
		wantErr bool
	}{
		{
			name: "valid tcp",
			rule: Rule{
				Name:       "r1",
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Protocol:   "tcp",
			},
			wantErr: false,
		},
		{
			name: "valid http",
			rule: Rule{
				Name:      "r2",
				LocalAddr: "127.0.0.1:8081",
				Upstream:  "https://google.com",
				Protocol:  "http",
			},
			wantErr: false,
		},
		{
			name: "valid ws",
			rule: Rule{
				Name:      "r3",
				LocalAddr: "127.0.0.1:8082",
				Upstream:  "wss://echo.example.com/ws",
				Protocol:  "ws",
			},
			wantErr: false,
		},
		{
			name: "missing name",
			rule: Rule{
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Protocol:   "tcp",
			},
			wantErr: true,
		},
		{
			name: "tcp missing remote_addr",
			rule: Rule{
				Name:      "r4",
				LocalAddr: "127.0.0.1:8080",
				Protocol:  "tcp",
			},
			wantErr: true,
		},
		{
			name: "tcp with upstream not allowed",
			rule: Rule{
				Name:       "r5",
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Upstream:   "https://example.com",
				Protocol:   "tcp",
			},
			wantErr: true,
		},
		{
			name: "http missing upstream",
			rule: Rule{
				Name:      "r6",
				LocalAddr: "127.0.0.1:8080",
				Protocol:  "http",
			},
			wantErr: true,
		},
		{
			name: "http with remote_addr not allowed",
			rule: Rule{
				Name:       "r7",
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Upstream:   "https://google.com",
				Protocol:   "http",
			},
			wantErr: true,
		},
		{
			name: "http wrong scheme (wss://)",
			rule: Rule{
				Name:      "r8",
				LocalAddr: "127.0.0.1:8080",
				Upstream:  "wss://example.com/ws",
				Protocol:  "http",
			},
			wantErr: true,
		},
		{
			name: "ws wrong scheme (https://)",
			rule: Rule{
				Name:      "r9",
				LocalAddr: "127.0.0.1:8080",
				Upstream:  "https://example.com",
				Protocol:  "ws",
			},
			wantErr: true,
		},
		{
			name: "invalid protocol",
			rule: Rule{
				Name:       "r10",
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Protocol:   "invalid",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.rule.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
func TestTCPConfigIsKeepAlive(t *testing.T) {
	t.Run("nil defaults to true", func(t *testing.T) {
		cfg := TCPConfig{}
		if !cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = true when KeepAlive is nil")
		}
	})
	t.Run("explicit true", func(t *testing.T) {
		cfg := TCPConfig{KeepAlive: boolPtr(true)}
		if !cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = true when KeepAlive = true")
		}
	})
	t.Run("explicit false", func(t *testing.T) {
		cfg := TCPConfig{KeepAlive: boolPtr(false)}
		if cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = false when KeepAlive = false")
		}
	})
}

func TestHTTPConfigIsKeepAlive(t *testing.T) {
	t.Run("nil defaults to true", func(t *testing.T) {
		cfg := HTTPConfig{}
		if !cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = true when KeepAlive is nil")
		}
	})
	t.Run("explicit false", func(t *testing.T) {
		cfg := HTTPConfig{KeepAlive: boolPtr(false)}
		if cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = false when KeepAlive = false")
		}
	})
}

func TestWSConfigIsKeepAlive(t *testing.T) {
	t.Run("nil defaults to true", func(t *testing.T) {
		cfg := WSConfig{}
		if !cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = true when KeepAlive is nil")
		}
	})
	t.Run("explicit false", func(t *testing.T) {
		cfg := WSConfig{KeepAlive: boolPtr(false)}
		if cfg.IsKeepAlive() {
			t.Error("expected IsKeepAlive() = false when KeepAlive = false")
		}
	})
}
func TestParseKeepAliveSections(t *testing.T) {
	t.Run("all sections with keepalive true", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[tcp]
keepalive = true

[http]
keepalive = true

[ws]
keepalive = true

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if !cfg.TCP.IsKeepAlive() {
			t.Error("expected TCP keepalive = true")
		}
		if !cfg.HTTP.IsKeepAlive() {
			t.Error("expected HTTP keepalive = true")
		}
		if !cfg.WS.IsKeepAlive() {
			t.Error("expected WS keepalive = true")
		}
	})

	t.Run("keepalive explicitly false", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[tcp]
keepalive = false

[http]
keepalive = false

[ws]
keepalive = false

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if cfg.TCP.IsKeepAlive() {
			t.Error("expected TCP keepalive = false")
		}
		if cfg.HTTP.IsKeepAlive() {
			t.Error("expected HTTP keepalive = false")
		}
		if cfg.WS.IsKeepAlive() {
			t.Error("expected WS keepalive = false")
		}
	})

	t.Run("sections omitted defaults to true", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if !cfg.TCP.IsKeepAlive() {
			t.Error("expected TCP keepalive default = true")
		}
		if !cfg.HTTP.IsKeepAlive() {
			t.Error("expected HTTP keepalive default = true")
		}
		if !cfg.WS.IsKeepAlive() {
			t.Error("expected WS keepalive default = true")
		}
	})

	t.Run("section present but keepalive field omitted defaults to true", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[tcp]

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if !cfg.TCP.IsKeepAlive() {
			t.Error("expected TCP keepalive default = true when [tcp] present but keepalive omitted")
		}
		if cfg.TCP.KeepAlive == nil {
			t.Error("expected TCP.KeepAlive to be non-nil after parsing (default applied)")
		}
		if !*cfg.TCP.KeepAlive {
			t.Error("expected *TCP.KeepAlive to be true")
		}
	})
}

func TestParseProxySection(t *testing.T) {
	t.Run("proxy section present", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[proxy]
type = "socks5"
address = "127.0.0.1:1080"
username = "user"
password = "pass"

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if cfg.Proxy.Type != "socks5" {
			t.Errorf("Proxy.Type = %q, want socks5", cfg.Proxy.Type)
		}
		if cfg.Proxy.Address != "127.0.0.1:1080" {
			t.Errorf("Proxy.Address = %q, want 127.0.0.1:1080", cfg.Proxy.Address)
		}
		if cfg.Proxy.Username != "user" {
			t.Errorf("Proxy.Username = %q, want user", cfg.Proxy.Username)
		}
		if cfg.Proxy.Password != "pass" {
			t.Errorf("Proxy.Password = %q, want pass", cfg.Proxy.Password)
		}
		if !cfg.Proxy.IsEnabled() {
			t.Error("expected Proxy.IsEnabled() = true")
		}
	})

	t.Run("proxy section omitted", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if cfg.Proxy.IsEnabled() {
			t.Error("expected Proxy.IsEnabled() = false when section omitted")
		}
	})

	t.Run("rule with proxy field", func(t *testing.T) {
		tomlContent := `
[server]
control_addr = "127.0.0.1:9527"

[[rules]]
name = "test"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
proxy = "direct"
`
		cfg, err := ParseString(tomlContent)
		if err != nil {
			t.Fatalf("ParseString() error: %v", err)
		}
		if cfg.Rules[0].Proxy != "direct" {
			t.Errorf("Rule.Proxy = %q, want direct", cfg.Rules[0].Proxy)
		}
	})
}

func TestProxyConfigIsEnabled(t *testing.T) {
	t.Run("empty address", func(t *testing.T) {
		cfg := ProxyConfig{}
		if cfg.IsEnabled() {
			t.Error("expected IsEnabled() = false when Address is empty")
		}
	})
	t.Run("with address", func(t *testing.T) {
		cfg := ProxyConfig{Address: "127.0.0.1:1080"}
		if !cfg.IsEnabled() {
			t.Error("expected IsEnabled() = true when Address is set")
		}
	})
}

func TestRuleProxyValidation(t *testing.T) {
	tests := []struct {
		name    string
		rule    Rule
		wantErr bool
	}{
		{
			name: "empty proxy (inherit global)",
			rule: Rule{
				Name: "r1", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
			},
			wantErr: false,
		},
		{
			name: "direct proxy",
			rule: Rule{
				Name: "r2", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "direct",
			},
			wantErr: false,
		},
		{
			name: "valid socks5 url",
			rule: Rule{
				Name: "r3", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "socks5://10.0.0.1:1080",
			},
			wantErr: false,
		},
		{
			name: "valid http url",
			rule: Rule{
				Name: "r4", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "http://10.0.0.1:8080",
			},
			wantErr: false,
		},
		{
			name: "invalid proxy scheme",
			rule: Rule{
				Name: "r5", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "ftp://10.0.0.1:1080",
			},
			wantErr: true,
		},
		{
			name: "invalid proxy url - missing host",
			rule: Rule{
				Name: "r6", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "socks5://",
			},
			wantErr: true,
		},
		{
			name: "socks5 url with userinfo",
			rule: Rule{
				Name: "r7", LocalAddr: "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80", Protocol: "tcp",
				Proxy: "socks5://user:pass@10.0.0.1:1080",
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.rule.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
