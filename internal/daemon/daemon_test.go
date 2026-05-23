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
local_addr = "127.0.0.1:0"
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
		LocalAddr:  "127.0.0.1:0",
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
local_addr = "127.0.0.1:0"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`)
	d := New(cfg)
	d.Start()
	defer d.Shutdown()

	_ = d.RemoveRule("r1")
}

func TestUpdateRule(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	initialTOML := `[server]
pid_file = "` + tmpDir + `/rproxy.pid"

[[rules]]
name = "original-rule"
local_addr = "127.0.0.1:0"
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

	// Verify original rule exists
	rules := d.ListRules()
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rules))
	}
	if rules[0].Rule.Name != "original-rule" {
		t.Fatalf("expected 'original-rule', got %q", rules[0].Rule.Name)
	}

	// Update to a new rule
	updatedRule := config.Rule{
		Name:       "updated-rule",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:443",
		Protocol:   "tcp",
	}
	if err := d.UpdateRule("original-rule", updatedRule); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}

	// Verify new rule exists
	rules = d.ListRules()
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule after update, got %d", len(rules))
	}
	if rules[0].Rule.Name != "updated-rule" {
		t.Errorf("expected 'updated-rule', got %q", rules[0].Rule.Name)
	}
	if rules[0].Rule.RemoteAddr != "127.0.0.1:443" {
		t.Errorf("expected remote '127.0.0.1:443', got %q", rules[0].Rule.RemoteAddr)
	}

	// Verify config file contains updated rule, not original
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "updated-rule") {
		t.Errorf("config file should contain 'updated-rule', got:\n%s", content)
	}
	if strings.Contains(content, "original-rule") {
		t.Errorf("config file should NOT contain 'original-rule', got:\n%s", content)
	}
}

func TestUpdateRuleNotFound(t *testing.T) {
	cfg, _ := config.ParseString(`[server]`)
	d := New(cfg)
	d.Start()
	defer d.Shutdown()

	newRule := config.Rule{
		Name:       "nonexistent",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:443",
		Protocol:   "tcp",
	}
	err := d.UpdateRule("nonexistent", newRule)
	if err == nil {
		t.Error("expected error for nonexistent rule, got nil")
	}
}

func TestStartWithDisabledRule(t *testing.T) {
	cfg, _ := config.ParseString(`[server]
[[rules]]
name = "disabled-rule"
local_addr = "127.0.0.1:0"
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

// TestListRuleOrderStability verifies that the rules listing order remains
// stable after pause/resume/update. Regression test: previously these
// operations would shuffle a rule's position in the list because the
// underlying map iteration order is randomized by Go.
func TestListRuleOrderStability(t *testing.T) {
	cfg, _ := config.ParseString(`[server]`)
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	names := []string{"alpha", "bravo", "charlie", "delta", "echo"}
	for _, n := range names {
		r := config.Rule{
			Name:       n,
			LocalAddr:  "127.0.0.1:0",
			RemoteAddr: "127.0.0.1:80",
			Protocol:   "tcp",
		}
		if err := d.AddRule(r); err != nil {
			t.Fatalf("AddRule %q: %v", n, err)
		}
	}

	listNames := func() []string {
		dtos := d.ListRuleDTOs()
		out := make([]string, len(dtos))
		for i, r := range dtos {
			out[i] = r.Name
		}
		return out
	}

	initial := listNames()
	if len(initial) != len(names) {
		t.Fatalf("expected %d rules, got %d", len(names), len(initial))
	}
	for i, want := range names {
		if initial[i] != want {
			t.Fatalf("initial order: want %v, got %v", names, initial)
		}
	}

	// Pause a middle rule — must stay in place.
	if err := d.PauseRule("charlie"); err != nil {
		t.Fatalf("PauseRule: %v", err)
	}
	after := listNames()
	for i, want := range names {
		if after[i] != want {
			t.Errorf("after pause: want %v, got %v", names, after)
			break
		}
	}

	// Resume — must still stay in place.
	if err := d.ResumeRule("charlie"); err != nil {
		t.Fatalf("ResumeRule: %v", err)
	}
	after = listNames()
	for i, want := range names {
		if after[i] != want {
			t.Errorf("after resume: want %v, got %v", names, after)
			break
		}
	}

	// Update a middle rule — must keep its position.
	updated := config.Rule{
		Name:       "bravo-renamed",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:81",
		Protocol:   "tcp",
	}
	if err := d.UpdateRule("bravo", updated); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}
	expected := []string{"alpha", "bravo-renamed", "charlie", "delta", "echo"}
	after = listNames()
	for i, want := range expected {
		if after[i] != want {
			t.Errorf("after update: want %v, got %v", expected, after)
			break
		}
	}

	// Add a new rule — must go to the end.
	if err := d.AddRule(config.Rule{
		Name:       "foxtrot",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:80",
		Protocol:   "tcp",
	}); err != nil {
		t.Fatalf("AddRule foxtrot: %v", err)
	}
	after = listNames()
	if after[len(after)-1] != "foxtrot" {
		t.Errorf("new rule should be appended at end, got %v", after)
	}
}
func TestExportConfigKeepAliveSections(t *testing.T) {
	cfg, _ := config.ParseString(`[server]
[tcp]
keepalive = true

[http]
keepalive = false

[ws]

[[rules]]
name = "test-tcp"
local_addr = "127.0.0.1:0"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`)
	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	content, err := d.ExportConfig()
	if err != nil {
		t.Fatalf("ExportConfig: %v", err)
	}

	if !strings.Contains(content, "[tcp]") {
		t.Error("ExportConfig missing [tcp] section")
	}
	if !strings.Contains(content, "[http]") {
		t.Error("ExportConfig missing [http] section")
	}
	if !strings.Contains(content, "[ws]") {
		t.Error("ExportConfig missing [ws] section")
	}
	if !strings.Contains(content, "keepalive = true") {
		t.Error("ExportConfig missing keepalive = true")
	}
	if !strings.Contains(content, "keepalive = false") {
		t.Error("ExportConfig missing keepalive = false")
	}
}
