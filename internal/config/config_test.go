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
	name = "ip-rule"
	local_addr = "127.0.0.1:8080"
	remote_addr = "192.168.1.100:80"
	protocol = "tcp"
	mode = "ip"

	[[rules]]
	name = "domain-rule"
	local_addr = "127.0.0.1:8081"
	remote_addr = "example.com:443"
	protocol = "tcp"
	mode = "domain"

	[[rules]]
	name = "udp-rule"
	local_addr = "127.0.0.1:5353"
	remote_addr = "8.8.8.8:53"
	protocol = "udp"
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
	if len(cfg.Rules) != 3 {
		t.Fatalf("got %d rules, want 3", len(cfg.Rules))
	}

	ipRule := cfg.Rules[0]
	if ipRule.Name != "ip-rule" {
		t.Errorf("rule[0].Name = %q", ipRule.Name)
	}
	if ipRule.Mode != "ip" {
		t.Errorf("rule[0].Mode = %q, want ip", ipRule.Mode)
	}
	if ipRule.Protocol != "tcp" {
		t.Errorf("rule[0].Protocol = %q, want tcp", ipRule.Protocol)
	}

	domainRule := cfg.Rules[1]
	if domainRule.Mode != "domain" {
		t.Errorf("rule[1].Mode = %q, want domain", domainRule.Mode)
	}

	udpRule := cfg.Rules[2]
	if udpRule.Protocol != "udp" {
		t.Errorf("rule[2].Protocol = %q, want udp", udpRule.Protocol)
	}
}

func TestModeAutoDetection(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		mode       string
		wantMode   string
	}{
		{"ipv4", "192.168.1.1:80", "", "ip"},
		{"ipv6", "[::1]:80", "", "ip"},
		{"domain", "example.com:443", "", "domain"},
		{"localhost", "localhost:8080", "", "domain"},
		{"explicit-ip-override", "example.com:80", "ip", "ip"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Rule{
				RemoteAddr: tt.remoteAddr,
				Mode:       tt.mode,
			}
			r.DetectMode()
			if r.Mode != tt.wantMode {
				t.Errorf("DetectMode() = %q, want %q", r.Mode, tt.wantMode)
			}
		})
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
				Mode:       "ip",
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
			name: "missing local addr",
			rule: Rule{
				Name:       "r1",
				RemoteAddr: "1.2.3.4:80",
				Protocol:   "tcp",
			},
			wantErr: true,
		},
		{
			name: "missing remote addr",
			rule: Rule{
				Name:      "r1",
				LocalAddr: "127.0.0.1:8080",
				Protocol:  "tcp",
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
