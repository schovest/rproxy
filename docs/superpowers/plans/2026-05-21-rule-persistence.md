# 规则持久化 & 编辑功能 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 rproxy 所有入口（WebUI/GUI/CLI）的规则变更自动持久化到 TOML 配置文件，并支持规则编辑。

**Architecture:** 在 `daemon.go` 底层新增 `saveConfig()` 方法，每个规则变更操作成功后自动调用。规则结构体新增 `Enabled` 字段（`*bool`，nil=true 兼容旧配置）。新增 `UpdateRule()` 方法支持规则编辑。前端 RuleModal 复用为编辑模式。

**Tech Stack:** Go 1.26+, BurntSushi/toml v1.6.0, Svelte 5, TypeScript

---

## File Structure

| File | Action | Responsibility |
|------|--------|---------------|
| `internal/config/config.go` | Modify | 新增 `Enabled *bool` 字段、`IsEnabled()` 辅助方法 |
| `internal/config/config_test.go` | Modify | 测试 `Enabled` 字段解析和 `IsEnabled()` |
| `internal/daemon/daemon.go` | Modify | 新增 `configPath`、`saveConfig()`、`UpdateRule()`；修改 `New()`/`Start()`/`AddRule()`/`RemoveRule()`/`PauseRule()`/`ResumeRule()`/`ExportConfig()`/`ImportConfig()` |
| `internal/daemon/daemon_test.go` | Create | 测试 `saveConfig()`、`UpdateRule()`、`Enabled` 启动逻辑 |
| `internal/daemon/ipc.go` | Modify | 新增 `update` IPC 命令 |
| `internal/ui/bindings.go` | Modify | 新增 `UpdateRule` 方法 |
| `internal/ui/webserver.go` | Modify | 注册 `UpdateRule` 路由和 dispatch |
| `cmd/rproxy/main.go` | Modify | 传递 configPath 给 daemon；新增 `update` CLI 子命令 |
| `frontend/src/lib/api.ts` | Modify | 新增 `api.rules.update()`、`enabled` 字段 |
| `frontend/src/lib/stores/rules.ts` | Modify | 新增 `update()` 方法 |
| `frontend/src/components/RuleModal.svelte` | Modify | 支持编辑模式 |
| `frontend/src/routes/RulesPage.svelte` | Modify | 新增编辑按钮 |

---

### Task 1: config.Rule 新增 Enabled 字段

**Files:**
- Modify: `internal/config/config.go:18-26`
- Modify: `internal/config/config_test.go`

- [ ] **Step 1: 在 Rule 结构体中添加 Enabled 字段**

在 `internal/config/config.go` 中修改 `Rule` 结构体：

```go
type Rule struct {
	Name       string   `toml:"name"`
	LocalAddr  string   `toml:"local_addr"`
	RemoteAddr string   `toml:"remote_addr"`
	Upstream   string   `toml:"upstream"`
	Protocol   string   `toml:"protocol"`
	Mode       string   `toml:"mode"`
	Plugins    []string `toml:"plugins"`
	Enabled    *bool    `toml:"enabled,omitempty"`
}
```

新增 `IsEnabled()` 辅助方法：

```go
// IsEnabled returns true if the rule is enabled. nil (absent in TOML) is
// treated as enabled for backward compatibility.
func (r *Rule) IsEnabled() bool {
	return r.Enabled == nil || *r.Enabled
}
```

- [ ] **Step 2: 在 Parse() 和 ParseString() 中设置 Enabled 默认值**

在 `internal/config/config.go` 的 `Parse()` 函数中，在验证循环之前添加：

```go
for i := range cfg.Rules {
	if cfg.Rules[i].Enabled == nil {
		cfg.Rules[i].Enabled = boolPtr(true)
	}
}
```

在 `ParseString()` 中做同样的事。

新增辅助函数：

```go
func boolPtr(v bool) *bool {
	return &v
}
```

- [ ] **Step 3: 编写测试**

在 `internal/config/config_test.go` 中添加：

```go
func TestEnabledField(t *testing.T) {
	// Test: omitted enabled → defaults to true
	tomlContent := `
[server]
[[rules]]
name = "r1"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	os.WriteFile(configPath, []byte(tomlContent), 0644)

	cfg, err := Parse(configPath)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if !cfg.Rules[0].IsEnabled() {
		t.Error("omitted enabled should default to true")
	}
	if cfg.Rules[0].Enabled == nil || *cfg.Rules[0].Enabled != true {
		t.Error("Enabled should be *true after Parse")
	}

	// Test: explicit enabled = false
	tomlDisabled := `
[server]
[[rules]]
name = "r2"
local_addr = "127.0.0.1:8080"
remote_addr = "1.2.3.4:80"
protocol = "tcp"
enabled = false
`
	configPath2 := filepath.Join(tmpDir, "config2.toml")
	os.WriteFile(configPath2, []byte(tomlDisabled), 0644)

	cfg2, err := Parse(configPath2)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg2.Rules[0].IsEnabled() {
		t.Error("explicit enabled=false should be disabled")
	}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -v -run TestEnabledField`
Expected: PASS

- [ ] **Step 5: 运行全部现有测试确认无回归**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -v`
Expected: ALL PASS

- [ ] **Step 6: 提交**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat: add Enabled field to Rule with backward-compatible defaults"
```

---

### Task 2: daemon 层新增 configPath 和 saveConfig()

**Files:**
- Modify: `internal/daemon/daemon.go:34-55`
- Create: `internal/daemon/daemon_test.go`

- [ ] **Step 1: 修改 Daemon 结构体和 New() 函数**

在 `internal/daemon/daemon.go` 的 `Daemon` 结构体中新增字段：

```go
type Daemon struct {
	cfg        *config.Config
	rules      map[string]*RuleInfo
	rulesMu    sync.RWMutex
	ctx        context.Context
	cancel     context.CancelFunc
	pluginReg  map[string]plugin.Plugin
	startedAt  time.Time
	configPath string // path to the TOML file for auto-save
}
```

修改 `New()` 接受可选的 configPath：

```go
// New creates a new Daemon from a parsed Config.
// configPath is the path to the original config file; if non-empty, rule
// changes are persisted back to this file automatically.
func New(cfg *config.Config, configPath ...string) *Daemon {
	cp := ""
	if len(configPath) > 0 {
		cp = configPath[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Daemon{
		cfg:        cfg,
		rules:      make(map[string]*RuleInfo),
		ctx:        ctx,
		cancel:     cancel,
		pluginReg:  make(map[string]plugin.Plugin),
		startedAt:  time.Now(),
		configPath: cp,
	}
}
```

- [ ] **Step 2: 实现 saveConfig() 方法**

在 `internal/daemon/daemon.go` 中新增：

```go
// saveConfig writes the current in-memory configuration back to the TOML file.
// It is called automatically after every rule mutation. Errors are logged but
// do not block the caller.
func (d *Daemon) saveConfig() {
	if d.configPath == "" {
		log.Printf("WARN: no config file path, skipping save")
		return
	}

	// Snapshot rules under lock
	d.rulesMu.RLock()
	rules := make([]config.Rule, 0, len(d.rules))
	for _, info := range d.rules {
		r := info.Rule
		if r.IsEnabled() && r.Enabled != nil && *r.Enabled == true {
			// Omit enabled=true from TOML for cleaner output
			r.Enabled = nil
		}
		rules = append(rules, r)
	}
	d.rulesMu.RUnlock()

	cfg := &config.Config{
		Server: d.cfg.Server,
		Rules:  rules,
	}

	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		log.Printf("ERROR: failed to encode config: %v", err)
		return
	}

	// Atomic write: tmp file then rename
	tmpPath := d.configPath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0644); err != nil {
		log.Printf("ERROR: failed to write config tmp: %v", err)
		return
	}
	if err := os.Rename(tmpPath, d.configPath); err != nil {
		log.Printf("ERROR: failed to rename config: %v", err)
		return
	}
}
```

需要在 import 中添加 `"github.com/BurntSushi/toml"`。

- [ ] **Step 3: 在规则变更方法中调用 saveConfig()**

修改 `AddRule()`:

```go
func (d *Daemon) AddRule(rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := d.addRule(rule); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}
```

修改 `RemoveRule()`，在 `delete(d.rules, name)` 后、return 前添加 `d.saveConfig()`：

```go
func (d *Daemon) RemoveRule(name string) error {
	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	info, exists := d.rules[name]
	if !exists {
		return fmt.Errorf("rule %q not found", name)
	}

	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] close proxy: %v", name, err)
	}
	delete(d.rules, name)
	log.Printf("[%s] rule removed", name)
	d.saveConfig()
	return nil
}
```

注意：`saveConfig()` 在 `rulesMu` 锁内调用。由于 `saveConfig()` 只获取读锁，而当前已经持有写锁，这在 Go 的 `sync.RWMutex` 中会死锁。需要调整：先在锁内收集数据，锁外再写文件。

重构 `saveConfig()` 为内部不取锁的版本，改为接收规则快照：

```go
func (d *Daemon) saveConfig() {
	if d.configPath == "" {
		log.Printf("WARN: no config file path, skipping save")
		return
	}

	// Snapshot rules under lock
	d.rulesMu.RLock()
	rules := make([]config.Rule, 0, len(d.rules))
	for _, info := range d.rules {
		r := info.Rule
		if r.Enabled != nil && *r.Enabled == true {
			r.Enabled = nil
		}
		rules = append(rules, r)
	}
	serverCfg := d.cfg.Server
	d.rulesMu.RUnlock()

	cfg := &config.Config{
		Server: serverCfg,
		Rules:  rules,
	}

	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		log.Printf("ERROR: failed to encode config: %v", err)
		return
	}

	tmpPath := d.configPath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0644); err != nil {
		log.Printf("ERROR: failed to write config tmp: %v", err)
		return
	}
	if err := os.Rename(tmpPath, d.configPath); err != nil {
		log.Printf("ERROR: failed to rename config: %v", err)
		return
	}
}
```

对于 `RemoveRule()` 和 `PauseRule()`（持写锁的方法），改为先释放锁再保存：

```go
func (d *Daemon) RemoveRule(name string) error {
	d.rulesMu.Lock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", name)
	}
	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] close proxy: %v", name, err)
	}
	delete(d.rules, name)
	log.Printf("[%s] rule removed", name)
	d.rulesMu.Unlock()

	d.saveConfig()
	return nil
}
```

同理修改 `PauseRule()`：

```go
func (d *Daemon) PauseRule(name string) error {
	d.rulesMu.Lock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", name)
	}
	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] pause close: %v", name, err)
	}
	info.Listener = nil
	info.StartedAt = time.Time{}
	info.Rule.Enabled = boolPtr(false)
	log.Printf("[%s] rule paused", name)
	d.rulesMu.Unlock()

	d.saveConfig()
	return nil
}
```

修改 `ResumeRule()`：

```go
func (d *Daemon) ResumeRule(name string) error {
	d.rulesMu.RLock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.RUnlock()
		return fmt.Errorf("rule %q not found", name)
	}
	rule := info.Rule
	rule.Enabled = boolPtr(true)
	d.rulesMu.RUnlock()

	d.rulesMu.Lock()
	delete(d.rules, name)
	d.rulesMu.Unlock()

	if err := d.addRule(rule); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}
```

修改 `ImportConfig()`：

```go
func (d *Daemon) ImportConfig(tomlContent string) error {
	cfg, err := config.ParseString(tomlContent)
	if err != nil {
		return err
	}
	for _, info := range d.ListRules() {
		d.RemoveRule(info.Rule.Name)
	}
	d.cfg = cfg
	if err := d.Start(); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}
```

新增 `boolPtr` 辅助函数（如果 config 包没有导出）：

```go
func boolPtr(v bool) *bool {
	return &v
}
```

- [ ] **Step 4: 修改 Start() 支持 Enabled=false 的规则**

```go
func (d *Daemon) Start() error {
	for i := range d.cfg.Rules {
		rule := d.cfg.Rules[i]
		if !rule.IsEnabled() {
			// Load disabled rules into the map but don't start proxies
			d.rulesMu.Lock()
			d.rules[rule.Name] = &RuleInfo{
				Rule:  rule,
				Proxy: &noopProxy{},
			}
			d.rulesMu.Unlock()
			log.Printf("[%s] rule loaded (disabled)", rule.Name)
			continue
		}
		if err := d.addRule(rule); err != nil {
			log.Printf("WARN: failed to start rule %q: %v", rule.Name, err)
		}
	}
	log.Printf("daemon started with %d/%d rules active", len(d.rules), len(d.cfg.Rules))
	return nil
}
```

新增 `noopProxy` 用于暂停/禁用规则的占位：

```go
// noopProxy is a no-op proxy used for disabled/paused rules.
// It satisfies the Proxy interface but does nothing.
type noopProxy struct{}

func (n *noopProxy) Close() error                    { return nil }
func (n *noopProxy) ConnCount() int64                { return 0 }
func (n *noopProxy) Stats() proxy.ProxyStatsSnapshot { return proxy.ProxyStatsSnapshot{} }
```

- [ ] **Step 5: 修改 ExportConfig() 包含 Enabled 状态**

```go
func (d *Daemon) ExportConfig() (string, error) {
	var buf bytes.Buffer
	buf.WriteString("[server]\n")
	buf.WriteString(fmt.Sprintf("control_addr = %q\n", d.cfg.Server.ControlAddr))
	buf.WriteString(fmt.Sprintf("pid_file = %q\n\n", d.cfg.Server.PidFile))

	for _, info := range d.ListRules() {
		buf.WriteString("[[rules]]\n")
		buf.WriteString(fmt.Sprintf("name = %q\n", info.Rule.Name))
		buf.WriteString(fmt.Sprintf("local_addr = %q\n", info.Rule.LocalAddr))
		if info.Rule.RemoteAddr != "" {
			buf.WriteString(fmt.Sprintf("remote_addr = %q\n", info.Rule.RemoteAddr))
		}
		if info.Rule.Upstream != "" {
			buf.WriteString(fmt.Sprintf("upstream = %q\n", info.Rule.Upstream))
		}
		buf.WriteString(fmt.Sprintf("protocol = %q\n", info.Rule.Protocol))
		if !info.Rule.IsEnabled() {
			buf.WriteString("enabled = false\n")
		}
		buf.WriteString("\n")
	}
	return buf.String(), nil
}
```

- [ ] **Step 6: 编写 daemon_test.go**

```go
package daemon

import (
	"os"
	"path/filepath"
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
local_addr = "127.0.0.1:19080"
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

	// Add a new rule
	newRule := config.Rule{
		Name:       "test-udp",
		LocalAddr:  "127.0.0.1:19081",
		RemoteAddr: "127.0.0.1:53",
		Protocol:   "udp",
	}
	enabled := true
	newRule.Enabled = &enabled

	if err := d.AddRule(newRule); err != nil {
		t.Fatalf("AddRule: %v", err)
	}

	// Verify config file was updated
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	if !contains(content, "test-udp") {
		t.Errorf("config file should contain 'test-udp', got:\n%s", content)
	}

	// Parse the saved file to verify it's valid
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
local_addr = "127.0.0.1:19080"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`)
	d := New(cfg) // no configPath
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	// RemoveRule should not panic when configPath is empty
	_ = d.RemoveRule("r1")
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || stringContains(s, substr))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
```

- [ ] **Step 7: 运行测试**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -v -run TestSaveConfig`
Expected: PASS

- [ ] **Step 8: 运行全部测试确认无回归**

Run: `cd /data/mine/rproxy && go test ./... 2>&1 | head -50`
Expected: ALL PASS

- [ ] **Step 9: 提交**

```bash
git add internal/daemon/daemon.go internal/daemon/daemon_test.go
git commit -m "feat: daemon auto-saves config on rule changes with Enabled support"
```

---

### Task 3: 新增 UpdateRule 方法

**Files:**
- Modify: `internal/daemon/daemon.go`
- Modify: `internal/daemon/daemon_test.go`

- [ ] **Step 1: 在 daemon.go 中实现 UpdateRule**

```go
// UpdateRule replaces an existing rule with a new configuration.
// The old rule is stopped and removed, then the new one is started.
func (d *Daemon) UpdateRule(originalName string, rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}

	// Stop the old rule
	d.rulesMu.Lock()
	info, exists := d.rules[originalName]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", originalName)
	}
	if info.Listener != nil {
		if err := info.Proxy.Close(); err != nil {
			log.Printf("[%s] close proxy for update: %v", originalName, err)
		}
	}
	delete(d.rules, originalName)
	d.rulesMu.Unlock()

	// Start the new rule
	if err := d.addRule(rule); err != nil {
		return err
	}

	d.saveConfig()
	return nil
}
```

- [ ] **Step 2: 编写 UpdateRule 测试**

在 `internal/daemon/daemon_test.go` 中添加：

```go
func TestUpdateRule(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	initialTOML := `[server]
[[rules]]
name = "old-name"
local_addr = "127.0.0.1:19082"
remote_addr = "127.0.0.1:80"
protocol = "tcp"
`
	os.WriteFile(cfgPath, []byte(initialTOML), 0644)

	cfg, _ := config.Parse(cfgPath)
	d := New(cfg, cfgPath)
	d.Start()
	defer d.Shutdown()

	// Update the rule
	newRule := config.Rule{
		Name:       "new-name",
		LocalAddr:  "127.0.0.1:19083",
		RemoteAddr: "127.0.0.1:8080",
		Protocol:   "tcp",
	}
	if err := d.UpdateRule("old-name", newRule); err != nil {
		t.Fatalf("UpdateRule: %v", err)
	}

	rules := d.ListRules()
	found := false
	for _, r := range rules {
		if r.Rule.Name == "new-name" {
			found = true
		}
	}
	if !found {
		t.Error("new-name rule not found after update")
	}

	// Verify config file was updated
	data, _ := os.ReadFile(cfgPath)
	content := string(data)
	if !contains(content, "new-name") {
		t.Errorf("config file should contain 'new-name', got:\n%s", content)
	}
	if contains(content, "old-name") {
		t.Errorf("config file should not contain 'old-name', got:\n%s", content)
	}
}

func TestUpdateRuleNotFound(t *testing.T) {
	cfg, _ := config.ParseString(`[server]`)
	d := New(cfg)
	d.Start()
	defer d.Shutdown()

	err := d.UpdateRule("nonexistent", config.Rule{
		Name:      "x",
		LocalAddr: "127.0.0.1:19084",
		Protocol:  "tcp",
		RemoteAddr: "127.0.0.1:80",
	})
	if err == nil {
		t.Error("expected error for nonexistent rule")
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -v -run TestUpdateRule`
Expected: PASS

- [ ] **Step 4: 提交**

```bash
git add internal/daemon/daemon.go internal/daemon/daemon_test.go
git commit -m "feat: add UpdateRule method for in-place rule editing"
```

---

### Task 4: 传递 configPath 给 daemon（所有入口）

**Files:**
- Modify: `cmd/rproxy/main.go:41`
- Modify: `internal/ui/app.go:27`
- Modify: `internal/ui/app_server.go:17`
- Modify: `internal/ui/app_desktop.go:82`

- [ ] **Step 1: 修改 App 结构体存储 configPath**

在 `internal/ui/app.go` 中：

```go
type App struct {
	daemon     *daemon.Daemon
	cfg        *config.Config
	version    string
	ctx        context.Context
	cancel     context.CancelFunc
	configPath string
}

func NewApp(cfg *config.Config, version string, configPath ...string) *App {
	cp := ""
	if len(configPath) > 0 {
		cp = configPath[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &App{cfg: cfg, version: version, ctx: ctx, cancel: cancel, configPath: cp}
}
```

修改 `app_server.go` 的 `Run()`：

```go
func (a *App) Run(webOnly bool, listenAddr string) error {
	a.daemon = daemon.New(a.cfg, a.configPath)
	// ...rest unchanged
}
```

修改 `app_desktop.go` 的 `Run()`：

```go
func (a *App) Run(webOnly bool, listenAddr string) error {
	// ...defer recover unchanged...
	a.daemon = daemon.New(a.cfg, a.configPath)
	// ...rest unchanged
}
```

- [ ] **Step 2: 修改 CLI 入口传递 configPath**

在 `cmd/rproxy/main.go` 的 `runCmd` 中：

```go
d := daemon.New(cfg, configPath)
```

在 `uiCmd` (cli_server.go) 中：

```go
app := ui.NewApp(cfg, version, configPath)
```

在 `cli_desktop.go` 的 `main()` 中：

```go
app := ui.NewApp(cfg, version, *configFile)
```

- [ ] **Step 3: 编译验证**

Run: `cd /data/mine/rproxy && go build -tags server ./cmd/rproxy/`
Expected: 编译成功，无错误

- [ ] **Step 4: 提交**

```bash
git add cmd/rproxy/main.go cmd/rproxy/cli_server.go cmd/rproxy/cli_desktop.go internal/ui/app.go internal/ui/app_server.go internal/ui/app_desktop.go
git commit -m "feat: pass configPath to daemon for auto-save support"
```

---

### Task 5: IPC 新增 update 命令

**Files:**
- Modify: `internal/daemon/ipc.go`
- Modify: `cmd/rproxy/main.go`

- [ ] **Step 1: 修改 IPCMessage 结构体**

在 `internal/daemon/ipc.go` 中，`IPCMessage` 新增字段：

```go
type IPCMessage struct {
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	LocalAddr  string `json:"local_addr,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	// For update: Name is the original name, new rule fields are separate
	NewName      string `json:"new_name,omitempty"`
}
```

- [ ] **Step 2: 新增 IPCClient.UpdateRule()**

```go
func (c *IPCClient) UpdateRule(originalName string, rule config.Rule) error {
	resp, err := c.Send(IPCMessage{
		Type:       "update",
		Name:       originalName,
		NewName:    rule.Name,
		LocalAddr:  rule.LocalAddr,
		RemoteAddr: rule.RemoteAddr,
		Upstream:   rule.Upstream,
		Protocol:   rule.Protocol,
	})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}
```

- [ ] **Step 3: 在 handleConn switch 中添加 update case**

```go
case "update":
	if msg.Name == "" {
		s.writeResponse(conn, IPCResponse{Type: "error", Message: "original name is required"})
		return
	}
	newName := msg.NewName
	if newName == "" {
		newName = msg.Name
	}
	rule := config.Rule{
		Name:       newName,
		LocalAddr:  msg.LocalAddr,
		RemoteAddr: msg.RemoteAddr,
		Protocol:   msg.Protocol,
		Upstream:   msg.Upstream,
	}
	if err := s.daemon.UpdateRule(msg.Name, rule); err != nil {
		s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
	} else {
		s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule updated"})
	}
```

- [ ] **Step 4: 在 CLI main.go 中新增 update 子命令**

```go
var updateCmd = &cobra.Command{
	Use:   "update <name>",
	Short: "Update a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		local, _ := cmd.Flags().GetString("local")
		remote, _ := cmd.Flags().GetString("remote")
		proto, _ := cmd.Flags().GetString("proto")
		upstream, _ := cmd.Flags().GetString("upstream")
		newName, _ := cmd.Flags().GetString("new-name")

		client := daemon.NewIPCClient(getControlAddr())
		return client.UpdateRule(args[0], config.Rule{
			Name:       newName,
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
		})
	},
}
```

在 `init()` 中注册：

```go
rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd, updateCmd)

updateCmd.Flags().String("local", "", "Local listen address")
updateCmd.Flags().String("remote", "", "Remote target address")
updateCmd.Flags().String("upstream", "", "Upstream URL (for http/ws)")
updateCmd.Flags().String("proto", "", "Protocol: tcp, udp, http, ws")
updateCmd.Flags().String("new-name", "", "New rule name (defaults to original)")
```

- [ ] **Step 5: 编译验证**

Run: `cd /data/mine/rproxy && go build -tags server ./cmd/rproxy/`
Expected: 编译成功

- [ ] **Step 6: 提交**

```bash
git add internal/daemon/ipc.go cmd/rproxy/main.go
git commit -m "feat: add IPC update command and CLI update subcommand"
```

---

### Task 6: WebUI 后端新增 UpdateRule

**Files:**
- Modify: `internal/ui/bindings.go`
- Modify: `internal/ui/webserver.go`

- [ ] **Step 1: 在 RuleService 中添加 UpdateRule 方法**

在 `internal/ui/bindings.go` 的 `RuleService` 中新增：

```go
func (s *RuleService) UpdateRule(originalName, name, localAddr, remoteAddr, upstream, protocol string) error {
	rule := config.Rule{
		Name:       name,
		LocalAddr:  localAddr,
		RemoteAddr: remoteAddr,
		Upstream:   upstream,
		Protocol:   protocol,
	}
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := s.daemon.UpdateRule(originalName, rule); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}
```

- [ ] **Step 2: 在 webserver.go 中注册路由**

在 `WebServer.Handler()` 的 mux 注册中添加：

```go
mux.HandleFunc("/api/RuleService/UpdateRule", ws.wrapToPOST(ws.handleCallBinding))
```

在 `dispatchRuleService` switch 中添加 case：

```go
case "UpdateRule":
	if len(args) < 6 {
		return nil, nil
	}
	return nil, ws.ruleSvc.UpdateRule(strArg(args, 0), strArg(args, 1), strArg(args, 2), strArg(args, 3), strArg(args, 4), strArg(args, 5))
```

- [ ] **Step 3: 编译验证**

Run: `cd /data/mine/rproxy && go build -tags server ./cmd/rproxy/`
Expected: 编译成功

- [ ] **Step 4: 提交**

```bash
git add internal/ui/bindings.go internal/ui/webserver.go
git commit -m "feat: add UpdateRule to WebUI API"
```

---

### Task 7: 前端 — API 层和 store

**Files:**
- Modify: `frontend/src/lib/api.ts`
- Modify: `frontend/src/lib/stores/rules.ts`

- [ ] **Step 1: 在 api.ts 中添加 update 方法和 enabled 字段**

修改 `RuleDTO` 接口，添加 `enabled` 字段：

```typescript
export interface RuleDTO {
  name: string;
  local_addr: string;
  remote_addr?: string;
  upstream?: string;
  protocol: string;
  enabled?: boolean;
  active: boolean;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
}
```

在 `api.rules` 中添加 `update` 方法：

```typescript
export const api = {
  rules: {
    list: (): Promise<RuleDTO[]> => callBinding('RuleService', 'ListRules'),
    add: (name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) =>
      callBinding('RuleService', 'AddRule', name, localAddr, remoteAddr, upstream, protocol),
    update: (originalName: string, name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) =>
      callBinding('RuleService', 'UpdateRule', originalName, name, localAddr, remoteAddr, upstream, protocol),
    remove: (name: string) => callBinding('RuleService', 'RemoveRule', name),
    pause: (name: string) => callBinding('RuleService', 'PauseRule', name),
    resume: (name: string) => callBinding('RuleService', 'ResumeRule', name),
  },
  // ...rest unchanged
};
```

- [ ] **Step 2: 在 rules store 中添加 update 方法**

在 `frontend/src/lib/stores/rules.ts` 中：

```typescript
async function update(originalName: string, name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) {
  await api.rules.update(originalName, name, localAddr, remoteAddr, upstream, protocol);
  await fetch();
}
```

在 return 中添加 `update`：

```typescript
return { subscribe, set, update, fetch, add, remove, pause, resume };
```

注意：`update` 与 Svelte store 内置的 `update` 方法冲突。需要重命名为 `edit`：

```typescript
async function edit(originalName: string, name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) {
  await api.rules.update(originalName, name, localAddr, remoteAddr, upstream, protocol);
  await fetch();
}

return { subscribe, set, update, fetch, add, edit, remove, pause, resume };
```

- [ ] **Step 3: 提交**

```bash
git add frontend/src/lib/api.ts frontend/src/lib/stores/rules.ts
git commit -m "feat: add update API and edit store method for rule editing"
```

---

### Task 8: 前端 — RuleModal 支持编辑模式 + RulesPage 编辑按钮

**Files:**
- Modify: `frontend/src/components/RuleModal.svelte`
- Modify: `frontend/src/routes/RulesPage.svelte`

- [ ] **Step 1: 修改 RuleModal 支持编辑模式**

替换 `RuleModal.svelte` 的 script 部分：

```svelte
<script lang="ts">
  import { rulesStore } from '$lib/stores/rules';
  import type { RuleDTO } from '$lib/api';

  let { onclose, editRule = undefined }: { onclose: () => void; editRule?: RuleDTO } = $props();

  let isEditing = $derived(editRule !== undefined);
  let name = $state(isEditing ? editRule!.name : '');
  let protocol = $state(isEditing ? editRule!.protocol : 'tcp');
  let localAddr = $state(isEditing ? editRule!.local_addr : '');
  let remoteAddr = $state(isEditing ? (editRule!.remote_addr || '') : '');
  let upstream = $state(isEditing ? (editRule!.upstream || '') : '');
  let error = $state('');
  let submitting = $state(false);

  let isL4 = $derived(protocol === 'tcp' || protocol === 'udp');

  async function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    submitting = true;
    try {
      if (isEditing) {
        await rulesStore.edit(editRule!.name, name, localAddr, remoteAddr, upstream, protocol);
      } else {
        await rulesStore.add(name, localAddr, remoteAddr, upstream, protocol);
      }
      onclose();
    } catch (err: any) {
      error = err?.message || String(err);
    } finally {
      submitting = false;
    }
  }
</script>
```

修改 Modal 标题和提交按钮文本：

```svelte
<h3>{isEditing ? '编辑规则' : '添加规则'}</h3>
```

```svelte
<button type="submit" class="btn btn-primary" disabled={submitting}>
  {submitting ? (isEditing ? '保存中...' : '添加中...') : (isEditing ? '保存' : '添加规则')}
</button>
```

- [ ] **Step 2: 在 RulesPage 中添加编辑按钮和编辑状态**

在 `RulesPage.svelte` 的 script 中新增状态：

```typescript
let editingRule = $state<RuleDTO | undefined>(undefined);
```

修改操作列，添加编辑按钮：

```svelte
<td class="actions">
  <button class="btn btn-sm" onclick={() => editingRule = rule}>编辑</button>
  {#if rule.active}
    <button class="btn btn-sm" onclick={() => rulesStore.pause(rule.name)}>暂停</button>
  {:else}
    <button class="btn btn-sm btn-success" onclick={() => rulesStore.resume(rule.name)}>启动</button>
  {/if}
  <button class="btn btn-sm btn-danger" onclick={() => { if(confirm(`删除规则 "${rule.name}"？`)) rulesStore.remove(rule.name); }}>删除</button>
</td>
```

修改 Modal 区域支持编辑：

```svelte
{#if showModal}
  <RuleModal onclose={() => showModal = false} />
{/if}
{#if editingRule}
  <RuleModal onclose={() => editingRule = undefined} editRule={editingRule} />
{/if}
```

- [ ] **Step 3: 提交**

```bash
git add frontend/src/components/RuleModal.svelte frontend/src/routes/RulesPage.svelte
git commit -m "feat: RuleModal supports edit mode, RulesPage adds edit button"
```

---

### Task 9: RuleDTO 和 ListRuleDTOs 包含 enabled 字段

**Files:**
- Modify: `internal/daemon/daemon.go` (RuleDTO struct)

- [ ] **Step 1: 在 RuleDTO 中添加 Enabled 字段**

```go
type RuleDTO struct {
	Name       string `json:"name"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol"`
	Enabled    bool   `json:"enabled"`
	Active     bool   `json:"active"`
	ConnCount  int64  `json:"conn_count"`
	BytesIn    int64  `json:"bytes_in"`
	BytesOut   int64  `json:"bytes_out"`
	ConnTotal  int64  `json:"conn_total"`
}
```

修改 `ListRuleDTOs()`：

```go
func (d *Daemon) ListRuleDTOs() []RuleDTO {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	var result []RuleDTO
	for _, info := range d.rules {
		st := info.Proxy.Stats()
		result = append(result, RuleDTO{
			Name:       info.Rule.Name,
			LocalAddr:  info.Rule.LocalAddr,
			RemoteAddr: info.Rule.RemoteAddr,
			Protocol:   info.Rule.Protocol,
			Upstream:   info.Rule.Upstream,
			Enabled:    info.Rule.IsEnabled(),
			Active:     info.Listener != nil,
			ConnCount:  st.ConnCount,
			BytesIn:    st.BytesIn,
			BytesOut:   st.BytesOut,
			ConnTotal:  st.ConnTotal,
		})
	}
	return result
}
```

- [ ] **Step 2: 编译验证**

Run: `cd /data/mine/rproxy && go build -tags server ./cmd/rproxy/`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/daemon/daemon.go
git commit -m "feat: add enabled field to RuleDTO"
```

---

### Task 10: 集成测试与最终验证

**Files:**
- No new files

- [ ] **Step 1: 运行全部 Go 测试**

Run: `cd /data/mine/rproxy && go test ./... -v 2>&1 | tail -30`
Expected: ALL PASS

- [ ] **Step 2: 编译前端**

Run: `cd /data/mine/rproxy/frontend && npm run build 2>&1 | tail -10`
Expected: 构建成功

- [ ] **Step 3: 编译 server 和 desktop 二进制**

Run: `cd /data/mine/rproxy && go build -tags server ./cmd/rproxy/ && go build -tags desktop ./cmd/rproxy/ 2>&1`
Expected: 编译成功

- [ ] **Step 4: 手动集成测试 — 启动 server 模式**

Run: `cd /data/mine/rproxy && ./rproxy ui -c config.toml &`
然后在浏览器中：
1. 添加一个规则
2. 暂停一个规则
3. 检查 config.toml 文件是否已更新
4. 停止并重启 rproxy，确认规则恢复

Run: `cat config.toml` 验证持久化内容

- [ ] **Step 5: 最终提交（如有 lint 修复等）**

```bash
git add -A
git commit -m "chore: integration test fixes and final cleanup"
```
