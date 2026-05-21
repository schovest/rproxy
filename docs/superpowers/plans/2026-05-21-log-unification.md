# 日志统一化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 接通日志查看功能，让所有业务代码通过 `internal/logger` 输出，实现 server 端控制台、desktop 端控制台+文件+实时页面三方一致。

**Architecture:** 让 `internal/logger.Default` 成为唯一日志出口。Logger 新增 `SetOutput()` 与 `SysInfof/Warnf/Errorf` 系统日志便捷函数。业务代码（proxy/daemon/ui/config）的 `log.Printf` 全部替换为 `logger.*`。Desktop 启动时将 `logger.Default` 输出指向 `io.MultiWriter(stdout, rproxy.log)`，server 默认 stdout。前端实现 WebSocket 单例订阅替代 no-op 的 `onEvent`，并完成"日志告警"→"日志查看"改名与红色徽章移除。

**Tech Stack:** Go 1.21+, Svelte 5, nhooyr.io/websocket（已用），标准库 net/http、io.MultiWriter

---

## 文件清单

**Backend Create/Modify:**
- Modify: `internal/logger/logger.go` — 新增 `SetOutput/Output/SysInfof/SysWarnf/SysErrorf/SysDebugf`，输出加锁
- Modify: `internal/logger/logger_test.go` — 新建测试文件（目前不存在）
- Modify: `internal/proxy/tcp.go` — 替换 `log.Printf` → `logger.Infof/Warnf`
- Modify: `internal/proxy/udp.go` — 同上
- Modify: `internal/proxy/http.go` — 同上
- Modify: `internal/proxy/ws.go` — 同上
- Modify: `internal/daemon/daemon.go` — 规则相关用 `logger.Infof/Warnf/Errorf(rule.Name, ...)`，系统级用 `logger.SysInfof/SysErrorf`
- Modify: `internal/daemon/ipc.go` — `logger.SysInfof/SysWarnf`
- Modify: `internal/ui/app.go` — `logger.SysInfof/SysErrorf`（保留 `log.Fatal` for fs.Sub）
- Modify: `internal/ui/app_desktop.go` — `logger.SysInfof/SysErrorf`，`initFileLog` 中新增 `logger.Default.SetOutput(w)`，删除 `forwardLogs` 空壳
- Modify: `internal/ui/webserver.go` — `logger.SysWarnf`
- Modify: `internal/config/config.go` — `logger.SysWarnf`

**Frontend Modify:**
- Modify: `frontend/src/lib/api.ts` — `onEvent` 实现单例 WebSocket 订阅+断线重连
- Modify: `frontend/src/components/Sidebar.svelte` — 改名 + 删除 errorCount 徽章
- Modify: `frontend/src/routes/LogsPage.svelte` — 改名 + 删除 errorCount 计算
- Modify: `frontend/src/App.svelte` — 删除 errorCount state 与 prop 传递

---

## Task 1: Logger 新增 SetOutput 与 Sys* 便捷函数

**Files:**
- Test: `internal/logger/logger_test.go` (新建)
- Modify: `internal/logger/logger.go`

- [ ] **Step 1: 写失败测试**

创建 `internal/logger/logger_test.go`:

```go
package logger

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

func TestSetOutputCapturesWrites(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	l.SetOutput(&buf)

	l.log(Info, "rule-a", "hello %s", "world")

	out := buf.String()
	if !strings.Contains(out, "INFO") || !strings.Contains(out, "rule-a") || !strings.Contains(out, "hello world") {
		t.Errorf("output = %q, want to contain INFO, rule-a, hello world", out)
	}
}

func TestOutputReturnsCurrentWriter(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	l.SetOutput(&buf)
	if l.Output() != &buf {
		t.Errorf("Output() did not return the writer set via SetOutput")
	}
}

func TestSysInfofRuleIsSystem(t *testing.T) {
	// Use a fresh local logger to avoid polluting Default's ring buffer
	saved := Default
	defer func() { Default = saved }()
	Default = &Logger{ring: NewRingBuffer(10)}
	var buf bytes.Buffer
	Default.SetOutput(&buf)

	SysInfof("daemon started")

	entries := Default.ring.All()
	if len(entries) != 1 {
		t.Fatalf("ring len = %d, want 1", len(entries))
	}
	if entries[0].Rule != "system" {
		t.Errorf("rule = %q, want system", entries[0].Rule)
	}
	if entries[0].Level != Info {
		t.Errorf("level = %v, want Info", entries[0].Level)
	}
	if entries[0].Message != "daemon started" {
		t.Errorf("message = %q, want daemon started", entries[0].Message)
	}
}

func TestSetOutputConcurrent(t *testing.T) {
	l := &Logger{ring: NewRingBuffer(100)}
	var buf bytes.Buffer
	l.SetOutput(&buf)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			l.log(Info, "r", "concurrent write")
		}()
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			l.SetOutput(&b)
		}()
	}
	wg.Wait()
	// success = no panic, no race when run with -race
}
```

- [ ] **Step 2: 验证测试失败**

Run: `go test ./internal/logger/ -run 'TestSetOutput|TestOutput|TestSysInfof' -v`
Expected: `undefined: SetOutput`, `undefined: Output`, `undefined: SysInfof` 编译失败

- [ ] **Step 3: 实现 logger.go**

将 `internal/logger/logger.go` 整体替换为：

```go
package logger

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     Level     `json:"level"`
	Rule      string    `json:"rule,omitempty"`
	Message   string    `json:"message"`
}

type Logger struct {
	ring  *RingBuffer
	mu    sync.RWMutex
	out   io.Writer
}

var Default = &Logger{
	ring: NewRingBuffer(1000),
	out:  os.Stdout,
}

func (l *Logger) SetOutput(w io.Writer) {
	l.mu.Lock()
	l.out = w
	l.mu.Unlock()
}

func (l *Logger) Output() io.Writer {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.out
}

func (l *Logger) log(level Level, rule, format string, args ...interface{}) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Rule:      rule,
		Message:   fmt.Sprintf(format, args...),
	}
	l.ring.Push(entry)
	l.mu.RLock()
	w := l.out
	l.mu.RUnlock()
	if w != nil {
		fmt.Fprintf(w, "[%s] %s %s: %s\n",
			entry.Timestamp.Format("15:04:05"), level, rule, entry.Message)
	}
}

func Infof(rule, format string, args ...interface{})  { Default.log(Info, rule, format, args...) }
func Warnf(rule, format string, args ...interface{})  { Default.log(Warn, rule, format, args...) }
func Errorf(rule, format string, args ...interface{}) { Default.log(Error, rule, format, args...) }
func Debugf(rule, format string, args ...interface{}) { Default.log(Debug, rule, format, args...) }

func SysInfof(format string, args ...interface{})  { Default.log(Info, "system", format, args...) }
func SysWarnf(format string, args ...interface{})  { Default.log(Warn, "system", format, args...) }
func SysErrorf(format string, args ...interface{}) { Default.log(Error, "system", format, args...) }
func SysDebugf(format string, args ...interface{}) { Default.log(Debug, "system", format, args...) }

func Entries() []LogEntry          { return Default.ring.All() }
func Subscribe() chan LogEntry     { return Default.ring.Subscribe() }
func Unsubscribe(ch chan LogEntry) { Default.ring.Unsubscribe(ch) }
```

- [ ] **Step 4: 验证测试通过**

Run: `go test -race ./internal/logger/ -v`
Expected: 所有 7 个测试 PASS（包括原有 ring 测试 4 个 + 新增 4 个）

- [ ] **Step 5: 提交**

```bash
git add internal/logger/logger.go internal/logger/logger_test.go
git commit -m "feat(logger): add SetOutput, Output, Sys* convenience functions"
```


## Task 2: 替换 internal/proxy 所有 log.Printf

**Files:**
- Modify: `internal/proxy/tcp.go`
- Modify: `internal/proxy/udp.go`
- Modify: `internal/proxy/http.go`
- Modify: `internal/proxy/ws.go`

代理代码的所有 `log.Printf("[%s] ...", p.Name, ...)` 把规则名从字符串拼接改为结构化的 `rule` 字段。

- [ ] **Step 1: 修改 tcp.go**

替换 5 处。改 import：去掉 `"log"`，加 `"rproxy/internal/logger"`。

替换 line 39:
```go
log.Printf("[%s] TCP proxy started: %s -> %s", p.Name, p.LocalAddr, p.RemoteAddr)
```
→
```go
logger.Infof(p.Name, "TCP proxy started: %s -> %s", p.LocalAddr, p.RemoteAddr)
```

替换 line 73:
```go
log.Printf("[%s] upstream dial %s: %v", p.Name, p.RemoteAddr, err)
```
→
```go
logger.Warnf(p.Name, "upstream dial %s: %v", p.RemoteAddr, err)
```

替换 line 79:
```go
log.Printf("[%s] plugin OnConnect: %v", p.Name, err)
```
→
```go
logger.Warnf(p.Name, "plugin OnConnect: %v", err)
```

替换 line 105:
```go
log.Printf("[%s] copy local->upstream: %v (bytes=%d)", p.Name, err, n)
```
→
```go
logger.Warnf(p.Name, "copy local->upstream: %v (bytes=%d)", err, n)
```

替换 line 114:
```go
log.Printf("[%s] copy upstream->local: %v (bytes=%d)", p.Name, err, n)
```
→
```go
logger.Warnf(p.Name, "copy upstream->local: %v (bytes=%d)", err, n)
```

- [ ] **Step 2: 修改 udp.go**

替换 import：去掉 `"log"`，加 `"rproxy/internal/logger"`。

替换 line 48:
```go
log.Printf("[%s] UDP proxy started: %s -> %s", p.Name, p.LocalAddr, p.RemoteAddr)
```
→
```go
logger.Infof(p.Name, "UDP proxy started: %s -> %s", p.LocalAddr, p.RemoteAddr)
```

替换 line 90:
```go
log.Printf("[%s] resolve remote: %v", p.Name, err)
```
→
```go
logger.Warnf(p.Name, "resolve remote: %v", err)
```

替换 line 96:
```go
log.Printf("[%s] dial remote: %v", p.Name, err)
```
→
```go
logger.Warnf(p.Name, "dial remote: %v", err)
```

替换 line 109:
```go
log.Printf("[%s] udp write upstream: %v", p.Name, err)
```
→
```go
logger.Warnf(p.Name, "udp write upstream: %v", err)
```

- [ ] **Step 3: 修改 http.go**

替换 import：去掉 `"log"`，加 `"rproxy/internal/logger"`。

替换 line 94:
```go
log.Printf("[%s] HTTP proxy started: %s -> %s", p.Name, p.LocalAddr, p.Upstream)
```
→
```go
logger.Infof(p.Name, "HTTP proxy started: %s -> %s", p.LocalAddr, p.Upstream)
```

- [ ] **Step 4: 修改 ws.go**

替换 import：去掉 `"log"`，加 `"rproxy/internal/logger"`。

替换 line 53:
```go
log.Printf("[%s] ws accept: %v", p.Name, err)
```
→
```go
logger.Warnf(p.Name, "ws accept: %v", err)
```

替换 line 64:
```go
log.Printf("[%s] ws dial %s: %v", p.Name, targetURL, err)
```
→
```go
logger.Warnf(p.Name, "ws dial %s: %v", targetURL, err)
```

替换 line 116:
```go
log.Printf("[%s] WS proxy started: %s -> %s", p.Name, p.LocalAddr, p.Upstream)
```
→
```go
logger.Infof(p.Name, "WS proxy started: %s -> %s", p.LocalAddr, p.Upstream)
```

- [ ] **Step 5: 验证编译与测试**

Run: `go build ./internal/proxy/ && go test -race -count=1 ./internal/proxy/`
Expected: build ok, 全部测试 PASS

- [ ] **Step 6: 验证无残留 stdlib log**

Run: `grep -n '"log"\|log\.' internal/proxy/*.go | grep -v _test.go`
Expected: 无输出（确认所有 `log.` 和 `"log"` import 都已替换）

- [ ] **Step 7: 提交**

```bash
git add internal/proxy/
git commit -m "refactor(proxy): replace stdlib log with structured logger"
```


## Task 3: 替换 internal/daemon 所有 log 调用

**Files:**
- Modify: `internal/daemon/daemon.go`
- Modify: `internal/daemon/ipc.go`

规则相关用 `logger.Infof/Warnf/Errorf(rule.Name, ...)`，系统级用 `logger.SysInfof/SysWarnf/SysErrorf`。

- [ ] **Step 1: 修改 daemon.go imports**

去掉 `"log"`，加 `"rproxy/internal/logger"`。

- [ ] **Step 2: 替换 daemon.go 规则相关日志**

Line 98 `log.Printf("[%s] rule loaded (disabled)", rule.Name)` →
```go
logger.Infof(rule.Name, "rule loaded (disabled)")
```

Line 102 `log.Printf("WARN: failed to start rule %q: %v", rule.Name, err)` →
```go
logger.Warnf(rule.Name, "failed to start rule: %v", err)
```

Line 140 `log.Printf("[%s] tcp proxy exited: %v", rule.Name, err)` →
```go
logger.Warnf(rule.Name, "tcp proxy exited: %v", err)
```

Line 163 `log.Printf("[%s] udp proxy exited: %v", rule.Name, err)` →
```go
logger.Warnf(rule.Name, "udp proxy exited: %v", err)
```

Line 182 `log.Printf("[%s] http proxy exited: %v", rule.Name, err)` →
```go
logger.Warnf(rule.Name, "http proxy exited: %v", err)
```

Line 201 `log.Printf("[%s] ws proxy exited: %v", rule.Name, err)` →
```go
logger.Warnf(rule.Name, "ws proxy exited: %v", err)
```

Line 216 `log.Printf("[%s] rule added: %s -> %s (%s)", rule.Name, rule.LocalAddr, dest, rule.Protocol)` →
```go
logger.Infof(rule.Name, "rule added: %s -> %s (%s)", rule.LocalAddr, dest, rule.Protocol)
```

Line 247 `log.Printf("[%s] close proxy for update: %v", originalName, err)` →
```go
logger.Warnf(originalName, "close proxy for update: %v", err)
```

Line 271 `log.Printf("[%s] close proxy: %v", name, err)` →
```go
logger.Warnf(name, "close proxy: %v", err)
```

Line 274 `log.Printf("[%s] rule removed", name)` →
```go
logger.Infof(name, "rule removed")
```

Line 291 `log.Printf("[%s] pause close: %v", name, err)` →
```go
logger.Warnf(name, "pause close: %v", err)
```

Line 296 `log.Printf("[%s] rule paused", name)` →
```go
logger.Infof(name, "rule paused")
```

Line 475 `log.Printf("[%s] close: %v", name, err)` →
```go
logger.Warnf(name, "close: %v", err)
```

- [ ] **Step 3: 替换 daemon.go 系统级日志**

Line 105 `log.Printf("daemon started with %d/%d rules active", len(d.rules), len(d.cfg.Rules))` →
```go
logger.SysInfof("daemon started with %d/%d rules active", len(d.rules), len(d.cfg.Rules))
```

Line 432 `log.Printf("ERROR: failed to export config: %v", err)` →
```go
logger.SysErrorf("failed to export config: %v", err)
```

Line 438 `log.Printf("ERROR: failed to write config tmp: %v", err)` →
```go
logger.SysErrorf("failed to write config tmp: %v", err)
```

Line 442 `log.Printf("ERROR: failed to rename config: %v", err)` →
```go
logger.SysErrorf("failed to rename config: %v", err)
```

Line 467 `log.Println("daemon shutting down...")` →
```go
logger.SysInfof("daemon shutting down...")
```

Line 478 `log.Println("daemon stopped")` →
```go
logger.SysInfof("daemon stopped")
```

Line 487 `log.Printf("received signal: %v", sig)` →
```go
logger.SysInfof("received signal: %v", sig)
```

- [ ] **Step 4: 修改 ipc.go**

去掉 `"log"`，加 `"rproxy/internal/logger"`。

Line 213 `log.Printf("IPC server listening on %s", addr)` →
```go
logger.SysInfof("IPC server listening on %s", addr)
```

Line 223 `log.Printf("ipc accept: %v", err)` →
```go
logger.SysWarnf("ipc accept: %v", err)
```

- [ ] **Step 5: 验证编译与测试**

Run: `go build ./internal/daemon/ && go test -race -count=1 ./internal/daemon/`
Expected: build ok, 全部测试 PASS

- [ ] **Step 6: 验证无残留 stdlib log**

Run: `grep -n '"log"\|log\.Printf\|log\.Println\|log\.Fatal' internal/daemon/*.go | grep -v _test.go`
Expected: 无输出

- [ ] **Step 7: 提交**

```bash
git add internal/daemon/
git commit -m "refactor(daemon): replace stdlib log with structured logger"
```


## Task 4: 替换 internal/ui、internal/config 的 log 调用

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `internal/ui/webserver.go`
- Modify: `internal/config/config.go`

注意：`internal/ui/app.go` 中的 `log.Fatal(err)`（line 42，fs.Sub 失败）保留，因为它是初始化期不可恢复错误，且发生在 logger 系统启动前。

- [ ] **Step 1: 修改 app.go**

import：保留 `"log"`（仍需 `log.Fatal`），加 `"rproxy/internal/logger"`。

Line 86 `log.Printf("HTTP server %s: %v", addr, err)` →
```go
logger.SysErrorf("HTTP server %s: %v", addr, err)
```

Line 93 `log.Printf("HTTP server listening on %s", addr)` →
```go
logger.SysInfof("HTTP server listening on %s", addr)
```

Line 99 `log.Printf("HTTP server %s: %v", addr, err)` →
```go
logger.SysErrorf("HTTP server %s: %v", addr, err)
```

Line 42 `log.Fatal(err)` —— **保留不动**。

- [ ] **Step 2: 修改 webserver.go**

import：去掉 `"log"`，确认 `"rproxy/internal/logger"` 已在（看现有 import 列表）。

Line 243 `log.Printf("ws accept: %v", err)` →
```go
logger.SysWarnf("ws accept: %v", err)
```

- [ ] **Step 3: 修改 config.go**

import：去掉 `"log"`，加 `"rproxy/internal/logger"`。

Line 102 `log.Println("WARNING: mode is deprecated and will be ignored")` →
```go
logger.SysWarnf("mode is deprecated and will be ignored")
```

- [ ] **Step 4: 验证编译与测试**

Run: `go build ./... && go test -race -count=1 ./internal/ui/ ./internal/config/`
Expected: build ok, 全部测试 PASS

- [ ] **Step 5: 验证 server 端无残留 log**

Run: `grep -rn '"log"\|log\.Printf\|log\.Println' internal/config/ internal/ui/app.go internal/ui/webserver.go internal/daemon/ internal/proxy/ | grep -v _test.go | grep -v app_desktop.go`
Expected: 无输出（app.go 仍 import "log" 用于 log.Fatal，这点 grep 会显示一行；如果只剩 `internal/ui/app.go:_:	"log"` 是 OK 的）

- [ ] **Step 6: 提交**

```bash
git add internal/ui/app.go internal/ui/webserver.go internal/config/config.go
git commit -m "refactor(ui,config): replace stdlib log with structured logger"
```

## Task 5: Desktop 接通 logger 到文件 + 重构 app_desktop.go

**Files:**
- Modify: `internal/ui/app_desktop.go`

让 `initFileLog` 同时把 `logger.Default` 的输出也指向 MultiWriter，让 rproxy.log 包含所有 logger 调用产生的日志。删除空壳 `forwardLogs`。

- [ ] **Step 1: 修改 initFileLog 接通 logger**

在 `internal/ui/app_desktop.go` line 59 后（`log.SetOutput(w)` 之后）增加一行：

原代码 line 58-62:
```go
	// File first: in GUI mode os.Stdout may fail, but file must always be written
	w := io.MultiWriter(f, os.Stdout)
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("rproxy-desktop %s starting (log: %s)", version, path)
```

替换为：
```go
	// File first: in GUI mode os.Stdout may fail, but file must always be written
	w := io.MultiWriter(f, os.Stdout)
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	logger.Default.SetOutput(w)
	logger.SysInfof("rproxy-desktop %s starting (log: %s)", version, path)
```

- [ ] **Step 2: 替换 app_desktop.go 其他 log.Printf**

Line 76 `log.Printf("PANIC: %v\n%s", r, debug.Stack())` →
```go
logger.SysErrorf("PANIC: %v\n%s", r, debug.Stack())
```

Line 101 `log.Printf("rproxy UI server started on %s", externalAddr)` →
```go
logger.SysInfof("rproxy UI server started on %s", externalAddr)
```

- [ ] **Step 3: 删除空壳 forwardLogs**

删除 `internal/ui/app_desktop.go` 中：
- 函数 `forwardLogs` 整个（line 154-168）
- `app.Run` 中调用 `go a.forwardLogs()` 的那一行（line 91）

删除调用：
```go
	go a.forwardLogs()
```

删除函数体：
```go
func (a *App) forwardLogs() {
	ch := logger.Subscribe()
	defer logger.Unsubscribe(ch)
	for {
		select {
		case <-a.ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			// Logs forwarded to WebSocket clients via WebServer
		}
	}
}
```

注意：`logger` import 仍要保留（用于 `logger.Default.SetOutput` 和 `logger.SysInfof/SysErrorf`）。

- [ ] **Step 4: 验证 desktop 编译**

Run: `go build -tags desktop ./...`
Expected: build ok

注：如果环境无 Wails 依赖（cgo / webview），允许此步骤报 Wails 相关错误；但 `internal/ui/app_desktop.go` 本身的语法/类型错误必须解决。如不确定，运行 `go vet -tags desktop ./internal/ui/...` 单独检查 ui 包。

- [ ] **Step 5: 提交**

```bash
git add internal/ui/app_desktop.go
git commit -m "feat(desktop): wire logger.Default to MultiWriter for rproxy.log"
```


## Task 6: 前端实现 WebSocket 单例订阅

**Files:**
- Modify: `frontend/src/lib/api.ts`

替换 no-op 的 `onEvent` 为真正的 WebSocket 订阅。单例连接 + 多事件分发 + 断线指数退避重连。

- [ ] **Step 1: 修改 api.ts 的 onEvent 实现**

在 `frontend/src/lib/api.ts` 中，定位到 `onEvent` 函数（line 72-84）。把整个函数及其上方的 `isDesktop` 声明区域改为：

定位现有代码 line 66-84:
```typescript
let isDesktop = typeof window !== 'undefined' && !window.location.port?.match(/5173/);

export function setMode(desktop: boolean) {
  isDesktop = desktop;
}

export function onEvent(name: string, handler: (data: any) => void): () => void {
  if (isDesktop) {
    try {
      // Wails runtime events — will be available after wails3 generate bindings
      // For now, return a no-op cleanup function
      return () => {};
    } catch {
      return () => {};
    }
  }
  // WebSocket listener will be set up separately in web mode
  return () => {};
}
```

替换为：
```typescript
let isDesktop = typeof window !== 'undefined' && !window.location.port?.match(/5173/);

export function setMode(desktop: boolean) {
  isDesktop = desktop;
}

// --- WebSocket singleton for server-pushed events ---

type EventHandler = (data: any) => void;
const eventHandlers: Map<string, Set<EventHandler>> = new Map();
let ws: WebSocket | null = null;
let reconnectDelay = 1000;
const MAX_RECONNECT_DELAY = 30_000;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;

function ensureWebSocket(): void {
  if (typeof window === 'undefined') return;
  if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
    return;
  }
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${proto}//${window.location.host}/ws`;
  try {
    ws = new WebSocket(url);
  } catch (e) {
    console.error('WebSocket constructor failed:', e);
    scheduleReconnect();
    return;
  }
  ws.onopen = () => {
    reconnectDelay = 1000;
  };
  ws.onmessage = (ev) => {
    let payload: { event?: string; data?: any };
    try {
      payload = JSON.parse(ev.data);
    } catch {
      return;
    }
    if (!payload.event) return;
    const handlers = eventHandlers.get(payload.event);
    if (!handlers) return;
    for (const h of handlers) {
      try { h(payload.data); } catch (e) { console.error('event handler error:', e); }
    }
  };
  ws.onclose = () => {
    ws = null;
    scheduleReconnect();
  };
  ws.onerror = () => {
    // onclose will follow; let it handle reconnect
  };
}

function scheduleReconnect(): void {
  if (reconnectTimer) return;
  if (eventHandlers.size === 0) return;
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    reconnectDelay = Math.min(reconnectDelay * 2, MAX_RECONNECT_DELAY);
    ensureWebSocket();
  }, reconnectDelay);
}

export function onEvent(name: string, handler: EventHandler): () => void {
  let set = eventHandlers.get(name);
  if (!set) {
    set = new Set();
    eventHandlers.set(name, set);
  }
  set.add(handler);
  ensureWebSocket();
  return () => {
    const s = eventHandlers.get(name);
    if (!s) return;
    s.delete(handler);
    if (s.size === 0) eventHandlers.delete(name);
  };
}
```

注意：`isDesktop` 检查移除了 —— desktop 模式也走 `127.0.0.1:9529/ws`，与 web 模式一致。

- [ ] **Step 2: 验证前端构建**

Run: `make build-frontend`
Expected: Vite 构建成功，无 TypeScript 错误。如有 type 错误，根据报错修正（常见：`ReturnType<typeof setTimeout>` 在某些 tsconfig 下需替换为 `number`）。

- [ ] **Step 3: 提交**

```bash
git add frontend/src/lib/api.ts
git commit -m "feat(frontend): implement WebSocket singleton with reconnect for onEvent"
```

## Task 7: 前端改名 + 移除红色徽章

**Files:**
- Modify: `frontend/src/components/Sidebar.svelte`
- Modify: `frontend/src/routes/LogsPage.svelte`
- Modify: `frontend/src/App.svelte`

- [ ] **Step 1: 修改 Sidebar.svelte**

定位 line 7:
```typescript
    { id: 'logs', icon: '📝', label: '日志告警' },
```
替换为：
```typescript
    { id: 'logs', icon: '📋', label: '日志查看' },
```

定位 line 11-16（props 解构），移除 `errorCount`:
```typescript
  let { activePage = 'rules', errorCount = 0, onchange, footer } = $props<{
    activePage?: string;
    errorCount?: number;
    onchange?: (page: string) => void;
    footer?: () => import('svelte').Snippet;
  }>();
```
替换为：
```typescript
  let { activePage = 'rules', onchange, footer } = $props<{
    activePage?: string;
    onchange?: (page: string) => void;
    footer?: () => import('svelte').Snippet;
  }>();
```

定位 line 38-40（徽章块），删除整段：
```svelte
          {#if item.id === 'logs' && errorCount > 0}
            <span class="badge">{errorCount}</span>
          {/if}
```

定位 line 74-77（badge 样式），删除整段：
```css
  .badge {
    background: #ef4444; color: white; font-size: 0.7rem;
    padding: 1px 6px; border-radius: 10px; min-width: 18px; text-align: center;
  }
```

- [ ] **Step 2: 修改 LogsPage.svelte**

定位 line 46:
```svelte
    <h2>日志告警</h2>
```
替换为：
```svelte
    <h2>日志查看</h2>
```

定位 line 40-42（errorCount 派生），删除整段：
```typescript
  // Count error-level logs for badge
  let errorCount = $derived(($logsStore || []).filter((e: any) => e.level === 3).length);
```

- [ ] **Step 3: 修改 App.svelte**

定位 line 13:
```typescript
  let errorCount = $state(0);
```
删除该行。

定位 line 26:
```svelte
  <Sidebar {activePage} {errorCount} onchange={(p) => activePage = p}>
```
替换为：
```svelte
  <Sidebar {activePage} onchange={(p) => activePage = p}>
```

- [ ] **Step 4: 验证前端构建**

Run: `make build-frontend`
Expected: 构建成功，无 TypeScript / Svelte 错误

- [ ] **Step 5: 提交**

```bash
git add frontend/src/components/Sidebar.svelte frontend/src/routes/LogsPage.svelte frontend/src/App.svelte
git commit -m "feat(frontend): rename 日志告警 to 日志查看, remove error badge"
```


## Task 8: 端到端验证

**Files:** 无代码改动，仅手动验证

- [ ] **Step 1: 全量测试**

Run: `make test`（等价 `go test -count=1 ./...`）
Expected: 全部 PASS

- [ ] **Step 2: 竞态检测**

Run: `make test-race`（等价 `go test -race -count=1 ./...`）
Expected: 全部 PASS，无 race 报告

- [ ] **Step 3: vet**

Run: `make vet`
Expected: 无输出（无警告）

- [ ] **Step 4: 构建 server**

Run: `make build-server`
Expected: 生成 `build/rproxy`

- [ ] **Step 5: 验证 server 控制台日志**

启动 server 并加规则，观察控制台输出格式：
```bash
./build/rproxy run --config config.example.toml &
SERVER_PID=$!
sleep 1
./build/rproxy add --name test-tcp --local 127.0.0.1:19090 --remote example.com:80 --protocol tcp
# 触发一次连接
curl --max-time 2 http://127.0.0.1:19090/ 2>&1 | head -5 || true
sleep 1
kill $SERVER_PID 2>/dev/null
wait $SERVER_PID 2>/dev/null
```
Expected 终端输出形如：
```
[15:04:05] INFO system: daemon started with N/M rules active
[15:04:05] INFO system: IPC server listening on 127.0.0.1:9527
[15:04:06] INFO test-tcp: rule added: 127.0.0.1:19090 -> example.com:80 (tcp)
[15:04:06] INFO test-tcp: TCP proxy started: 127.0.0.1:19090 -> example.com:80
[15:04:06] INFO system: daemon shutting down...
```
**关键验证**：每行带规则名（或 `system`），无 `[rule] msg` 旧格式。

- [ ] **Step 6: 验证 server 不创建 .log 文件**

Run: `ls -la *.log 2>/dev/null || echo "no log files"`
Expected: `no log files`

- [ ] **Step 7: 构建 desktop 并验证文件日志（若环境支持）**

如果环境有 Wails 依赖：
```bash
make build-desktop
./build/rproxy-desktop server --listen 127.0.0.1:9528 &  # webOnly 模式
DESKTOP_PID=$!
sleep 2
# 触发一次连接
kill $DESKTOP_PID 2>/dev/null
wait $DESKTOP_PID 2>/dev/null

# 检查日志文件
LOG=~/.cache/rproxy/rproxy.log
if [ -f "$LOG" ]; then
  echo "--- 最后 20 行 ---"
  tail -20 "$LOG"
else
  echo "log file not found at $LOG"
fi
```
Expected: rproxy.log 含 `rproxy-desktop X.Y.Z starting`、`daemon started`、`HTTP server listening` 等记录，格式 `[HH:MM:SS] INFO system: ...`

若环境无 Wails，跳过此步并在 commit message 中注明。

- [ ] **Step 8: 验证 Web UI 实时日志**

```bash
./build/rproxy run --config config.example.toml &
SERVER_PID=$!
sleep 1
./build/rproxy ui --listen 127.0.0.1:9528 &
UI_PID=$!
sleep 2
echo "→ 浏览器访问 http://127.0.0.1:9528 → 进入'日志查看'页面"
echo "→ 观察是否有历史日志（来自 fetch）"
echo "→ 然后执行: ./build/rproxy add --name x --local 127.0.0.1:19999 --remote example.com:80 --protocol tcp"
echo "→ 验证页面是否立即出现新日志行（来自 WebSocket）"
echo "→ 验证后 Ctrl+C 退出"
read -p "完成验证后按回车..."
kill $UI_PID $SERVER_PID 2>/dev/null
wait 2>/dev/null
```
Expected:
- 侧边栏显示 "📋 日志查看"，无红色徽章
- 页面标题 "日志查看"
- 历史日志已加载
- 新规则添加后实时滚动出现

- [ ] **Step 9: 验证 WebSocket 重连**

```bash
./build/rproxy run --config config.example.toml &
SERVER_PID=$!
sleep 1
./build/rproxy ui --listen 127.0.0.1:9528 &
UI_PID=$!
sleep 2
echo "→ 浏览器打开 http://127.0.0.1:9528/ 的日志查看页面"
echo "→ 浏览器 DevTools Network 标签观察 ws 连接"
read -p "DevTools 已就绪，按回车 kill server..."
kill $SERVER_PID 2>/dev/null
wait $SERVER_PID 2>/dev/null
echo "→ ws 应该断开。10 秒后重启 server..."
sleep 10
./build/rproxy run --config config.example.toml &
SERVER_PID=$!
echo "→ 观察 DevTools，30 秒内应看到 ws 自动重连"
read -p "确认重连后按回车..."
kill $UI_PID $SERVER_PID 2>/dev/null
wait 2>/dev/null
```
Expected: ws 在 30 秒内（最坏情况 16 秒之后的下一次 tick）自动重连，新日志继续滚动。

- [ ] **Step 10: 验证完成提交**

如果端到端测试发现问题，回到相关 Task 修复。如果全部通过，无需新增 commit。最终 push（如适用）：

```bash
git log --oneline -8
```
确认有这些提交（顺序）：
1. `feat(logger): add SetOutput, Output, Sys* convenience functions`
2. `refactor(proxy): replace stdlib log with structured logger`
3. `refactor(daemon): replace stdlib log with structured logger`
4. `refactor(ui,config): replace stdlib log with structured logger`
5. `feat(desktop): wire logger.Default to MultiWriter for rproxy.log`
6. `feat(frontend): implement WebSocket singleton with reconnect for onEvent`
7. `feat(frontend): rename 日志告警 to 日志查看, remove error badge`

---

## 验收清单（来自 spec）

- [ ] `go test -race ./...` 全通过 (Task 8 Step 2)
- [ ] `make run-web` 启动后，新增规则、产生连接，日志查看页面有实时滚动 (Task 8 Step 8)
- [ ] desktop 构建运行后，rproxy.log 含规则连接事件与系统启动事件 (Task 8 Step 7)
- [ ] server 构建运行后，控制台显示所有日志（含规则名），不创建任何 .log 文件 (Task 8 Step 5-6)
- [ ] 侧边栏显示 "📋 日志查看"，无红色徽章；页面标题为 "日志查看" (Task 8 Step 8)
- [ ] 断开后重连 WebSocket：手动 kill 后端再启动，前端能在 30 秒内恢复实时流 (Task 8 Step 9)
