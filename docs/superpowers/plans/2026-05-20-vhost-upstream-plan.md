# Vhost & Upstream 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 rproxy 新增 L7 HTTP/WS 反向代理，支持本地明文端口到远程 HTTPS/WSS 的转发，简化 L4 配置。

**Architecture:** 在现有 Rule 统一配置基础上，通过 `protocol` 字段区分 L4（tcp/udp）和 L7（http/ws）。L4 继续用 `remote_addr`，L7 新增 `upstream` 字段。HTTP 引擎基于 `net/http/httputil.ReverseProxy`，WS 引擎基于 `nhooyr.io/websocket`。TCP 引擎删除 Mode 和 Host 重写逻辑。

**Tech Stack:** Go 1.26, `net/http/httputil.ReverseProxy`, `nhooyr.io/websocket`, `BurntSushi/toml`, `spf13/cobra`

---

## File Structure

| File | Action | Responsibility |
|------|--------|----------------|
| `internal/config/config.go` | Modify | Rule 结构体新增 Upstream 字段，Validate/DetectMode 重写 |
| `internal/config/config_test.go` | Modify | 新增 upstream、http、ws 相关测试用例 |
| `internal/proxy/tcp.go` | Modify | 删除 Mode 字段、looksLikeHTTP、rewriteHTTPHost 等逻辑 |
| `internal/proxy/tcp_test.go` | Modify | 删除 domain/vhost 测试，移除 Mode 引用 |
| `internal/proxy/http.go` | Create | HTTPProxy 引擎：基于 ReverseProxy |
| `internal/proxy/http_test.go` | Create | HTTPProxy 集成测试 |
| `internal/proxy/ws.go` | Create | WSProxy 引擎：基于 nhooyr.io/websocket |
| `internal/proxy/ws_test.go` | Create | WSProxy 集成测试 |
| `internal/daemon/daemon.go` | Modify | addRule 支持 http/ws，RuleDTO 新增 Upstream |
| `internal/daemon/ipc.go` | Modify | IPCMessage/IPCClient 新增 Upstream 字段 |
| `cmd/rproxy/main.go` | Modify | add 命令新增 --upstream，list/status 展示 upstream |
| `config.example.toml` | Modify | 新增 http/ws 示例，移除 mode |
| `go.mod` / `go.sum` | Modify | 新增 nhooyr.io/websocket 依赖 |

---

### Task 1: 更新 Config — Rule 结构体和验证逻辑

**Files:**
- Modify: `internal/config/config.go`

- [ ] **Step 1: 更新 Rule 结构体**

在 `Rule` 结构体中新增 `Upstream` 字段：

```go
type Rule struct {
	Name       string   `toml:"name"`
	LocalAddr  string   `toml:"local_addr"`
	RemoteAddr string   `toml:"remote_addr"`
	Upstream   string   `toml:"upstream"`
	Protocol   string   `toml:"protocol"`
	Mode       string   `toml:"mode"`
	Plugins    []string `toml:"plugins"`
}
```

- [ ] **Step 2: 重写 Validate 方法**

```go
func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(r.LocalAddr) == "" {
		return fmt.Errorf("local_addr is required")
	}
	switch r.Protocol {
	case "tcp", "udp":
		if strings.TrimSpace(r.RemoteAddr) == "" {
			return fmt.Errorf("remote_addr is required for %s protocol", r.Protocol)
		}
		if strings.TrimSpace(r.Upstream) != "" {
			return fmt.Errorf("upstream is not allowed for %s protocol, use remote_addr", r.Protocol)
		}
	case "http":
		if strings.TrimSpace(r.Upstream) == "" {
			return fmt.Errorf("upstream is required for http protocol")
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return fmt.Errorf("remote_addr is not allowed for http protocol, use upstream")
		}
		u, err := url.Parse(r.Upstream)
		if err != nil {
			return fmt.Errorf("invalid upstream URL: %w", err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("http protocol requires http:// or https:// upstream, got %q", u.Scheme)
		}
		if u.Host == "" {
			return fmt.Errorf("upstream URL must have a host")
		}
	case "ws":
		if strings.TrimSpace(r.Upstream) == "" {
			return fmt.Errorf("upstream is required for ws protocol")
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return fmt.Errorf("remote_addr is not allowed for ws protocol, use upstream")
		}
		u, err := url.Parse(r.Upstream)
		if err != nil {
			return fmt.Errorf("invalid upstream URL: %w", err)
		}
		if u.Scheme != "ws" && u.Scheme != "wss" {
			return fmt.Errorf("ws protocol requires ws:// or wss:// upstream, got %q", u.Scheme)
		}
		if u.Host == "" {
			return fmt.Errorf("upstream URL must have a host")
		}
	default:
		return fmt.Errorf("protocol must be tcp, udp, http, or ws, got %q", r.Protocol)
	}
	return nil
}
```

需要新增 import `"net/url"`。

- [ ] **Step 3: 更新 DetectMode 方法**

L7 协议不需要 mode，DetectMode 仅对 L4 协议生效。同时处理向后兼容——如果用户配置了 mode，输出 warn 日志：

```go
func (r *Rule) DetectMode() {
	if r.Mode != "" {
		log.Printf("WARN: rule %q: mode field is deprecated and ignored", r.Name)
	}
}
```

需要新增 import `"log"`。

- [ ] **Step 4: 删除 Host 方法**

`Host()` 方法仅被 TCP domain 模式的 Host 重写使用，删除 mode 后不再需要。直接删除该方法。

- [ ] **Step 5: 更新 Parse 函数**

Parse 中的 `r.DetectMode()` 调用保留（向后兼容 warn），验证逻辑已经包含在 Validate 中。

- [ ] **Step 6: 运行测试确认当前测试预期失败**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -v`
Expected: 编译错误或测试失败（因为结构体和方法签名变更）

- [ ] **Step 7: Commit**

```bash
git add internal/config/config.go
git commit -m "feat(config): add upstream field, rewrite validate for http/ws protocols"
```

---

### Task 2: 更新 Config 测试

**Files:**
- Modify: `internal/config/config_test.go`

- [ ] **Step 1: 更新 TestParseValidConfig**

替换为包含新协议的测试数据：

```go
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
		local_addr = "127.0.0.1:9090"
		upstream = "https://google.com"
		protocol = "http"

		[[rules]]
		name = "ws-rule"
		local_addr = "127.0.0.1:9091"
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

	if len(cfg.Rules) != 5 {
		t.Fatalf("got %d rules, want 5", len(cfg.Rules))
	}

	tcpRule := cfg.Rules[0]
	if tcpRule.Name != "tcp-rule" {
		t.Errorf("rule[0].Name = %q", tcpRule.Name)
	}
	if tcpRule.Protocol != "tcp" {
		t.Errorf("rule[0].Protocol = %q, want tcp", tcpRule.Protocol)
	}

	httpRule := cfg.Rules[3]
	if httpRule.Name != "http-rule" {
		t.Errorf("rule[3].Name = %q", httpRule.Name)
	}
	if httpRule.Upstream != "https://google.com" {
		t.Errorf("rule[3].Upstream = %q, want https://google.com", httpRule.Upstream)
	}
	if httpRule.Protocol != "http" {
		t.Errorf("rule[3].Protocol = %q, want http", httpRule.Protocol)
	}

	wsRule := cfg.Rules[4]
	if wsRule.Name != "ws-rule" {
		t.Errorf("rule[4].Name = %q", wsRule.Name)
	}
	if wsRule.Upstream != "wss://echo.example.com/ws" {
		t.Errorf("rule[4].Upstream = %q", wsRule.Upstream)
	}
	if wsRule.Protocol != "ws" {
		t.Errorf("rule[4].Protocol = %q, want ws", wsRule.Protocol)
	}
}
```

- [ ] **Step 2: 删除 TestModeAutoDetection**

该测试不再适用——mode 字段已废弃。删除整个函数。

- [ ] **Step 3: 更新 TestRuleValidate**

```go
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
				LocalAddr: "127.0.0.1:8080",
				Upstream:  "https://google.com",
				Protocol:  "http",
			},
			wantErr: false,
		},
		{
			name: "valid ws",
			rule: Rule{
				Name:      "r3",
				LocalAddr: "127.0.0.1:9090",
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
				Name:      "r1",
				LocalAddr: "127.0.0.1:8080",
				Protocol:  "tcp",
			},
			wantErr: true,
		},
		{
			name: "tcp with upstream not allowed",
			rule: Rule{
				Name:       "r1",
				LocalAddr:  "127.0.0.1:8080",
				RemoteAddr: "1.2.3.4:80",
				Upstream:   "https://google.com",
				Protocol:   "tcp",
			},
			wantErr: true,
		},
		{
			name: "http missing upstream",
			rule: Rule{
				Name:      "r1",
				LocalAddr: "127.0.0.1:8080",
				Protocol:  "http",
			},
			wantErr: true,
		},
		{
			name: "http with remote_addr not allowed",
			rule: Rule{
				Name:       "r1",
				LocalAddr:  "127.0.0.1:8080",
				Upstream:   "https://google.com",
				RemoteAddr: "1.2.3.4:80",
				Protocol:   "http",
			},
			wantErr: true,
		},
		{
			name: "http wrong scheme",
			rule: Rule{
				Name:      "r1",
				LocalAddr: "127.0.0.1:8080",
				Upstream:  "wss://google.com",
				Protocol:  "http",
			},
			wantErr: true,
		},
		{
			name: "ws wrong scheme",
			rule: Rule{
				Name:      "r1",
				LocalAddr: "127.0.0.1:9090",
				Upstream:  "https://echo.example.com/ws",
				Protocol:  "ws",
			},
			wantErr: true,
		},
		{
			name: "invalid protocol",
			rule: Rule{
				Name:       "r1",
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
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/config_test.go
git commit -m "test(config): update tests for upstream/http/ws validation"
```

---

### Task 3: 简化 TCP Proxy — 删除 Mode 和 Host 重写

**Files:**
- Modify: `internal/proxy/tcp.go`

- [ ] **Step 1: 删除 Mode 字段和 Host 重写逻辑**

重写 `TCPProxy` 结构体和 `handleConn`：

```go
package proxy

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"

	"rproxy/internal/plugin"
)

type TCPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	listener  net.Listener
	connCount atomic.Int64
	wg        sync.WaitGroup
}

func (p *TCPProxy) ConnCount() int64 {
	return p.connCount.Load()
}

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

	p.connCount.Add(1)
	defer p.connCount.Add(-1)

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
		n, err := io.Copy(upstream, local)
		if err != nil && err != io.EOF {
			log.Printf("[%s] copy local->upstream: %v (bytes=%d)", p.Name, err, n)
		}
	}()

	go func() {
		defer wg.Done()
		defer cancel()
		n, err := io.Copy(local, upstream)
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

删除以下内容：
- `Mode` 字段
- `bufio`、`bytes`、`strings` 导入
- `looksLikeHTTP` 函数
- `httpMethods` 变量
- `rewriteHTTPHost` 函数
- `readLine` 函数
- `hasPrefixFold` 函数
- `hasSuffix` 函数
- `handleConn` 中 domain 模式的 peek/rewrite 分支和 `goto copyBidirectional`

- [ ] **Step 2: 更新 TCP 测试 — 删除 Mode 引用和 vhost 测试**

重写 `internal/proxy/tcp_test.go`：

```go
package proxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestTCPProxy(t *testing.T) {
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
		Name:       "test-tcp",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
	}
	go tcpProxy.Serve(ctx, local)

	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	msg := "hello rproxy"
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatal(err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	if string(buf[:n]) != msg {
		t.Errorf("got %q, want %q", string(buf[:n]), msg)
	}
}

func TestTCPProxyMultipleConnections(t *testing.T) {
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
		Name:       "test-tcp-multi",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
	}
	go tcpProxy.Serve(ctx, local)

	done := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func() {
			conn, err := net.Dial("tcp", local.Addr().String())
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()

			msg := "ping"
			conn.Write([]byte(msg))
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 1024)
			n, err := conn.Read(buf)
			if err != nil {
				done <- err
				return
			}
			if string(buf[:n]) != msg {
				done <- fmt.Errorf("data mismatch: got %q, want %q", string(buf[:n]), msg)
				return
			}
			done <- nil
		}()
	}
	for i := 0; i < 5; i++ {
		if err := <-done; err != nil {
			t.Errorf("connection %d: %v", i, err)
		}
	}
}

func TestTCPProxyUpstreamRefused(t *testing.T) {
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		Name:       "test-tcp-refused",
		LocalAddr:  local.Addr().String(),
		RemoteAddr: "127.0.0.1:19999",
	}
	go tcpProxy.Serve(ctx, local)

	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, err = conn.Write([]byte("data"))
	if err != nil {
		return
	}
	buf := make([]byte, 1024)
	_, err = conn.Read(buf)
	if err == nil {
		t.Log("unexpected: got data from refused upstream")
	}
}
```

- [ ] **Step 3: 运行测试确认通过**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestTCP -v`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add internal/proxy/tcp.go internal/proxy/tcp_test.go
git commit -m "refactor(tcp): remove Mode field and Host header rewrite logic"
```

---

### Task 4: 添加 websocket 依赖

**Files:**
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: 安装 nhooyr.io/websocket**

Run: `cd /data/mine/rproxy && go get nhooyr.io/websocket@latest`

- [ ] **Step 2: 验证依赖安装**

Run: `cd /data/mine/rproxy && go mod tidy`

- [ ] **Step 3: Commit**

```bash
git add go.mod go.sum
git commit -m "deps: add nhooyr.io/websocket for WS proxy support"
```

---

### Task 5: 创建 HTTP Proxy 引擎

**Files:**
- Create: `internal/proxy/http.go`

- [ ] **Step 1: 编写 HTTPProxy 实现**

```go
package proxy

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

type HTTPProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain

	server    *http.Server
	connCount atomic.Int64
	wg        sync.WaitGroup
}

func (p *HTTPProxy) ConnCount() int64 {
	return p.connCount.Load()
}

func (p *HTTPProxy) Serve(ctx context.Context, listener net.Listener) error {
	target, err := url.Parse(p.Upstream)
	if err != nil {
		return err
	}

	rp := httputil.NewSingleHostReverseProxy(target)
	rp.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host
		if target.Path != "" && target.Path != "/" {
			req.URL.Path = singleJoiningSlash(target.Path, req.URL.Path)
			req.URL.RawPath = singleJoiningSlash(target.RawPath, req.URL.RawPath)
		}
		if _, ok := req.Header["User-Agent"]; !ok {
			req.Header.Set("User-Agent", "")
		}
	}

	rp.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.connCount.Add(1)
		defer p.connCount.Add(-1)
		rp.ServeHTTP(w, r)
	})

	p.server = &http.Server{Handler: handler}

	go func() {
		<-ctx.Done()
		p.server.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	log.Printf("[%s] HTTP proxy started: %s -> %s", p.Name, p.LocalAddr, p.Upstream)
	if err := p.server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *HTTPProxy) Close() error {
	if p.server != nil {
		err := p.server.Close()
		p.wg.Wait()
		return err
	}
	return nil
}

func singleJoiningSlash(a, b string) string {
	aSlash := strings.HasSuffix(a, "/")
	bSlash := strings.HasPrefix(b, "/")
	switch {
	case aSlash && bSlash:
		return a + b[1:]
	case !aSlash && !bSlash:
		if a == "" {
			return b
		}
		return a + "/" + b
	}
	return a + b
}
```

注意：需要 `import "rproxy/internal/plugin"`，但 HTTPProxy 暂时不使用 Plugins 字段（保留为未来扩展）。

- [ ] **Step 2: 编译确认**

Run: `cd /data/mine/rproxy && go build ./internal/proxy/`
Expected: 编译成功

- [ ] **Step 3: Commit**

```bash
git add internal/proxy/http.go
git commit -m "feat(proxy): add HTTPProxy engine based on httputil.ReverseProxy"
```

---

### Task 6: 创建 HTTP Proxy 测试

**Files:**
- Create: `internal/proxy/http_test.go`

- [ ] **Step 1: 编写 HTTPProxy 测试**

```go
package proxy

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPProxy(t *testing.T) {
	// Upstream HTTPS server (using httptest for TLS)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com" {
			t.Errorf("request Host = %q, want example.com", r.Host)
		}
		if r.URL.Path != "/test" {
			t.Errorf("request Path = %q, want /test", r.URL.Path)
		}
		w.Write([]byte("hello from upstream"))
	}))
	defer upstream.Close()

	// rproxy listener
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy := &HTTPProxy{
		Name:      "test-http",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream.URL,
	}
	go proxy.Serve(ctx, local)

	// Wait for proxy to start
	time.Sleep(50 * time.Millisecond)

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/test")
	if err != nil {
		t.Fatalf("GET error: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello from upstream" {
		t.Errorf("body = %q, want %q", string(body), "hello from upstream")
	}
}

func TestHTTPProxyHostHeader(t *testing.T) {
	var receivedHost string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHost = r.Host
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	upstreamURL := upstream.URL
	// Extract host from upstream URL
	u := strings.TrimPrefix(upstreamURL, "https://")

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy := &HTTPProxy{
		Name:      "test-http-host",
		LocalAddr: local.Addr().String(),
		Upstream:  upstreamURL,
	}
	go proxy.Serve(ctx, local)

	time.Sleep(50 * time.Millisecond)

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/")
	if err != nil {
		t.Fatalf("GET error: %v", err)
	}
	defer resp.Body.Close()

	// Host header should be the upstream host, not the local proxy address
	if receivedHost != u {
		t.Errorf("Host header = %q, want %q", receivedHost, u)
	}
}

func TestHTTPProxyWithPathPrefix(t *testing.T) {
	var receivedPath string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy := &HTTPProxy{
		Name:      "test-http-path",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream.URL + "/api",
	}
	go proxy.Serve(ctx, local)

	time.Sleep(50 * time.Millisecond)

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/users")
	if err != nil {
		t.Fatalf("GET error: %v", err)
	}
	defer resp.Body.Close()

	if receivedPath != "/api/users" {
		t.Errorf("path = %q, want /api/users", receivedPath)
	}
}
```

- [ ] **Step 2: 运行测试确认通过**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestHTTP -v`
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add internal/proxy/http_test.go
git commit -m "test(proxy): add HTTPProxy integration tests"
```

---

### Task 7: 创建 WS Proxy 引擎

**Files:**
- Create: `internal/proxy/ws.go`

- [ ] **Step 1: 编写 WSProxy 实现**

```go
package proxy

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"nhooyr.io/websocket"

	"rproxy/internal/plugin"
)

type WSProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain

	server    *http.Server
	connCount atomic.Int64
	wg        sync.WaitGroup
}

func (p *WSProxy) ConnCount() int64 {
	return p.connCount.Load()
}

func (p *WSProxy) Serve(ctx context.Context, listener net.Listener) error {
	upstreamURL, err := url.Parse(p.Upstream)
	if err != nil {
		return err
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.connCount.Add(1)
		defer p.connCount.Add(-1)

		p.wg.Add(1)
		defer p.wg.Done()

		// Accept client WS connection
		clientConn, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Printf("[%s] ws accept: %v", p.Name, err)
			return
		}
		defer clientConn.CloseNow()

		// Build upstream URL with client path
		targetURL := buildWSUpstreamURL(upstreamURL, r.URL)

		// Dial upstream WS connection
		upstreamConn, err := websocket.Dial(ctx, targetURL, nil)
		if err != nil {
			log.Printf("[%s] ws dial %s: %v", p.Name, targetURL, err)
			return
		}
		defer upstreamConn.CloseNow()

		// Bidirectional proxy
		err = websocket.Proxy(ctx, upstreamConn, clientConn)
		if err != nil {
			log.Printf("[%s] ws proxy: %v", p.Name, err)
		}
	})

	p.server = &http.Server{Handler: handler}

	go func() {
		<-ctx.Done()
		p.server.Close()
	}()

	p.wg.Add(1)
	defer p.wg.Done()

	log.Printf("[%s] WS proxy started: %s -> %s", p.Name, p.LocalAddr, p.Upstream)
	if err := p.server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (p *WSProxy) Close() error {
	if p.server != nil {
		err := p.server.Close()
		p.wg.Wait()
		return err
	}
	return nil
}

func buildWSUpstreamURL(upstream *url.URL, clientURL *url.URL) string {
	var buf strings.Builder
	buf.WriteString(upstream.Scheme)
	buf.WriteString("://")
	buf.WriteString(upstream.Host)
	if upstream.Path != "" && upstream.Path != "/" {
		buf.WriteString(singleJoiningSlash(upstream.Path, clientURL.Path))
	} else {
		buf.WriteString(clientURL.Path)
	}
	if clientURL.RawQuery != "" {
		buf.WriteByte('?')
		buf.WriteString(clientURL.RawQuery)
	}
	return buf.String()
}
```

- [ ] **Step 2: 编译确认**

Run: `cd /data/mine/rproxy && go build ./internal/proxy/`
Expected: 编译成功

- [ ] **Step 3: Commit**

```bash
git add internal/proxy/ws.go
git commit -m "feat(proxy): add WSProxy engine based on nhooyr.io/websocket"
```

---

### Task 8: 创建 WS Proxy 测试

**Files:**
- Create: `internal/proxy/ws_test.go`

- [ ] **Step 1: 编写 WSProxy 测试**

```go
package proxy

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

func TestWSProxy(t *testing.T) {
	// Upstream WS server
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Logf("upstream accept: %v", err)
			return
		}
		defer conn.CloseNow()

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		// Echo messages
		for {
			var msg interface{}
			err := wsjson.Read(ctx, conn, &msg)
			if err != nil {
				return
			}
			err = wsjson.Write(ctx, conn, msg)
			if err != nil {
				return
			}
		}
	}))
	defer upstream.Close()

	// Convert http:// to ws://
	wsUpstream := "ws" + strings.TrimPrefix(upstream.URL, "http")

	// rproxy listener
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy := &WSProxy{
		Name:      "test-ws",
		LocalAddr: local.Addr().String(),
		Upstream:  wsUpstream,
	}
	go proxy.Serve(ctx, local)

	time.Sleep(50 * time.Millisecond)

	// Connect client
	clientCtx, clientCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer clientCancel()

	conn, _, err := websocket.Dial(clientCtx, "ws://"+local.Addr().String()+"/", nil)
	if err != nil {
		t.Fatalf("client dial: %v", err)
	}
	defer conn.CloseNow()

	// Send and receive
	err = wsjson.Write(clientCtx, conn, "hello ws")
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	var msg string
	err = wsjson.Read(clientCtx, conn, &msg)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if msg != "hello ws" {
		t.Errorf("got %q, want %q", msg, "hello ws")
	}
}

func TestWSProxyWithPath(t *testing.T) {
	var receivedPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		conn.CloseNow()
	}))
	defer upstream.Close()

	wsUpstream := "ws" + strings.TrimPrefix(upstream.URL, "http") + "/ws"

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy := &WSProxy{
		Name:      "test-ws-path",
		LocalAddr: local.Addr().String(),
		Upstream:  wsUpstream,
	}
	go proxy.Serve(ctx, local)

	time.Sleep(50 * time.Millisecond)

	clientCtx, clientCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer clientCancel()

	_, _, err = websocket.Dial(clientCtx, "ws://"+local.Addr().String()+"/chat", nil)
	if err != nil {
		// Connection may close quickly, that's OK — we just want to check path
	}

	if receivedPath != "/ws/chat" {
		t.Errorf("path = %q, want /ws/chat", receivedPath)
	}
}
```

- [ ] **Step 2: 运行测试确认通过**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestWS -v`
Expected: PASS

- [ ] **Step 3: Commit**

```bash
git add internal/proxy/ws_test.go
git commit -m "test(proxy): add WSProxy integration tests"
```

---

### Task 9: 更新 Daemon — 支持 http/ws 协议

**Files:**
- Modify: `internal/daemon/daemon.go`

- [ ] **Step 1: 更新 addRule 方法**

在 `addRule` 的 switch 中新增 `http` 和 `ws` 分支，替换现有的 `Mode` 引用：

```go
func (d *Daemon) addRule(rule config.Rule) error {
	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	if _, exists := d.rules[rule.Name]; exists {
		return fmt.Errorf("rule %q already exists", rule.Name)
	}

	var listener any
	var pxy interface {
		Close() error
		ConnCount() int64
	}

	switch rule.Protocol {
	case "tcp":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		tcpProxy := &proxy.TCPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
		}
		pxy = tcpProxy
		go func() {
			if err := tcpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] tcp proxy exited: %v", rule.Name, err)
			}
		}()

	case "udp":
		addr, err := net.ResolveUDPAddr("udp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", rule.LocalAddr, err)
		}
		l, err := net.ListenUDP("udp", addr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		udpProxy := &proxy.UDPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
		}
		pxy = udpProxy
		go func() {
			if err := udpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] udp proxy exited: %v", rule.Name, err)
			}
		}()

	case "http":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		httpProxy := &proxy.HTTPProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
		}
		pxy = httpProxy
		go func() {
			if err := httpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] http proxy exited: %v", rule.Name, err)
			}
		}()

	case "ws":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		wsProxy := &proxy.WSProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
		}
		pxy = wsProxy
		go func() {
			if err := wsProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] ws proxy exited: %v", rule.Name, err)
			}
		}()
	}

	dest := rule.RemoteAddr
	if dest == "" {
		dest = rule.Upstream
	}
	d.rules[rule.Name] = &RuleInfo{
		Rule:     rule,
		Listener: listener,
		Proxy:    pxy,
	}
	log.Printf("[%s] rule added: %s -> %s (%s)", rule.Name, rule.LocalAddr, dest, rule.Protocol)
	return nil
}
```

- [ ] **Step 2: 更新 RuleDTO 和 ListRuleDTOs**

```go
type RuleDTO struct {
	Name       string `json:"name"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol"`
	ConnCount  int64  `json:"conn_count"`
}

func (d *Daemon) ListRuleDTOs() []RuleDTO {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	var result []RuleDTO
	for _, info := range d.rules {
		result = append(result, RuleDTO{
			Name:       info.Rule.Name,
			LocalAddr:  info.Rule.LocalAddr,
			RemoteAddr: info.Rule.RemoteAddr,
			Upstream:   info.Rule.Upstream,
			Protocol:   info.Rule.Protocol,
			ConnCount:  info.Proxy.ConnCount(),
		})
	}
	return result
}
```

- [ ] **Step 3: 运行编译确认**

Run: `cd /data/mine/rproxy && go build ./...`
Expected: 编译成功

- [ ] **Step 4: Commit**

```bash
git add internal/daemon/daemon.go
git commit -m "feat(daemon): support http/ws protocols, update RuleDTO with upstream"
```

---

### Task 10: 更新 IPC — 新增 Upstream 字段

**Files:**
- Modify: `internal/daemon/ipc.go`

- [ ] **Step 1: 更新 IPCMessage 结构体**

```go
type IPCMessage struct {
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	LocalAddr  string `json:"local_addr,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	Mode       string `json:"mode,omitempty"`
}
```

- [ ] **Step 2: 更新 IPCClient.AddRule**

```go
func (c *IPCClient) AddRule(rule config.Rule) error {
	resp, err := c.Send(IPCMessage{
		Type:       "add",
		Name:       rule.Name,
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

- [ ] **Step 3: 更新 IPCServer.handleConn 的 add 处理**

```go
case "add":
	rule := config.Rule{
		Name:       msg.Name,
		LocalAddr:  msg.LocalAddr,
		RemoteAddr: msg.RemoteAddr,
		Upstream:   msg.Upstream,
		Protocol:   msg.Protocol,
	}
	if err := s.daemon.AddRule(rule); err != nil {
		s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
	} else {
		s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule added"})
	}
```

- [ ] **Step 4: 运行编译确认**

Run: `cd /data/mine/rproxy && go build ./...`
Expected: 编译成功

- [ ] **Step 5: Commit**

```bash
git add internal/daemon/ipc.go
git commit -m "feat(ipc): add upstream field to IPCMessage and AddRule"
```

---

### Task 11: 更新 CLI — 支持 http/ws/upstream

**Files:**
- Modify: `cmd/rproxy/main.go`

- [ ] **Step 1: 更新 add 命令**

替换 `addCmd` 的 `RunE` 和 `init` 函数中的 flags：

```go
var addCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		local, _ := cmd.Flags().GetString("local")
		remote, _ := cmd.Flags().GetString("remote")
		upstream, _ := cmd.Flags().GetString("upstream")
		proto, _ := cmd.Flags().GetString("proto")

		client := daemon.NewIPCClient(getControlAddr())
		return client.AddRule(config.Rule{
			Name:       args[0],
			LocalAddr:  local,
			RemoteAddr: remote,
			Upstream:   upstream,
			Protocol:   proto,
		})
	},
}
```

更新 `init()` 中的 flags：

```go
addCmd.Flags().String("local", "", "Local listen address (required)")
addCmd.Flags().String("remote", "", "Remote target address (for tcp/udp)")
addCmd.Flags().String("upstream", "", "Upstream URL (for http/ws, e.g. https://google.com)")
addCmd.Flags().String("proto", "tcp", "Protocol: tcp, udp, http, ws")
addCmd.MarkFlagRequired("local")
```

注意：`--remote` 不再标记为 required，因为 http/ws 用 `--upstream`。`--mode` 标志删除。

- [ ] **Step 2: 更新 list 命令的输出格式**

```go
var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all forwarding rules",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		rules, err := client.ListRules()
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			fmt.Println("No rules configured")
			return nil
		}
		for _, r := range rules {
			dest := r.RemoteAddr
			if dest == "" {
				dest = r.Upstream
			}
			fmt.Printf("%-20s %-24s -> %-32s %s\n",
				r.Name, r.LocalAddr, dest, r.Protocol)
		}
		return nil
	},
}
```

- [ ] **Step 3: 更新 status 命令的输出格式**

```go
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show daemon status",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		status, err := client.Status()
		if err != nil {
			return err
		}
		fmt.Printf("Uptime:      %s\n", status.Uptime)
		fmt.Printf("Rules:       %d\n", status.RuleCount)
		fmt.Printf("Connections: %d\n", status.Connections)
		if len(status.Rules) > 0 {
			fmt.Println("\nActive rules:")
			for _, r := range status.Rules {
				dest := r.RemoteAddr
				if dest == "" {
					dest = r.Upstream
				}
				fmt.Printf("  %-20s %-24s -> %-32s %s conns=%d\n",
					r.Name, r.LocalAddr, dest, r.Protocol, r.ConnCount)
			}
		}
		return nil
	},
}
```

- [ ] **Step 4: 更新 rootCmd 描述**

```go
var rootCmd = &cobra.Command{
	Use:               "rproxy",
	Short:             "A reverse proxy tool for TCP, UDP, HTTP, and WebSocket forwarding",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}
```

- [ ] **Step 5: 运行编译确认**

Run: `cd /data/mine/rproxy && go build ./...`
Expected: 编译成功

- [ ] **Step 6: Commit**

```bash
git add cmd/rproxy/main.go
git commit -m "feat(cli): add --upstream flag, support http/ws protocols"
```

---

### Task 12: 更新配置示例文件

**Files:**
- Modify: `config.example.toml`

- [ ] **Step 1: 重写配置示例**

```toml
[server]
control_addr = "0.0.0.0:9527"
pid_file = "/tmp/rproxy.pid"

# L4 TCP transparent forwarding (domain auto-resolved)
[[rules]]
name = "ssh-proxy"
local_addr = "0.0.0.0:2222"
remote_addr = "192.168.1.100:22"
protocol = "tcp"

[[rules]]
name = "domain-tcp"
local_addr = "0.0.0.0:8081"
remote_addr = "example.com:443"
protocol = "tcp"

# L4 UDP
[[rules]]
name = "dns-forward"
local_addr = "0.0.0.0:5353"
remote_addr = "8.8.8.8:53"
protocol = "udp"

# L7 HTTP reverse proxy (local plaintext -> remote HTTPS)
[[rules]]
name = "google-proxy"
local_addr = "0.0.0.0:8080"
upstream = "https://google.com"
protocol = "http"

# L7 WebSocket reverse proxy (local WS -> remote WSS)
[[rules]]
name = "ws-proxy"
local_addr = "0.0.0.0:9090"
upstream = "wss://echo.example.com/ws"
protocol = "ws"
```

- [ ] **Step 2: Commit**

```bash
git add config.example.toml
git commit -m "docs: update config example with http/ws upstream support"
```

---

### Task 13: 全量测试和构建验证

**Files:**
- None

- [ ] **Step 1: 运行全量测试**

Run: `cd /data/mine/rproxy && go test -count=1 -v ./...`
Expected: ALL PASS

- [ ] **Step 2: 运行构建**

Run: `cd /data/mine/rproxy && go build -o /dev/null ./cmd/rproxy/`
Expected: 构建成功

- [ ] **Step 3: 如果有测试失败，修复后重新运行**

- [ ] **Step 4: Final commit (if any fixes)**

```bash
git add -A
git commit -m "fix: resolve test failures from vhost/upstream integration"
```

---

### Task 14: 交叉构建验证

**Files:**
- None

- [ ] **Step 1: 运行 Makefile 构建**

Run: `cd /data/mine/rproxy && make build`
Expected: 所有平台构建成功

- [ ] **Step 2: 验证二进制文件**

Run: `ls -la /data/mine/rproxy/build/`
Expected: 6 个二进制文件均存在且大小合理
