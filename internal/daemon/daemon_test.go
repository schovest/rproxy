package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rproxy/internal/config"
)

func TestSaveConfig(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	initialTOML := `[server]
control_addr = "127.0.0.1:9527"
pid_file = "` + tmpDir + `/rproxy.pid"

[[rules]]
name = "test-tcp"
local_addr = "127.0.0.1:59080"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`
	os.WriteFile(cfgPath, []byte(initialTOML), 0644)

	cfg, err := config.Parse(cfgPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	d := New(cfg, cfgPath)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	newRule := config.Rule{
		Name:       "test-udp",
		LocalAddr:  "127.0.0.1:59081",
		RemoteAddr: "127.0.0.1:53",
		Protocol:   "udp",
	}
	enabled := true
	newRule.Enabled = &enabled

	if err := d.AddRule(newRule); err != nil {
		t.Fatalf("AddRule: %v", err)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "test-udp") {
		t.Errorf("config file should contain 'test-udp', got:\n%s", content)
	}

	cfg2, err := config.Parse(cfgPath)
	if err != nil {
		t.Fatalf("Parse saved config: %v", err)
	}
	if len(cfg2.Rules) != 2 {
		t.Errorf("expected 2 rules, got %d", len(cfg2.Rules))
	}
}

func TestSaveConfigNoPath(t *testing.T) {
	cfg, _ := config.ParseString(`[server]
[[rules]]
name = "r1"
local_addr = "127.0.0.1:59082"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`)
	d := New(cfg)
	d.Start()
	defer d.Shutdown()

	_ = d.RemoveRule("r1")
}

func TestStartWithDisabledRule(t *testing.T) {
	cfg, _ := config.ParseString(`[server]
[[rules]]
name = "disabled-rule"
local_addr = "127.0.0.1:59083"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
enabled = false
`)
	d := New(cfg)
	d.Start()
	defer d.Shutdown()

	rules := d.ListRules()
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rules))
	}
	if rules[0].Rule.IsEnabled() {
		t.Error("disabled rule should not be enabled")
	}
	if rules[0].Listener != nil {
		t.Error("disabled rule should not have listener")
	}
}
