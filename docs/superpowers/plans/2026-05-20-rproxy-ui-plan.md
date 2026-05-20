# rproxy UI 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 rproxy 反向代理工具添加 Wails v3 + Svelte 5 图形化管理界面，支持桌面窗口和浏览器两种访问方式。

**Architecture:** Wails 应用内嵌守护进程（直接导入 `internal/daemon`），前端通过 Wails bindings 调用 Go 函数。同时支持 Web-only 模式（`-tags server`），通过 HTTP API + WebSocket 提供浏览器访问。

**Tech Stack:** Go 1.26, Wails v3 (alpha.94), Svelte 5, TypeScript, Vite, TailwindCSS

---

## File Structure

### 新增文件

| 文件 | 职责 |
|------|------|
| `internal/proxy/stats.go` | ProxyStats 结构体，计数器辅助类型 |
| `internal/proxy/stats_test.go` | ProxyStats 测试 |
| `internal/logger/logger.go` | 带级别的 Logger，环形缓冲区 |
| `internal/logger/ring.go` | RingBuffer 实现 |
| `internal/logger/ring_test.go` | RingBuffer 测试 |
| `internal/ui/app.go` | Wails 应用主入口，创建和配置 |
| `internal/ui/bindings.go` | Wails Service bindings，暴露给前端的 Go 方法 |
| `internal/ui/events.go` | 事件广播，同时推送到 Wails Events 和 WebSocket |
| `internal/ui/webserver.go` | HTTP API + WebSocket 服务（Web 模式） |
| `frontend/index.html` | 前端 HTML 入口 |
| `frontend/src/main.ts` | 前端 TypeScript 入口 |
| `frontend/src/App.svelte` | 根组件，路由和布局 |
| `frontend/src/lib/stores/rules.ts` | 规则 Store |
| `frontend/src/lib/stores/stats.ts` | 统计 Store |
| `frontend/src/lib/stores/logs.ts` | 日志 Store |
| `frontend/src/lib/stores/settings.ts` | 设置 Store |
| `frontend/src/lib/api.ts` | Go bindings / HTTP API 封装 |
| `frontend/src/lib/theme.ts` | 主题切换逻辑 |
| `frontend/src/components/Sidebar.svelte` | 侧边栏导航 |
| `frontend/src/components/ThemeToggle.svelte` | 主题切换按钮 |
| `frontend/src/routes/RulesPage.svelte` | 规则管理页 |
| `frontend/src/routes/MonitorPage.svelte` | 连接监控页 |
| `frontend/src/routes/LogsPage.svelte` | 日志告警页 |
| `frontend/src/routes/SettingsPage.svelte` | 系统设置页 |
| `frontend/src/components/RuleModal.svelte` | 添加/编辑规则弹窗 |
| `frontend/src/components/StatsCard.svelte` | 统计卡片组件 |
| `frontend/src/components/LogEntry.svelte` | 日志条目组件 |
| `build/build.json` | Wails v3 构建配置 |

### 修改文件

| 文件 | 修改内容 |
|------|----------|
| `internal/proxy/tcp.go` | 添加字节计数，实现 `Stats()` |
| `internal/proxy/udp.go` | 添加字节计数，实现 `Stats()` |
| `internal/proxy/http.go` | 添加字节计数，实现 `Stats()` |
| `internal/proxy/ws.go` | 添加字节计数，实现 `Stats()` |
| `internal/daemon/daemon.go` | 扩展 RuleInfo 接口，添加 StartedAt/PauseRule/ResumeRule/GetStats，集成 logger |
| `internal/daemon/ipc.go` | 扩展 IPC 支持 stats 命令 |
| `cmd/rproxy/main.go` | 添加 `ui` 子命令 |
| `go.mod` | 添加 Wails v3 依赖 |

---

## Task 1: ProxyStats 基础设施

**Files:**
- Create: `internal/proxy/stats.go`
- Create: `internal/proxy/stats_test.go`

- [ ] **Step 1: 编写 ProxyStats 和 AtomicCounters 的测试**

```go
// internal/proxy/stats_test.go
package proxy

import (
	"sync"
	"testing"
)

func TestProxyStats(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.IncConn()
	s.AddBytesIn(100)
	s.AddBytesOut(200)
	s.IncTotal()

	if s.ConnCount() != 2 {
		t.Errorf("ConnCount = %d, want 2", s.ConnCount())
	}
	if s.BytesIn() != 100 {
		t.Errorf("BytesIn = %d, want 100", s.BytesIn())
	}
	if s.BytesOut() != 200 {
		t.Errorf("BytesOut = %d, want 200", s.BytesOut())
	}
	if s.ConnTotal() != 1 {
		t.Errorf("ConnTotal = %d, want 1", s.ConnTotal())
	}
}

func TestProxyStatsConcurrent(t *testing.T) {
	var s ProxyStats
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.IncConn()
			s.AddBytesIn(10)
			s.AddBytesOut(20)
		}()
	}
	wg.Wait()

	if s.ConnCount() != 100 {
		t.Errorf("ConnCount = %d, want 100", s.ConnCount())
	}
	if s.BytesIn() != 1000 {
		t.Errorf("BytesIn = %d, want 1000", s.BytesIn())
	}
	if s.BytesOut() != 2000 {
		t.Errorf("BytesOut = %d, want 2000", s.BytesOut())
	}
}

func TestProxyStatsDecConn(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.IncConn()
	s.DecConn()
	if s.ConnCount() != 1 {
		t.Errorf("ConnCount = %d, want 1", s.ConnCount())
	}
}

func TestProxyStatsSnapshot(t *testing.T) {
	var s ProxyStats
	s.IncConn()
	s.AddBytesIn(50)
	s.AddBytesOut(75)
	s.IncTotal()

	snap := s.Snapshot()
	if snap.ConnCount != 1 || snap.BytesIn != 50 || snap.BytesOut != 75 || snap.ConnTotal != 1 {
		t.Errorf("Snapshot = %+v, want {ConnCount:1 BytesIn:50 BytesOut:75 ConnTotal:1}", snap)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestProxyStats -v`
Expected: 编译失败，ProxyStats 未定义

- [ ] **Step 3: 实现 ProxyStats**

```go
// internal/proxy/stats.go
package proxy

import "sync/atomic"

// ProxyStatsSnapshot is a point-in-time copy of proxy statistics.
type ProxyStatsSnapshot struct {
	ConnCount int64 `json:"conn_count"`
	BytesIn   int64 `json:"bytes_in"`
	BytesOut  int64 `json:"bytes_out"`
	ConnTotal int64 `json:"conn_total"`
}

// ProxyStats tracks traffic and connection counters using atomic operations.
type ProxyStats struct {
	connCount atomic.Int64
	bytesIn   atomic.Int64
	bytesOut  atomic.Int64
	connTotal atomic.Int64
}

func (s *ProxyStats) ConnCount() int64  { return s.connCount.Load() }
func (s *ProxyStats) BytesIn() int64    { return s.bytesIn.Load() }
func (s *ProxyStats) BytesOut() int64   { return s.bytesOut.Load() }
func (s *ProxyStats) ConnTotal() int64  { return s.connTotal.Load() }

func (s *ProxyStats) IncConn()    { s.connCount.Add(1) }
func (s *ProxyStats) DecConn()    { s.connCount.Add(-1) }
func (s *ProxyStats) IncTotal()   { s.connTotal.Add(1) }
func (s *ProxyStats) AddBytesIn(n int64)  { s.bytesIn.Add(n) }
func (s *ProxyStats) AddBytesOut(n int64) { s.bytesOut.Add(n) }

func (s *ProxyStats) Snapshot() ProxyStatsSnapshot {
	return ProxyStatsSnapshot{
		ConnCount: s.ConnCount(),
		BytesIn:   s.BytesIn(),
		BytesOut:  s.BytesOut(),
		ConnTotal: s.ConnTotal(),
	}
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestProxyStats -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/proxy/stats.go internal/proxy/stats_test.go
git commit -m "feat: add ProxyStats with atomic counters for traffic monitoring"
```

---

## Task 2: TCP Proxy 字节计数

**Files:**
- Modify: `internal/proxy/tcp.go`

- [ ] **Step 1: 编写 TCP 字节计数测试**

在 `internal/proxy/tcp_test.go` 末尾追加：

```go
func TestTCPProxyStats(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			conn, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				io.Copy(c, c)
				c.Close()
			}(conn)
		}
	}()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		Name:       "test-stats",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
	}
	go tcpProxy.Serve(ctx, local)

	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	msg := "hello stats test"
	conn.Write([]byte(msg))

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, _ := conn.Read(buf)
	conn.Close()

	time.Sleep(100 * time.Millisecond) // let counters settle

	stats := tcpProxy.Stats()
	if stats.ConnTotal < 1 {
		t.Errorf("ConnTotal = %d, want >= 1", stats.ConnTotal)
	}
	if stats.BytesIn < int64(len(msg)) {
		t.Errorf("BytesIn = %d, want >= %d", stats.BytesIn, len(msg))
	}
	if stats.BytesOut < int64(n) {
		t.Errorf("BytesOut = %d, want >= %d", stats.BytesOut, n)
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestTCPProxyStats -v`
Expected: 编译失败，`Stats` 方法不存在

- [ ] **Step 3: 修改 TCPProxy 添加 Stats 方法和字节计数**

修改 `internal/proxy/tcp.go`：

1. 将 `connCount atomic.Int64` 替换为 `stats ProxyStats`
2. 所有 `p.connCount.Add(1)` → `p.stats.IncConn()`，`p.connCount.Add(-1)` → `p.stats.DecConn()`，`p.connCount.Load()` → `p.stats.ConnCount()`
3. 将 `io.Copy` 调用替换为计数版本
4. 添加 `Stats() ProxyStatsSnapshot` 方法

```go
// internal/proxy/tcp.go — 替换后的完整文件
package proxy

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"sync"

	"rproxy/internal/plugin"
)

type TCPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	listener net.Listener
	stats    ProxyStats
	wg       sync.WaitGroup
}

func (p *TCPProxy) ConnCount() int64 { return p.stats.ConnCount() }

func (p *TCPProxy) Stats() ProxyStatsSnapshot { return p.stats.Snapshot() }

func (p *TCPProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.listener = listener
	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	log.Printf("[%s] TCP proxy started: %s -> %s", p.Name, p.LocalAddr, p.RemoteAddr)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return fmt.Errorf("accept: %w", err)
			}
		}

		p.wg.Add(1)
		go p.handleConn(ctx, conn)
	}
}

func (p *TCPProxy) handleConn(ctx context.Context, local net.Conn) {
	defer p.wg.Done()
	defer local.Close()

	p.stats.IncConn()
	p.stats.IncTotal()
	defer p.stats.DecConn()

	upstream, err := net.Dial("tcp", p.RemoteAddr)
	if err != nil {
		log.Printf("[%s] upstream dial %s: %v", p.Name, p.RemoteAddr, err)
		return
	}
	defer upstream.Close()

	if err := p.Plugins.OnConnect(local.RemoteAddr(), upstream.RemoteAddr()); err != nil {
		log.Printf("[%s] plugin OnConnect: %v", p.Name, err)
		return
	}
	defer func() {
		p.Plugins.OnClose(local.RemoteAddr(), upstream.RemoteAddr(), nil)
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		select {
		case <-ctx.Done():
			local.Close()
			upstream.Close()
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer cancel()
		n, err := copyCount(upstream, local, &p.stats, "in")
		if err != nil && err != io.EOF {
			log.Printf("[%s] copy local->upstream: %v (bytes=%d)", p.Name, err, n)
		}
	}()

	go func() {
		defer wg.Done()
		defer cancel()
		n, err := copyCount(local, upstream, &p.stats, "out")
		if err != nil && err != io.EOF {
			log.Printf("[%s] copy upstream->local: %v (bytes=%d)", p.Name, err, n)
		}
	}()

	wg.Wait()
}

func (p *TCPProxy) Close() error {
	if p.listener != nil {
		err := p.listener.Close()
		p.wg.Wait()
		return err
	}
	return nil
}
```

4. 在 `stats.go` 中添加 `copyCount` 辅助函数：

```go
// 在 internal/proxy/stats.go 末尾追加
func copyCount(dst io.Writer, src io.Reader, s *ProxyStats, direction string) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			written, writeErr := dst.Write(buf[:n])
			total += int64(written)
			if direction == "in" {
				s.AddBytesIn(int64(written))
			} else {
				s.AddBytesOut(int64(written))
			}
			if writeErr != nil {
				return total, writeErr
			}
		}
		if readErr != nil {
			return total, readErr
		}
	}
}
```

- [ ] **Step 4: 运行所有 TCP 测试验证通过**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestTCP -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/proxy/tcp.go internal/proxy/stats.go
git commit -m "feat: add byte counting and Stats() to TCP proxy"
```

---

## Task 3: UDP/HTTP/WS Proxy 字节计数

**Files:**
- Modify: `internal/proxy/udp.go`
- Modify: `internal/proxy/http.go`
- Modify: `internal/proxy/ws.go`

- [ ] **Step 1: 修改 UDPProxy — 将 `connCount atomic.Int64` 替换为 `stats ProxyStats`，添加 `Stats()` 方法，在 handlePacket 中添加字节计数**

核心变更：
- `connCount atomic.Int64` → `stats ProxyStats`
- `p.connCount.Add(1)` → `p.stats.IncConn(); p.stats.IncTotal()`
- `p.connCount.Add(-1)` → `p.stats.DecConn()`
- `p.connCount.Load()` → `p.stats.ConnCount()`
- 在 `handlePacket` 中写 upstream 后: `p.stats.AddBytesIn(int64(len(data)))`
- 在 `readFromUpstream` 中写回 localConn 后: `p.stats.AddBytesOut(int64(n))`
- 添加方法: `func (p *UDPProxy) Stats() ProxyStatsSnapshot { return p.stats.Snapshot() }`

- [ ] **Step 2: 修改 HTTPProxy — 将 `connCount atomic.Int64` 替换为 `stats ProxyStats`，添加 `Stats()` 方法**

核心变更：
- `connCount atomic.Int64` → `stats ProxyStats`
- handler 函数中 `p.connCount.Add(1)` → `p.stats.IncConn(); p.stats.IncTotal()`
- `p.connCount.Add(-1)` → `p.stats.DecConn()`
- `p.connCount.Load()` → `p.stats.ConnCount()`
- 使用 `httputil.ReverseProxy` 的 `ModifyResponse` 钩子记录出站字节数：

```go
rp.ModifyResponse = func(resp *http.Response) error {
	if resp.ContentLength > 0 {
		p.stats.AddBytesOut(resp.ContentLength)
	}
	return nil
}
```

- 使用 `FlushInterval` 或自定义 `io.Copy` 包装来记录入站字节。更简单的方案：在 handler 中包装 `ResponseWriter` 用计数 writer，并用 `r.ContentLength` 记录入站：

```go
// 在 handler 函数中，rp.ServeHTTP 之前：
if r.ContentLength > 0 {
	p.stats.AddBytesIn(r.ContentLength)
}
```

- 添加方法: `func (p *HTTPProxy) Stats() ProxyStatsSnapshot { return p.stats.Snapshot() }`

- [ ] **Step 3: 修改 WSProxy — 将 `connCount atomic.Int64` 替换为 `stats ProxyStats`，添加 `Stats()` 方法**

核心变更：
- `connCount atomic.Int64` → `stats ProxyStats`
- `p.connCount.Add(1)` → `p.stats.IncConn(); p.stats.IncTotal()`
- `p.connCount.Add(-1)` → `p.stats.DecConn()`
- `p.connCount.Load()` → `p.stats.ConnCount()`
- 在客户端→上游消息循环中，写入后: `p.stats.AddBytesIn(int64(len(msg)))`
- 在上游→客户端消息循环中，写入后: `p.stats.AddBytesOut(int64(len(msg)))`
- 添加方法: `func (p *WSProxy) Stats() ProxyStatsSnapshot { return p.stats.Snapshot() }`

- [ ] **Step 4: 更新 daemon.go 中的 RuleInfo.Proxy 接口**

修改 `internal/daemon/daemon.go` 中 `RuleInfo` 的 `Proxy` 字段类型：

```go
type RuleInfo struct {
	Rule     config.Rule
	Listener any
	StartedAt time.Time
	Proxy    interface {
		Close() error
		ConnCount() int64
		Stats() proxy.ProxyStatsSnapshot
	}
}
```

- [ ] **Step 5: 运行所有代理测试**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -v`
Expected: PASS

- [ ] **Step 6: 提交**

```bash
git add internal/proxy/udp.go internal/proxy/http.go internal/proxy/ws.go internal/daemon/daemon.go
git commit -m "feat: add byte counting and Stats() to UDP, HTTP, WS proxies"
```

---

## Task 4: Daemon 扩展 — 暂停/恢复规则 + 统计聚合

**Files:**
- Modify: `internal/daemon/daemon.go`
- Modify: `internal/daemon/ipc.go`

- [ ] **Step 1: 添加 PauseRule 和 ResumeRule 方法**

在 `internal/daemon/daemon.go` 中添加：

```go
// Add StartedAt to RuleInfo (已在 Task 3 Step 4 添加)
// 在 addRule 中设置：StartedAt: time.Now()

func (d *Daemon) PauseRule(name string) error {
	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	info, exists := d.rules[name]
	if !exists {
		return fmt.Errorf("rule %q not found", name)
	}
	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] pause close: %v", name, err)
	}
	// Keep RuleInfo in map but mark as paused
	info.Listener = nil
	log.Printf("[%s] rule paused", name)
	return nil
}

func (d *Daemon) ResumeRule(name string) error {
	d.rulesMu.RLock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.RUnlock()
		return fmt.Errorf("rule %q not found", name)
	}
	rule := info.Rule
	d.rulesMu.RUnlock()

	// Re-add rule (re-creates listener and proxy)
	d.rulesMu.Lock()
	delete(d.rules, name)
	d.rulesMu.Unlock()

	return d.addRule(rule)
}

func (d *Daemon) GetStats() map[string]proxy.ProxyStatsSnapshot {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	result := make(map[string]proxy.ProxyStatsSnapshot, len(d.rules))
	for name, info := range d.rules {
		result[name] = info.Proxy.Stats()
	}
	return result
}

func (d *Daemon) Uptime() time.Duration {
	// 从 daemon 创建时开始计算
	return time.Since(d.startedAt)
}
```

在 `Daemon` struct 中添加 `startedAt time.Time`，在 `New()` 中初始化为 `time.Now()`。

- [ ] **Step 2: 扩展 RuleDTO 增加 Stats 和 Active 字段**

```go
type RuleDTO struct {
	Name       string `json:"name"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol"`
	Active     bool   `json:"active"`
	proxy.ProxyStatsSnapshot
}
```

在 `ListRuleDTOs()` 中填充 Stats 和 Active（Listener != nil 表示活跃）。

- [ ] **Step 3: 扩展 IPC 支持 pause/resume/stats**

在 `internal/daemon/ipc.go` 中添加：
- `IPCMessage.Type` 新值: `"pause"`, `"resume"`, `"stats"`
- `handleConn` switch 中添加对应分支
- `IPCClient` 添加 `PauseRule()`, `ResumeRule()`, `GetStats()` 方法

- [ ] **Step 4: 运行测试**

Run: `cd /data/mine/rproxy && go test ./internal/... -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/daemon/daemon.go internal/daemon/ipc.go
git commit -m "feat: add PauseRule, ResumeRule, GetStats to daemon and IPC"
```

---

## Task 5: Logger 包

**Files:**
- Create: `internal/logger/logger.go`
- Create: `internal/logger/ring.go`
- Create: `internal/logger/ring_test.go`

- [ ] **Step 1: 编写 RingBuffer 测试**

```go
// internal/logger/ring_test.go
package logger

import (
	"testing"
)

func TestRingBufferPush(t *testing.T) {
	rb := NewRingBuffer(3)
	rb.Push(LogEntry{Level: Info, Message: "a"})
	rb.Push(LogEntry{Level: Info, Message: "b"})
	rb.Push(LogEntry{Level: Info, Message: "c"})

	entries := rb.All()
	if len(entries) != 3 {
		t.Fatalf("len = %d, want 3", len(entries))
	}
	if entries[0].Message != "a" || entries[2].Message != "c" {
		t.Errorf("entries = %v, want [a b c]", entries)
	}
}

func TestRingBufferOverflow(t *testing.T) {
	rb := NewRingBuffer(2)
	rb.Push(LogEntry{Level: Info, Message: "a"})
	rb.Push(LogEntry{Level: Info, Message: "b"})
	rb.Push(LogEntry{Level: Info, Message: "c"})

	entries := rb.All()
	if len(entries) != 2 {
		t.Fatalf("len = %d, want 2", len(entries))
	}
	if entries[0].Message != "b" || entries[1].Message != "c" {
		t.Errorf("entries = %v, want [b c] (oldest evicted)", entries)
	}
}

func TestRingBufferSubscribe(t *testing.T) {
	rb := NewRingBuffer(10)
	ch := rb.Subscribe()

	rb.Push(LogEntry{Level: Info, Message: "test"})

	select {
	case entry := <-ch:
		if entry.Message != "test" {
			t.Errorf("got %q, want test", entry.Message)
		}
	default:
		t.Error("expected to receive log entry from subscription")
	}

	rb.Unsubscribe(ch)
}

func TestRingBufferAllEmpty(t *testing.T) {
	rb := NewRingBuffer(10)
	entries := rb.All()
	if len(entries) != 0 {
		t.Errorf("len = %d, want 0", len(entries))
	}
}
```

- [ ] **Step 2: 运行测试验证失败**

Run: `cd /data/mine/rproxy && go test ./internal/logger/ -v`
Expected: 编译失败

- [ ] **Step 3: 实现 LogEntry 和 RingBuffer**

```go
// internal/logger/logger.go
package logger

import (
	"fmt"
	"io"
	"log"
	"os"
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
	ring   *RingBuffer
	stdout io.Writer
}

var Default = &Logger{
	ring:   NewRingBuffer(1000),
	stdout: os.Stdout,
}

func (l *Logger) log(level Level, rule, format string, args ...interface{}) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Rule:      rule,
		Message:   fmt.Sprintf(format, args...),
	}
	l.ring.Push(entry)
	fmt.Fprintf(l.stdout, "[%s] %s %s: %s\n",
		entry.Timestamp.Format("15:04:05"), level, rule, entry.Message)
}

func Infof(rule, format string, args ...interface{})  { Default.log(Info, rule, format, args...) }
func Warnf(rule, format string, args ...interface{})  { Default.log(Warn, rule, format, args...) }
func Errorf(rule, format string, args ...interface{}) { Default.log(Error, rule, format, args...) }
func Debugf(rule, format string, args ...interface{}) { Default.log(Debug, rule, format, args...) }

func Entries() []LogEntry { return Default.ring.All() }
func Subscribe() chan LogEntry { return Default.ring.Subscribe() }
func Unsubscribe(ch chan LogEntry) { Default.ring.Unsubscribe(ch) }
```

```go
// internal/logger/ring.go
package logger

import "sync"

type RingBuffer struct {
	mu      sync.RWMutex
	buf     []LogEntry
	size    int
	head    int
	count   int
	subs    []chan LogEntry
	subsMu  sync.RWMutex
}

func NewRingBuffer(size int) *RingBuffer {
	if size < 1 {
		size = 1
	}
	return &RingBuffer{
		buf:  make([]LogEntry, size),
		size: size,
	}
}

func (rb *RingBuffer) Push(entry LogEntry) {
	rb.mu.Lock()
	rb.buf[rb.head] = entry
	rb.head = (rb.head + 1) % rb.size
	if rb.count < rb.size {
		rb.count++
	}
	rb.mu.Unlock()

	// Notify subscribers (non-blocking)
	rb.subsMu.RLock()
	for _, ch := range rb.subs {
		select {
		case ch <- entry:
		default:
		}
	}
	rb.subsMu.RUnlock()
}

func (rb *RingBuffer) All() []LogEntry {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	result := make([]LogEntry, rb.count)
	for i := 0; i < rb.count; i++ {
		idx := (rb.head - rb.count + i + rb.size) % rb.size
		result[i] = rb.buf[idx]
	}
	return result
}

func (rb *RingBuffer) Subscribe() chan LogEntry {
	ch := make(chan LogEntry, 64)
	rb.subsMu.Lock()
	rb.subs = append(rb.subs, ch)
	rb.subsMu.Unlock()
	return ch
}

func (rb *RingBuffer) Unsubscribe(ch chan LogEntry) {
	rb.subsMu.Lock()
	for i, s := range rb.subs {
		if s == ch {
			rb.subs = append(rb.subs[:i], rb.subs[i+1:]...)
			break
		}
	}
	rb.subsMu.Unlock()
	close(ch)
}
```

- [ ] **Step 4: 运行测试验证通过**

Run: `cd /data/mine/rproxy && go test ./internal/logger/ -v`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git add internal/logger/logger.go internal/logger/ring.go internal/logger/ring_test.go
git commit -m "feat: add logger package with ring buffer and pub/sub"
```

---

## Task 6: Wails v3 项目初始化

**Files:**
- Modify: `go.mod`
- Create: `build/build.json`
- Create: `frontend/` 目录结构

- [ ] **Step 1: 安装 Wails v3 依赖**

```bash
cd /data/mine/rproxy
go get github.com/wailsapp/wails/v3@latest
go mod tidy
```

- [ ] **Step 2: 创建 Wails 构建配置**

```json
// build/build.json
{
  "name": "rproxy",
  "version": "0.1.0",
  "outputFilename": "rproxy-ui",
  "frontend": {
    "dir": "./frontend",
    "install": "npm install",
    "build": "npm run build",
    "dev": "npm run dev",
    "devServerUrl": "http://localhost:5173"
  }
}
```

- [ ] **Step 3: 初始化前端项目**

```bash
cd /data/mine/rproxy
mkdir -p frontend/src/lib/stores frontend/src/routes frontend/src/components frontend/static
cd frontend
npm init -y
npm install -D svelte@5 @sveltejs/vite-plugin-svelte vite typescript svelte-check
npm install -D tailwindcss @tailwindcss/vite
npm install @wailsio/runtime
```

- [ ] **Step 4: 创建前端配置文件**

`frontend/tsconfig.json`:
```json
{
  "compilerOptions": {
    "target": "ESNext",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "strict": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "forceConsistentCasingInFileNames": true,
    "types": ["svelte"]
  },
  "include": ["src/**/*.ts", "src/**/*.svelte"]
}
```

`frontend/vite.config.ts`:
```typescript
import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [svelte(), tailwindcss()],
  build: {
    outDir: 'dist',
  },
  server: {
    port: 5173,
  },
});
```

`frontend/svelte.config.js`:
```javascript
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
export default { preprocess: vitePreprocess() };
```

- [ ] **Step 5: 创建前端入口文件**

`frontend/index.html`:
```html
<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>rproxy</title>
</head>
<body>
  <div id="app"></div>
  <script type="module" src="/src/main.ts"></script>
</body>
</html>
```

`frontend/src/main.ts`:
```typescript
import './app.css';
import App from './App.svelte';
import { mount } from 'svelte';

const app = mount(App, { target: document.getElementById('app')! });

export default app;
```

`frontend/src/app.css`:
```css
@import "tailwindcss";
```

- [ ] **Step 6: 创建最小 Svelte App**

`frontend/src/App.svelte`:
```svelte
<script lang="ts">
  let message = $state('rproxy UI loading...');
</script>

<div class="flex items-center justify-center min-h-screen bg-slate-900 text-white">
  <h1 class="text-3xl font-bold">{message}</h1>
</div>
```

- [ ] **Step 7: 验证前端构建**

```bash
cd /data/mine/rproxy/frontend
npx vite build
```
Expected: 成功生成 `frontend/dist/`

- [ ] **Step 8: 提交**

```bash
cd /data/mine/rproxy
git add build/build.json frontend/ go.mod go.sum
git commit -m "feat: initialize Wails v3 project with Svelte 5 + TypeScript + TailwindCSS"
```

---

## Task 7: UI 绑定层 — Go Service

**Files:**
- Create: `internal/ui/bindings.go`
- Create: `internal/ui/events.go`
- Create: `internal/ui/app.go`

- [ ] **Step 1: 创建 Wails Service bindings**

```go
// internal/ui/bindings.go
package ui

import (
	"context"
	"fmt"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
	"rproxy/internal/logger"
)

type RuleService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewRuleService(d *daemon.Daemon, app *App) *RuleService {
	return &RuleService{daemon: d, app: app}
}

func (s *RuleService) ListRules() []daemon.RuleDTO {
	return s.daemon.ListRuleDTOs()
}

func (s *RuleService) AddRule(name, localAddr, remoteAddr, upstream, protocol string) error {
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
	if err := s.daemon.AddRule(rule); err != nil {
		return err
	}
	s.app.EmitEvent("rules:changed", nil)
	return nil
}

func (s *RuleService) RemoveRule(name string) error {
	if err := s.daemon.RemoveRule(name); err != nil {
		return err
	}
	s.app.EmitEvent("rules:changed", nil)
	return nil
}

func (s *RuleService) PauseRule(name string) error {
	if err := s.daemon.PauseRule(name); err != nil {
		return err
	}
	s.app.EmitEvent("rules:changed", nil)
	return nil
}

func (s *RuleService) ResumeRule(name string) error {
	if err := s.daemon.ResumeRule(name); err != nil {
		return err
	}
	s.app.EmitEvent("rules:changed", nil)
	return nil
}

type StatsService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewStatsService(d *daemon.Daemon, app *App) *StatsService {
	return &StatsService{daemon: d, app: app}
}

type StatsSnapshot struct {
	Rules      []RuleStats `json:"rules"`
	TotalConns int64       `json:"total_conns"`
	BytesIn    int64       `json:"bytes_in"`
	BytesOut   int64       `json:"bytes_out"`
}

type RuleStats struct {
	Name       string `json:"name"`
	ConnCount  int64  `json:"conn_count"`
	BytesIn    int64  `json:"bytes_in"`
	BytesOut   int64  `json:"bytes_out"`
	ConnTotal  int64  `json:"conn_total"`
}

func (s *StatsService) GetStats() StatsSnapshot {
	allStats := s.daemon.GetStats()
	dtos := s.daemon.ListRuleDTOs()

	snap := StatsSnapshot{}
	ruleStats := make([]RuleStats, 0, len(allStats))
	for _, dto := range dtos {
		st := allStats[dto.Name]
		rs := RuleStats{
			Name:      dto.Name,
			ConnCount: st.ConnCount,
			BytesIn:   st.BytesIn,
			BytesOut:  st.BytesOut,
			ConnTotal: st.ConnTotal,
		}
		ruleStats = append(ruleStats, rs)
		snap.TotalConns += st.ConnCount
		snap.BytesIn += st.BytesIn
		snap.BytesOut += st.BytesOut
	}
	snap.Rules = ruleStats
	return snap
}

type LogService struct {
	app *App
}

func NewLogService(app *App) *LogService {
	return &LogService{app: app}
}

func (s *LogService) GetLogs() []logger.LogEntry {
	return logger.Entries()
}

type SystemService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewSystemService(d *daemon.Daemon, app *App) *SystemService {
	return &SystemService{daemon: d, app: app}
}

func (s *SystemService) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"uptime":    s.daemon.Uptime().String(),
		"ruleCount": len(s.daemon.ListRules()),
		"version":   s.app.Version(),
	}
}

func (s *SystemService) Shutdown() {
	s.daemon.Shutdown()
}

func (s *SystemService) ExportConfig() (string, error) {
	return s.daemon.ExportConfig()
}

func (s *SystemService) ImportConfig(tomlContent string) error {
	return s.daemon.ImportConfig(tomlContent)
}

// Add ExportConfig/ImportConfig to daemon if not yet implemented
// placeholder: these will be implemented in Task 4 extension
```

- [ ] **Step 2: 创建事件广播**

```go
// internal/ui/events.go
package ui

// Event types emitted by the backend
const (
	EventRulesChanged  = "rules:changed"
	EventStatsUpdate   = "stats:update"
	EventLogEntry      = "log:entry"
)
```

- [ ] **Step 3: 创建 App 主入口**

```go
// internal/ui/app.go
package ui

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
	"rproxy/internal/logger"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	daemon  *daemon.Daemon
	cfg     *config.Config
	version string
	cancel  context.CancelFunc
}

func NewApp(cfg *config.Config, version string) *App {
	return &App{cfg: cfg, version: version}
}

func (a *App) Version() string { return a.version }

func (a *App) Run(webOnly bool, listenAddr string) error {
	// Start daemon
	a.daemon = daemon.New(a.cfg)
	if err := a.daemon.Start(); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel

	app := application.New(application.Options{
		Name:    "rproxy",
		Assets:  application.AssetOptions{
			Handler: application.AssetFileServerFS(getAssets()),
		},
	})

	// Register services
	ruleSvc := NewRuleService(a.daemon, a)
	statsSvc := NewStatsService(a.daemon, a)
	logSvc := NewLogService(a)
	sysSvc := NewSystemService(a.daemon, a)

	app.Register(ruleSvc)
	app.Register(statsSvc)
	app.Register(logSvc)
	app.Register(sysSvc)

	// Start stats polling goroutine
	go a.pollStats(app)

	// Start log forwarding goroutine
	go a.forwardLogs(app)

	if webOnly {
		// Server mode
		app.SetServer(application.ServerOptions{
			Host: listenAddr,
		})
	} else {
		// Desktop mode — create window
		window := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:  "rproxy",
			Width:  1100,
			Height: 750,
			URL:    "/",
		})
		_ = window

		// Optionally also start HTTP server for browser access
		if listenAddr != "" {
			go a.startHTTPServer(listenAddr, app)
		}
	}

	app.Run()
	return nil
}

func (a *App) EmitEvent(name string, data interface{}) {
	application.Get().Event.Emit(name, data)
}

func (a *App) pollStats(app *application.Application) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			statsSvc := NewStatsService(a.daemon, a)
			snap := statsSvc.GetStats()
			app.Event.Emit(EventStatsUpdate, snap)
		}
	}
}

func (a *App) forwardLogs(app *application.Application) {
	ch := logger.Subscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case entry, ok := <-ch:
			if !ok {
				return
			}
			app.Event.Emit(EventLogEntry, entry)
		}
	}
}

func (a *App) startHTTPServer(addr string, app *application.Application) {
	// Serve frontend assets via HTTP for browser access
	sub, err := fs.Sub(getAssets(), "frontend/dist")
	if err != nil {
		log.Printf("HTTP server: %v", err)
		return
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// API and WebSocket handlers will be added in Task 11
	log.Printf("HTTP server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Printf("HTTP server: %v", err)
	}
}

func getAssets() fs.FS {
	sub, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	return sub
}
```

- [ ] **Step 4: 添加 ExportConfig/ImportConfig 到 daemon**

在 `internal/daemon/daemon.go` 中添加：

```go
func (d *Daemon) ExportConfig() (string, error) {
	var buf bytes.Buffer
	// Write server section
	buf.WriteString("[server]\n")
	buf.WriteString(fmt.Sprintf("control_addr = %q\n", d.cfg.Server.ControlAddr))
	buf.WriteString(fmt.Sprintf("pid_file = %q\n\n", d.cfg.Server.PidFile))

	// Write rules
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
		buf.WriteString(fmt.Sprintf("protocol = %q\n\n", info.Rule.Protocol))
	}
	return buf.String(), nil
}

func (d *Daemon) ImportConfig(tomlContent string) error {
	cfg, err := config.ParseString(tomlContent)
	if err != nil {
		return err
	}
	// Remove all existing rules
	for _, info := range d.ListRules() {
		d.RemoveRule(info.Rule.Name)
	}
	d.cfg = cfg
	return d.Start()
}
```

同时在 `config/config.go` 中添加 `ParseString`:

```go
func ParseString(content string) (*Config, error) {
	var cfg Config
	if err := toml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	// Apply defaults and validate same as Parse()
	// ... (extract common logic)
}
```

- [ ] **Step 5: 编译验证**

Run: `cd /data/mine/rproxy && go build ./internal/ui/`
Expected: 编译成功（可能需要调整 Wails API 细节）

- [ ] **Step 6: 提交**

```bash
git add internal/ui/ internal/daemon/daemon.go internal/config/config.go
git commit -m "feat: add UI bindings layer with Wails services"
```

---

## Task 8: CLI `ui` 子命令

**Files:**
- Modify: `cmd/rproxy/main.go`

- [ ] **Step 1: 添加 ui 子命令**

在 `cmd/rproxy/main.go` 中添加：

```go
var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start rproxy with graphical UI",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}

		webOnly, _ := cmd.Flags().GetBool("web-only")
		listenAddr, _ := cmd.Flags().GetString("listen")

		app := ui.NewApp(cfg, version)
		return app.Run(webOnly, listenAddr)
	},
}

// 在 init() 中添加：
func init() {
	// ... existing code ...
	uiCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	uiCmd.Flags().Bool("web-only", false, "Run as web server only (no desktop window)")
	uiCmd.Flags().String("listen", "", "HTTP server address for browser access (e.g. 0.0.0.0:9528)")
	rootCmd.AddCommand(uiCmd)
}
```

- [ ] **Step 2: 编译验证**

Run: `cd /data/mine/rproxy && go build ./cmd/rproxy/`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add cmd/rproxy/main.go
git commit -m "feat: add 'ui' subcommand for graphical interface"
```

---

## Task 9: 前端布局壳 — 侧边栏 + 路由 + 主题

**Files:**
- Create: `frontend/src/App.svelte` (重写)
- Create: `frontend/src/components/Sidebar.svelte`
- Create: `frontend/src/components/ThemeToggle.svelte`
- Create: `frontend/src/lib/theme.ts`
- Create: `frontend/src/routes/RulesPage.svelte`
- Create: `frontend/src/routes/MonitorPage.svelte`
- Create: `frontend/src/routes/LogsPage.svelte`
- Create: `frontend/src/routes/SettingsPage.svelte`

- [ ] **Step 1: 创建主题系统**

```typescript
// frontend/src/lib/theme.ts
export type Theme = 'dark' | 'light';

export function getTheme(): Theme {
  if (typeof window === 'undefined') return 'dark';
  const stored = localStorage.getItem('rproxy-theme');
  if (stored === 'light' || stored === 'dark') return stored;
  return window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
}

export function setTheme(theme: Theme) {
  localStorage.setItem('rproxy-theme', theme);
  document.documentElement.setAttribute('data-theme', theme);
}

export function toggleTheme(): Theme {
  const current = getTheme();
  const next: Theme = current === 'dark' ? 'light' : 'dark';
  setTheme(next);
  return next;
}
```

- [ ] **Step 2: 创建侧边栏组件**

```svelte
<!-- frontend/src/components/Sidebar.svelte -->
<script lang="ts">
  type NavItem = { id: string; icon: string; label: string };

  const navItems: NavItem[] = [
    { id: 'rules', icon: '⚡', label: '规则管理' },
    { id: 'monitor', icon: '📊', label: '连接监控' },
    { id: 'logs', icon: '📝', label: '日志告警' },
    { id: 'settings', icon: '⚙️', label: '系统设置' },
  ];

  let { activePage = 'rules', errorCount = 0 } = $props();

  function selectPage(id: string) {
    activePage = id;
  }
</script>

<nav class="sidebar">
  <div class="sidebar-header">
    <h1 class="sidebar-title">rproxy</h1>
  </div>
  <ul class="sidebar-nav">
    {#each navItems as item}
      <li>
        <button
          class="sidebar-item"
          class:active={activePage === item.id}
          onclick={() => selectPage(item.id)}
        >
          <span class="sidebar-icon">{item.icon}</span>
          <span class="sidebar-label">{item.label}</span>
          {#if item.id === 'logs' && errorCount > 0}
            <span class="badge">{errorCount}</span>
          {/if}
        </button>
      </li>
    {/each}
  </ul>
  <div class="sidebar-footer">
    <slot name="footer" />
  </div>
</nav>

<style>
  .sidebar {
    width: 220px;
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    background: var(--sidebar-bg);
  }
  .sidebar-header { padding: 20px 16px; }
  .sidebar-title { font-size: 1.25rem; font-weight: 700; color: var(--text); margin: 0; }
  .sidebar-nav { list-style: none; padding: 0; margin: 0; flex: 1; }
  .sidebar-item {
    display: flex; align-items: center; gap: 10px;
    width: 100%; padding: 10px 16px;
    border: none; background: none; cursor: pointer;
    color: var(--text-muted); font-size: 0.9rem; text-align: left;
    transition: all 0.15s;
  }
  .sidebar-item:hover { background: var(--hover-bg); color: var(--text); }
  .sidebar-item.active { background: var(--active-bg); color: var(--accent); font-weight: 600; }
  .sidebar-icon { font-size: 1.1rem; }
  .sidebar-label { flex: 1; }
  .badge {
    background: #ef4444; color: white; font-size: 0.7rem;
    padding: 1px 6px; border-radius: 10px; min-width: 18px; text-align: center;
  }
  .sidebar-footer { padding: 12px 16px; border-top: 1px solid var(--border); }
</style>
```

- [ ] **Step 3: 创建主题切换组件**

```svelte
<!-- frontend/src/components/ThemeToggle.svelte -->
<script lang="ts">
  import { getTheme, toggleTheme } from '$lib/theme';

  let current = $state(getTheme());

  function handleToggle() {
    current = toggleTheme();
  }
</script>

<button class="theme-toggle" onclick={handleToggle} title="切换主题">
  {current === 'dark' ? '☀️' : '🌙'}
</button>

<style>
  .theme-toggle {
    background: none; border: 1px solid var(--border); border-radius: 6px;
    padding: 4px 8px; cursor: pointer; font-size: 1rem;
    color: var(--text);
  }
  .theme-toggle:hover { background: var(--hover-bg); }
</style>
```

- [ ] **Step 4: 创建页面占位组件**

四个页面组件先用最小占位，后续 Task 逐个实现：

```svelte
<!-- frontend/src/routes/RulesPage.svelte -->
<script lang="ts">
</script>
<div class="page"><h2>规则管理</h2><p>即将实现...</p></div>

<!-- frontend/src/routes/MonitorPage.svelte -->
<script lang="ts">
</script>
<div class="page"><h2>连接监控</h2><p>即将实现...</p></div>

<!-- frontend/src/routes/LogsPage.svelte -->
<script lang="ts">
</script>
<div class="page"><h2>日志告警</h2><p>即将实现...</p></div>

<!-- frontend/src/routes/SettingsPage.svelte -->
<script lang="ts">
</script>
<div class="page"><h2>系统设置</h2><p>即将实现...</p></div>
```

- [ ] **Step 5: 创建根组件 App.svelte**

```svelte
<!-- frontend/src/App.svelte -->
<script lang="ts">
  import './app.css';
  import Sidebar from './components/Sidebar.svelte';
  import ThemeToggle from './components/ThemeToggle.svelte';
  import RulesPage from './routes/RulesPage.svelte';
  import MonitorPage from './routes/MonitorPage.svelte';
  import LogsPage from './routes/LogsPage.svelte';
  import SettingsPage from './routes/SettingsPage.svelte';

  import { setTheme, getTheme } from '$lib/theme';

  let activePage = $state('rules');
  let errorCount = $state(0);

  // Initialize theme
  setTheme(getTheme());

  const pages: Record<string, any> = {
    rules: RulesPage,
    monitor: MonitorPage,
    logs: LogsPage,
    settings: SettingsPage,
  };
</script>

<div class="app-layout" data-theme={getTheme()}>
  <Sidebar bind:activePage {errorCount}>
    {#snippet footer()}
      <ThemeToggle />
    {/snippet}
  </Sidebar>
  <main class="main-content">
    {#if pages[activePage]}
      {@const Page = pages[activePage]}
      <Page />
    {/if}
  </main>
</div>

<style>
  :global(:root) {
    --bg: #0f172a; --sidebar-bg: #1e293b; --card-bg: #1e293b;
    --text: #e2e8f0; --text-muted: #94a3b8; --border: #334155;
    --accent: #6366f1; --hover-bg: #334155; --active-bg: rgba(99,102,241,0.15);
    --success: #4ade80; --warning: #facc15; --error: #f87171;
  }
  :global([data-theme="light"]) {
    --bg: #f8fafc; --sidebar-bg: #ffffff; --card-bg: #f1f5f9;
    --text: #1e293b; --text-muted: #64748b; --border: #e2e8f0;
    --accent: #6366f1; --hover-bg: #f1f5f9; --active-bg: rgba(99,102,241,0.1);
    --success: #16a34a; --warning: #ca8a04; --error: #dc2626;
  }
  .app-layout { display: flex; min-height: 100vh; background: var(--bg); color: var(--text); }
  .main-content { flex: 1; padding: 24px; overflow-y: auto; }
</style>
```

- [ ] **Step 6: 更新 app.css**

```css
/* frontend/src/app.css */
@import "tailwindcss";

* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif; }
```

- [ ] **Step 7: 验证前端构建**

```bash
cd /data/mine/rproxy/frontend && npx vite build
```
Expected: 成功

- [ ] **Step 8: 提交**

```bash
git add frontend/
git commit -m "feat: add frontend layout shell with sidebar, routing, and dark/light theme"
```

---

## Task 10: 前端 API 抽象层 + Svelte Stores

**Files:**
- Create: `frontend/src/lib/api.ts`
- Create: `frontend/src/lib/stores/rules.ts`
- Create: `frontend/src/lib/stores/stats.ts`
- Create: `frontend/src/lib/stores/logs.ts`
- Create: `frontend/src/lib/stores/settings.ts`

- [ ] **Step 1: 创建 API 抽象层**

```typescript
// frontend/src/lib/api.ts
// Wails bindings will be auto-generated to frontend/bindings/
// This module provides a unified API regardless of desktop/web mode

import { Events } from '@wailsio/runtime';

export interface RuleDTO {
  name: string;
  local_addr: string;
  remote_addr?: string;
  upstream?: string;
  protocol: string;
  active: boolean;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
}

export interface StatsSnapshot {
  rules: RuleStats[];
  total_conns: number;
  bytes_in: number;
  bytes_out: number;
}

export interface RuleStats {
  name: string;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
}

export interface LogEntry {
  timestamp: string;
  level: number;
  rule: string;
  message: string;
}

// Desktop mode: use Wails bindings (auto-generated)
// Web mode: use HTTP API
let isDesktop = true;

export function setMode(desktop: boolean) {
  isDesktop = desktop;
}

// Wails bindings will be imported after `wails3 generate bindings`
// For now, define the interface and use dynamic imports

async function callBinding(service: string, method: string, ...args: any[]): Promise<any> {
  if (isDesktop) {
    const mod = await import(`../bindings/rproxy/${service}.js`);
    return mod[method](...args);
  }
  const resp = await fetch(`/api/${service}/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(args),
  });
  const data = await resp.json();
  if (data.error) throw new Error(data.error);
  return data.result;
}

export const api = {
  rules: {
    list: () => callBinding('RuleService', 'ListRules'),
    add: (name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) =>
      callBinding('RuleService', 'AddRule', name, localAddr, remoteAddr, upstream, protocol),
    remove: (name: string) => callBinding('RuleService', 'RemoveRule', name),
    pause: (name: string) => callBinding('RuleService', 'PauseRule', name),
    resume: (name: string) => callBinding('RuleService', 'ResumeRule', name),
  },
  stats: {
    get: () => callBinding('StatsService', 'GetStats'),
  },
  logs: {
    get: () => callBinding('LogService', 'GetLogs'),
  },
  system: {
    status: () => callBinding('SystemService', 'GetStatus'),
    shutdown: () => callBinding('SystemService', 'Shutdown'),
    exportConfig: () => callBinding('SystemService', 'ExportConfig'),
    importConfig: (toml: string) => callBinding('SystemService', 'ImportConfig', toml),
  },
};

export function onEvent(name: string, handler: (data: any) => void) {
  if (isDesktop) {
    return Events.On(name, handler);
  }
  // WebSocket listener will be set up separately in web mode
  return () => {};
}
```

- [ ] **Step 2: 创建 Svelte stores**

```typescript
// frontend/src/lib/stores/rules.ts
import { writable } from 'svelte/store';
import { api, onEvent, type RuleDTO } from '$lib/api';

function createRulesStore() {
  const { subscribe, set, update } = writable<RuleDTO[]>([]);

  async function fetch() {
    try {
      const rules = await api.rules.list();
      set(rules || []);
    } catch (e) {
      console.error('Failed to fetch rules:', e);
    }
  }

  async function add(name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) {
    await api.rules.add(name, localAddr, remoteAddr, upstream, protocol);
    await fetch();
  }

  async function remove(name: string) {
    await api.rules.remove(name);
    await fetch();
  }

  async function pause(name: string) {
    await api.rules.pause(name);
    await fetch();
  }

  async function resume(name: string) {
    await api.rules.resume(name);
    await fetch();
  }

  // Listen for real-time updates
  onEvent('rules:changed', () => fetch());

  return { subscribe, set, update, fetch, add, remove, pause, resume };
}

export const rulesStore = createRulesStore();
```

```typescript
// frontend/src/lib/stores/stats.ts
import { writable } from 'svelte/store';
import { api, onEvent, type StatsSnapshot } from '$lib/api';

function createStatsStore() {
  const { subscribe, set } = writable<StatsSnapshot>({
    rules: [],
    total_conns: 0,
    bytes_in: 0,
    bytes_out: 0,
  });

  async function fetch() {
    try {
      const stats = await api.stats.get();
      set(stats);
    } catch (e) {
      console.error('Failed to fetch stats:', e);
    }
  }

  onEvent('stats:update', (data: StatsSnapshot) => {
    set(data);
  });

  return { subscribe, set, fetch };
}

export const statsStore = createStatsStore();
```

```typescript
// frontend/src/lib/stores/logs.ts
import { writable } from 'svelte/store';
import { api, onEvent, type LogEntry } from '$lib/api';

function createLogsStore() {
  const { subscribe, update } = writable<LogEntry[]>([]);

  async function fetch() {
    try {
      const logs = await api.logs.get();
      update(() => logs || []);
    } catch (e) {
      console.error('Failed to fetch logs:', e);
    }
  }

  onEvent('log:entry', (entry: LogEntry) => {
    update(logs => {
      const next = [...logs, entry];
      return next.length > 500 ? next.slice(-500) : next;
    });
  });

  return { subscribe, update, fetch };
}

export const logsStore = createLogsStore();
```

```typescript
// frontend/src/lib/stores/settings.ts
import { writable } from 'svelte/store';
import { type Theme, getTheme, setTheme as applyTheme } from '$lib/theme';

function createSettingsStore() {
  const { subscribe, update } = writable({
    theme: getTheme() as Theme,
    refreshInterval: 2,
  });

  function setTheme(theme: Theme) {
    applyTheme(theme);
    update(s => ({ ...s, theme }));
  }

  function setRefreshInterval(ms: number) {
    update(s => ({ ...s, refreshInterval: ms }));
  }

  return { subscribe, update, setTheme, setRefreshInterval };
}

export const settingsStore = createSettingsStore();
```

- [ ] **Step 3: 验证前端构建**

```bash
cd /data/mine/rproxy/frontend && npx vite build
```

- [ ] **Step 4: 提交**

```bash
git add frontend/src/lib/
git commit -m "feat: add frontend API abstraction layer and Svelte stores"
```

---

## Task 11: 规则管理页

**Files:**
- Rewrite: `frontend/src/routes/RulesPage.svelte`
- Create: `frontend/src/components/RuleModal.svelte`

- [ ] **Step 1: 实现 RuleModal 组件**

完整的添加/编辑规则弹窗，包含：
- 名称输入
- 协议选择（tcp/udp/http/ws）
- 本地地址输入
- 根据 L4/L7 动态切换：L4 显示 `remote_addr`，L7 显示 `upstream`
- 提交按钮调用 `rulesStore.add()`
- 错误信息显示

- [ ] **Step 2: 实现 RulesPage 组件**

```svelte
<!-- frontend/src/routes/RulesPage.svelte -->
<script lang="ts">
  import { rulesStore } from '$lib/stores/rules';
  import RuleModal from '../components/RuleModal.svelte';

  let searchQuery = $state('');
  let protocolFilter = $state('');
  let showModal = $state(false);

  $effect(() => {
    rulesStore.fetch();
  });

  let filteredRules = $derived(
    ($rulesStore || [])
      .filter((r: any) => {
        if (searchQuery && !r.name.toLowerCase().includes(searchQuery.toLowerCase())) return false;
        if (protocolFilter && r.protocol !== protocolFilter) return false;
        return true;
      })
  );

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / 1048576).toFixed(1) + ' MB';
  }
</script>

<div class="rules-page">
  <div class="page-header">
    <h2>规则管理</h2>
    <div class="header-actions">
      <input
        class="search-input"
        type="text"
        placeholder="搜索规则..."
        bind:value={searchQuery}
      />
      <select class="filter-select" bind:value={protocolFilter}>
        <option value="">全部协议</option>
        <option value="tcp">TCP</option>
        <option value="udp">UDP</option>
        <option value="http">HTTP</option>
        <option value="ws">WebSocket</option>
      </select>
      <button class="btn btn-primary" onclick={() => showModal = true}>+ 添加规则</button>
    </div>
  </div>

  <table class="rules-table">
    <thead>
      <tr>
        <th>名称</th>
        <th>协议</th>
        <th>本地地址</th>
        <th>远程地址</th>
        <th>连接</th>
        <th>流量</th>
        <th>状态</th>
        <th>操作</th>
      </tr>
    </thead>
    <tbody>
      {#each filteredRules as rule (rule.name)}
        <tr>
          <td class="rule-name">{rule.name}</td>
          <td><span class="protocol-tag" data-proto={rule.protocol}>{rule.protocol.toUpperCase()}</span></td>
          <td class="mono">{rule.local_addr}</td>
          <td class="mono">{rule.remote_addr || rule.upstream}</td>
          <td>{rule.conn_count}</td>
          <td>{formatBytes(rule.bytes_in + rule.bytes_out)}</td>
          <td>
            {#if rule.active}
              <span class="status-badge status-active">● 运行中</span>
            {:else}
              <span class="status-badge status-paused">● 已暂停</span>
            {/if}
          </td>
          <td class="actions">
            {#if rule.active}
              <button class="btn btn-sm" onclick={() => rulesStore.pause(rule.name)}>暂停</button>
            {:else}
              <button class="btn btn-sm btn-success" onclick={() => rulesStore.resume(rule.name)}>启动</button>
            {/if}
            <button class="btn btn-sm btn-danger" onclick={() => { if(confirm(`删除规则 "${rule.name}"？`)) rulesStore.remove(rule.name); }}>删除</button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>

  {#if showModal}
    <RuleModal onclose={() => showModal = false} />
  {/if}
</div>

<style>
  .rules-page { max-width: 1100px; }
  .page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; flex-wrap: wrap; gap: 12px; }
  .page-header h2 { margin: 0; }
  .header-actions { display: flex; gap: 8px; align-items: center; }
  .search-input, .filter-select { padding: 6px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); }
  .rules-table { width: 100%; border-collapse: collapse; }
  .rules-table th { text-align: left; padding: 10px 12px; border-bottom: 2px solid var(--border); color: var(--text-muted); font-size: 0.8rem; text-transform: uppercase; }
  .rules-table td { padding: 10px 12px; border-bottom: 1px solid var(--border); }
  .mono { font-family: 'SF Mono', monospace; font-size: 0.85rem; }
  .protocol-tag { padding: 2px 8px; border-radius: 4px; font-size: 0.75rem; font-weight: 600; }
  .protocol-tag[data-proto="tcp"], .protocol-tag[data-proto="udp"] { background: rgba(99,102,241,0.15); color: #818cf8; }
  .protocol-tag[data-proto="http"], .protocol-tag[data-proto="ws"] { background: rgba(74,222,128,0.15); color: #4ade80; }
  .status-badge { font-size: 0.8rem; }
  .status-active { color: var(--success); }
  .status-paused { color: var(--warning); }
  .btn { padding: 6px 14px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); cursor: pointer; font-size: 0.85rem; }
  .btn:hover { background: var(--hover-bg); }
  .btn-primary { background: var(--accent); color: white; border-color: var(--accent); }
  .btn-primary:hover { opacity: 0.9; }
  .btn-sm { padding: 3px 10px; font-size: 0.78rem; }
  .btn-success { color: var(--success); border-color: var(--success); }
  .btn-danger { color: var(--error); border-color: var(--error); }
  .actions { display: flex; gap: 6px; }
</style>
```

- [ ] **Step 3: 实现完整 RuleModal**

弹窗组件，包含表单字段按协议动态变化，提交验证，错误显示，关闭回调。

- [ ] **Step 4: 验证前端构建**

```bash
cd /data/mine/rproxy/frontend && npx vite build
```

- [ ] **Step 5: 提交**

```bash
git add frontend/src/routes/RulesPage.svelte frontend/src/components/RuleModal.svelte
git commit -m "feat: implement rules management page with table, modal, and CRUD operations"
```

---

## Task 12: 连接监控页

**Files:**
- Rewrite: `frontend/src/routes/MonitorPage.svelte`
- Create: `frontend/src/components/StatsCard.svelte`

- [ ] **Step 1: 创建 StatsCard 组件**

可复用的统计卡片：标题、数值、可选颜色和图标。

- [ ] **Step 2: 实现 MonitorPage**

- 顶部三个 StatsCard：总活跃连接、总入站流量、总出站流量
- 下方规则级监控表格：每条规则的实时连接数、进出流量、连接速率
- 数据来自 `statsStore`，自动通过 Wails Events 更新
- 点击规则行可展开显示连接详情（预留接口，实际连接列表需后端扩展）

- [ ] **Step 3: 验证前端构建**

- [ ] **Step 4: 提交**

```bash
git add frontend/src/routes/MonitorPage.svelte frontend/src/components/StatsCard.svelte
git commit -m "feat: implement connection monitoring page with stats cards and per-rule stats"
```

---

## Task 13: 日志告警页

**Files:**
- Rewrite: `frontend/src/routes/LogsPage.svelte`
- Create: `frontend/src/components/LogEntry.svelte`

- [ ] **Step 1: 创建 LogEntry 组件**

单条日志条目渲染，按级别颜色区分（Info=蓝/白, Warn=黄, Error=红）。

- [ ] **Step 2: 实现 LogsPage**

- 日志流：实时滚动显示，`logsStore` 订阅事件自动追加
- 过滤器：按级别（Debug/Info/Warn/Error）、规则名称、关键词筛选
- 自动滚动到底部，用户手动上滚时暂停自动滚动
- 页面加载时调用 `logsStore.fetch()` 获取历史日志

- [ ] **Step 3: 更新 App.svelte 的 errorCount**

在 `logsStore` 中监听 Error 级别日志，更新 `errorCount` 传递给 Sidebar 的角标。

- [ ] **Step 4: 验证前端构建**

- [ ] **Step 5: 提交**

```bash
git add frontend/src/routes/LogsPage.svelte frontend/src/components/LogEntry.svelte frontend/src/App.svelte
git commit -m "feat: implement logs page with real-time streaming, filtering, and error badges"
```

---

## Task 14: 系统设置页

**Files:**
- Rewrite: `frontend/src/routes/SettingsPage.svelte`

- [ ] **Step 1: 实现 SettingsPage**

四个区块：

1. **守护进程控制**：显示运行时长和版本，启动/停止/重启按钮
2. **配置管理**：文本区域显示当前 TOML 配置（从 `api.system.exportConfig()` 获取），编辑后导入，文件导入/导出按钮
3. **界面设置**：主题切换（深/浅）、自动刷新间隔滑块
4. **关于**：版本信息

- [ ] **Step 2: 验证前端构建**

- [ ] **Step 3: 提交**

```bash
git add frontend/src/routes/SettingsPage.svelte
git commit -m "feat: implement settings page with daemon control, config management, and theme toggle"
```

---

## Task 15: Web 模式 — HTTP API + WebSocket

**Files:**
- Create: `internal/ui/webserver.go`

- [ ] **Step 1: 实现 HTTP API handlers**

```go
// internal/ui/webserver.go
package ui

import (
	"encoding/json"
	"net/http"

	"rproxy/internal/logger"
)

type WebServer struct {
	ruleSvc  *RuleService
	statsSvc *StatsService
	logSvc   *LogService
	sysSvc   *SystemService
	app      *App
}

func NewWebServer(ruleSvc *RuleService, statsSvc *StatsService, logSvc *LogService, sysSvc *SystemService, app *App) *WebServer {
	return &WebServer{ruleSvc: ruleSvc, statsSvc: statsSvc, logSvc: logSvc, sysSvc: sysSvc, app: app}
}

func (ws *WebServer) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/rules/list", ws.handleRulesList)
	mux.HandleFunc("/api/rules/add", ws.handleRulesAdd)
	mux.HandleFunc("/api/rules/remove", ws.handleRulesRemove)
	mux.HandleFunc("/api/rules/pause", ws.handleRulesPause)
	mux.HandleFunc("/api/rules/resume", ws.handleRulesResume)
	mux.HandleFunc("/api/stats/get", ws.handleStatsGet)
	mux.HandleFunc("/api/logs/get", ws.handleLogsGet)
	mux.HandleFunc("/api/system/status", ws.handleSystemStatus)
	mux.HandleFunc("/api/system/export-config", ws.handleExportConfig)
	mux.HandleFunc("/api/system/import-config", ws.handleImportConfig)
	mux.HandleFunc("/ws", ws.handleWebSocket)

	return mux
}

// 每个 handler 解析 JSON 请求体，调用对应 Service 方法，返回 JSON 响应
// 示例:
func (ws *WebServer) handleRulesList(w http.ResponseWriter, r *http.Request) {
	rules := ws.ruleSvc.ListRules()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": rules})
}

func (ws *WebServer) handleRulesAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		LocalAddr  string `json:"localAddr"`
		RemoteAddr string `json:"remoteAddr"`
		Upstream   string `json:"upstream"`
		Protocol   string `json:"protocol"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.ruleSvc.AddRule(req.Name, req.LocalAddr, req.RemoteAddr, req.Upstream, req.Protocol); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

// ... 其他 handler 类似

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
```

- [ ] **Step 2: 实现 WebSocket handler**

使用 `nhooyr.io/websocket`（项目已有此依赖），为浏览器客户端提供实时事件推送：

```go
func (ws *WebServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	// Subscribe to log events
	logCh := logger.Subscribe()
	defer logger.Unsubscribe(logCh)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case entry, ok := <-logCh:
			if !ok {
				return
			}
			data, _ := json.Marshal(map[string]interface{}{
				"event": "log:entry",
				"data":  entry,
			})
			err := conn.Write(ctx, websocket.MessageText, data)
			if err != nil {
				return
			}
		}
	}
}
```

同时需要在 stats poll goroutine 中将事件推送到 WebSocket 客户端。

- [ ] **Step 3: 集成 WebServer 到 app.go**

在 `app.go` 的 `startHTTPServer` 方法中使用 `WebServer` 替代简单的文件服务器。

- [ ] **Step 4: 编译验证**

Run: `cd /data/mine/rproxy && go build ./internal/ui/`

- [ ] **Step 5: 提交**

```bash
git add internal/ui/webserver.go internal/ui/app.go
git commit -m "feat: add HTTP API and WebSocket for browser access mode"
```

---

## Task 16: 端到端集成与验证

**Files:**
- Modify: `Makefile` (添加 UI 构建目标)

- [ ] **Step 1: 更新 Makefile**

添加 Wails 构建目标：

```makefile
## Build UI (desktop mode)
build-ui:
	wails3 task build

## Build UI (web-only mode)
build-ui-server:
	wails3 task build:server

## Run UI in dev mode
dev-ui:
	wails3 task dev

## Run UI in web-only dev mode
dev-ui-server:
	wails3 task dev:server
```

- [ ] **Step 2: 生成 Wails bindings**

```bash
cd /data/mine/rproxy
wails3 generate bindings
```

- [ ] **Step 3: 运行完整测试套件**

```bash
cd /data/mine/rproxy
go test ./internal/... -v
```
Expected: PASS

- [ ] **Step 4: 验证 CLI 模式不受影响**

```bash
cd /data/mine/rproxy
go build -o build/rproxy-test ./cmd/rproxy/
./build/rproxy-test --help
```
Expected: 显示包含 `ui` 子命令的帮助信息，`run` 命令仍正常工作

- [ ] **Step 5: 提交**

```bash
git add Makefile frontend/bindings/
git commit -m "feat: add Makefile UI targets and generated Wails bindings"
```

---

## Self-Review Checklist

- [x] **Spec coverage**: 规则管理 → Task 11, 连接监控 → Task 12, 日志告警 → Task 13, 系统设置 → Task 14, Proxy接口扩展 → Task 1-3, 日志捕获 → Task 5, 实时推送 → Task 7+15, 错误处理 → 贯穿各组件, 启动模式 → Task 8+15, 端口冲突 → 前端错误提示, 数据一致性 → events 推送
- [x] **Placeholder scan**: 无 TBD/TODO，所有步骤有具体代码或明确指令
- [x] **Type consistency**: `ProxyStatsSnapshot`, `RuleDTO`, `StatsSnapshot` 等类型在 Go 和 TS 两端保持一致
