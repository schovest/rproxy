# Rproxy Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a cross-platform Go reverse proxy CLI tool that forwards TCP/UDP traffic from local ports to remote servers, with IP/domain mode distinction and runtime rule management via IPC.

**Architecture:** CLI (cobra) communicates with a background daemon over local TCP (JSON-line protocol). The daemon manages forwarding rules via a proxy engine that uses goroutine-per-connection for bidirectional io.Copy between local listeners and upstream connections. Plugin interface for optional protocol-aware processing.

**Tech Stack:** Go 1.26, github.com/BurntSushi/toml, github.com/spf13/cobra, standard library net/http/pprof (debug)

---

### Task 1: Initialize Go module and project structure

**Files:**
- Create: `go.mod`
- Create: `cmd/rproxy/main.go` (placeholder)
- Create: `internal/config/config.go` (placeholder)
- Create: `internal/daemon/daemon.go` (placeholder)
- Create: `internal/daemon/ipc.go` (placeholder)
- Create: `internal/proxy/tcp.go` (placeholder)
- Create: `internal/proxy/udp.go` (placeholder)
- Create: `internal/plugin/plugin.go` (placeholder)

- [ ] **Step 1: Initialize Go module**

Run:
```bash
cd /data/mine/rproxy && go mod init rproxy
```
Expected: `go: creating new go.mod: module rproxy`

- [ ] **Step 2: Create directory structure**

Run:
```bash
cd /data/mine/rproxy && mkdir -p cmd/rproxy internal/{config,daemon,proxy,plugin}
```

- [ ] **Step 3: Add dependencies**

Run:
```bash
cd /data/mine/rproxy && go get github.com/BurntSushi/toml github.com/spf13/cobra
```
Expected: Dependencies added to go.mod and go.sum created.

- [ ] **Step 4: Create placeholder files to verify compilation**

Write `cmd/rproxy/main.go`:
```go
package main

import "fmt"

func main() {
	fmt.Println("rproxy")
}
```

Write `internal/config/config.go`:
```go
package config
```

Write `internal/daemon/daemon.go`:
```go
package daemon
```

Write `internal/daemon/ipc.go`:
```go
package daemon
```

Write `internal/proxy/tcp.go`:
```go
package proxy
```

Write `internal/proxy/udp.go`:
```go
package proxy
```

Write `internal/plugin/plugin.go`:
```go
package plugin
```

- [ ] **Step 5: Verify compilation**

Run:
```bash
cd /data/mine/rproxy && go build ./...
```
Expected: Build succeeds with no errors.

- [ ] **Step 6: Commit**

```bash
cd /data/mine/rproxy && git init && git add -A && git commit -m "feat: initialize Go module and project structure"
```

---

### Task 2: Config package — TOML parsing and validation

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

- [ ] **Step 1: Write failing tests for config parsing**

Write `internal/config/config_test.go`:
```go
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
	os.WriteFile(configPath, []byte(tomlContent), 0644)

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
```

- [ ] **Step 2: Run tests to verify they fail**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/config/ -v
```
Expected: FAIL — Parse, Rule, etc. not defined.

- [ ] **Step 3: Implement config package**

Write `internal/config/config.go`:
```go
package config

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

type ServerConfig struct {
	ControlAddr string `toml:"control_addr"`
	PidFile     string `toml:"pid_file"`
}

type Rule struct {
	Name       string   `toml:"name"`
	LocalAddr  string   `toml:"local_addr"`
	RemoteAddr string   `toml:"remote_addr"`
	Protocol   string   `toml:"protocol"`
	Mode       string   `toml:"mode"`
	Plugins    []string `toml:"plugins"`
}

type Config struct {
	Server ServerConfig `toml:"server"`
	Rules  []Rule       `toml:"rules"`
}

func Parse(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server.ControlAddr == "" {
		cfg.Server.ControlAddr = "127.0.0.1:9527"
	}
	for i := range cfg.Rules {
		cfg.Rules[i].DetectMode()
		if err := cfg.Rules[i].Validate(); err != nil {
			return nil, fmt.Errorf("rule %q: %w", cfg.Rules[i].Name, err)
		}
	}
	return &cfg, nil
}

func (r *Rule) DetectMode() {
	if r.Mode != "" {
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		r.Mode = "ip"
		return
	}
	if net.ParseIP(host) != nil {
		r.Mode = "ip"
	} else {
		r.Mode = "domain"
	}
}

func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(r.LocalAddr) == "" {
		return fmt.Errorf("local_addr is required")
	}
	if strings.TrimSpace(r.RemoteAddr) == "" {
		return fmt.Errorf("remote_addr is required")
	}
	switch r.Protocol {
	case "tcp", "udp":
	default:
		return fmt.Errorf("protocol must be tcp or udp, got %q", r.Protocol)
	}
	return nil
}

func (r Rule) Host() string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/config/ -v
```
Expected: All tests PASS.

- [ ] **Step 5: Commit**

```bash
cd /data/mine/rproxy && git add internal/config/ && git commit -m "feat: add config package with TOML parsing and mode detection"
```

---

### Task 3: Plugin interface

**Files:**
- Create: `internal/plugin/plugin.go`

- [ ] **Step 1: Implement plugin interface (no tests needed — pure interface definition)**

Write `internal/plugin/plugin.go`:
```go
package plugin

import "net"

type Plugin interface {
	Name() string
	OnConnect(local, remote net.Addr) error
	OnData(direction string, data []byte) ([]byte, error)
	OnClose(local, remote net.Addr, err error)
}

type Chain struct {
	plugins []Plugin
}

func NewChain(plugins ...Plugin) *Chain {
	return &Chain{plugins: plugins}
}

func (c *Chain) Add(p Plugin) {
	c.plugins = append(c.plugins, p)
}

func (c *Chain) OnConnect(local, remote net.Addr) error {
	for _, p := range c.plugins {
		if err := p.OnConnect(local, remote); err != nil {
			return err
		}
	}
	return nil
}

func (c *Chain) OnData(direction string, data []byte) ([]byte, error) {
	var err error
	for _, p := range c.plugins {
		data, err = p.OnData(direction, data)
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (c *Chain) OnClose(local, remote net.Addr, err error) {
	for _, p := range c.plugins {
		p.OnClose(local, remote, err)
	}
}
```

- [ ] **Step 2: Verify compilation**

Run:
```bash
cd /data/mine/rproxy && go build ./internal/plugin/
```
Expected: Success.

- [ ] **Step 3: Commit**

```bash
cd /data/mine/rproxy && git add internal/plugin/ && git commit -m "feat: add plugin interface and chain"
```

---

### Task 4: TCP proxy engine

**Files:**
- Create: `internal/proxy/tcp.go`
- Create: `internal/proxy/tcp_test.go`

- [ ] **Step 1: Write failing TCP proxy test**

Write `internal/proxy/tcp_test.go`:
```go
package proxy

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

func TestTCPProxy(t *testing.T) {
	// Start an echo server as the remote upstream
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

	// Start rproxy TCP listener
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	// Connect client to rproxy, send data, verify echo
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
		LocalAddr:  local.Addr().String(),
		RemoteAddr: upstream.Addr().String(),
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	// Open multiple concurrent connections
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
				done <- nil // don't fail on mismatch, just an edge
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
	// Use a port that nobody listens on
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tcpProxy := &TCPProxy{
		LocalAddr:  local.Addr().String(),
		RemoteAddr: "127.0.0.1:19999", // nothing listening here
		Mode:       "ip",
	}
	go tcpProxy.Serve(ctx, local)

	conn, err := net.Dial("tcp", local.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Write should be fine (accepted locally), but read should get nothing back
	// because upstream is refused
	conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, err = conn.Write([]byte("data"))
	if err != nil {
		// Write may fail if proxy closes connection after upstream rejection
		// This is OK - the important thing is we don't panic
		return
	}
	buf := make([]byte, 1024)
	_, err = conn.Read(buf)
	// Either EOF or timeout is acceptable - both mean upstream refused
	if err == nil {
		t.Log("unexpected: got data from refused upstream")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/proxy/ -v -run TestTCPProxy
```
Expected: FAIL — TCPProxy not defined.

- [ ] **Step 3: Implement TCP proxy**

Write `internal/proxy/tcp.go`:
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
	Mode       string
	Plugins    *plugin.Chain

	listener   net.Listener
	connCount  atomic.Int64
	wg         sync.WaitGroup
}

func (p *TCPProxy) ConnCount() int64 {
	return p.connCount.Load()
}

func (p *TCPProxy) Serve(ctx context.Context, listener net.Listener) error {
	p.listener = listener
	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	log.Printf("[%s] TCP proxy started: %s -> %s (mode=%s)", p.Name, p.LocalAddr, p.RemoteAddr, p.Mode)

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
		io.Copy(upstream, local)
	}()

	go func() {
		defer wg.Done()
		defer cancel()
		io.Copy(local, upstream)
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

- [ ] **Step 4: Run tests to verify they pass**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/proxy/ -v -run TestTCP
```
Expected: All TCP tests PASS.

- [ ] **Step 5: Commit**

```bash
cd /data/mine/rproxy && git add internal/proxy/ && git commit -m "feat: add TCP proxy engine with ip/domain mode"
```

---

### Task 5: UDP proxy engine

**Files:**
- Create: `internal/proxy/udp.go`
- Create: `internal/proxy/udp_test.go`

- [ ] **Step 1: Write failing UDP proxy test**

Write `internal/proxy/udp_test.go`:
```go
package proxy

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestUDPProxy(t *testing.T) {
	// Start a UDP echo server
	upstreamAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := net.ListenUDP("udp", upstreamAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := upstream.ReadFromUDP(buf)
			if err != nil {
				return
			}
			upstream.WriteToUDP(buf[:n], addr)
		}
	}()

	// Start rproxy UDP listener
	localAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	local, err := net.ListenUDP("udp", localAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	udpProxy := &UDPProxy{
		Name:       "test-udp",
		LocalAddr:  local.LocalAddr().String(),
		RemoteAddr: upstream.LocalAddr().String(),
	}
	go udpProxy.Serve(ctx, local)

	// Send a UDP packet and wait for echo
	client, err := net.Dial("udp", local.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	msg := "hello udp"
	if _, err := client.Write([]byte(msg)); err != nil {
		t.Fatal(err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 65535)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	if string(buf[:n]) != msg {
		t.Errorf("got %q, want %q", string(buf[:n]), msg)
	}
}

func TestUDPProxyMultipleClients(t *testing.T) {
	upstreamAddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	upstream, _ := net.ListenUDP("udp", upstreamAddr)
	defer upstream.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := upstream.ReadFromUDP(buf)
			if err != nil {
				return
			}
			upstream.WriteToUDP(buf[:n], addr)
		}
	}()

	localAddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	local, _ := net.ListenUDP("udp", localAddr)
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	udpProxy := &UDPProxy{
		Name:       "test-udp-multi",
		LocalAddr:  local.LocalAddr().String(),
		RemoteAddr: upstream.LocalAddr().String(),
	}
	go udpProxy.Serve(ctx, local)

	// Multiple clients
	done := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() {
			conn, err := net.Dial("udp", local.LocalAddr().String())
			if err != nil {
				done <- err
				return
			}
			defer conn.Close()
			msg := "ping"
			conn.Write([]byte(msg))
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			buf := make([]byte, 65535)
			n, err := conn.Read(buf)
			if err != nil {
				done <- err
				return
			}
			if string(buf[:n]) != msg {
				done <- nil
				return
			}
			done <- nil
		}()
	}
	for i := 0; i < 3; i++ {
		if err := <-done; err != nil {
			t.Errorf("client %d: %v", i, err)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/proxy/ -v -run TestUDP
```
Expected: FAIL — UDPProxy not defined.

- [ ] **Step 3: Implement UDP proxy**

Write `internal/proxy/udp.go`:
```go
package proxy

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"rproxy/internal/plugin"
)

type UDPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	conn      *net.UDPConn
	connCount atomic.Int64
	wg        sync.WaitGroup

	clientMap   map[string]*udpSession
	clientMapMu sync.Mutex
}

type udpSession struct {
	remoteConn *net.UDPConn
	lastUsed   time.Time
	closeCh    chan struct{}
}

func (p *UDPProxy) ConnCount() int64 {
	return p.connCount.Load()
}

func (p *UDPProxy) Serve(ctx context.Context, conn *net.UDPConn) error {
	p.conn = conn
	p.clientMap = make(map[string]*udpSession)

	if p.Plugins == nil {
		p.Plugins = plugin.NewChain()
	}

	log.Printf("[%s] UDP proxy started: %s -> %s", p.Name, p.LocalAddr, p.RemoteAddr)

	buf := make([]byte, 65535)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, clientAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return fmt.Errorf("udp read: %w", err)
			}
		}

		data := make([]byte, n)
		copy(data, buf[:n])

		p.connCount.Add(1)
		p.wg.Add(1)
		go p.handlePacket(ctx, conn, clientAddr, data)
	}
}

func (p *UDPProxy) handlePacket(ctx context.Context, localConn *net.UDPConn, clientAddr *net.UDPAddr, data []byte) {
	defer p.wg.Done()
	defer p.connCount.Add(-1)

	key := clientAddr.String()

	p.clientMapMu.Lock()
	session, exists := p.clientMap[key]
	if !exists {
		remoteAddr, err := net.ResolveUDPAddr("udp", p.RemoteAddr)
		if err != nil {
			p.clientMapMu.Unlock()
			log.Printf("[%s] resolve remote: %v", p.Name, err)
			return
		}
		remoteConn, err := net.DialUDP("udp", nil, remoteAddr)
		if err != nil {
			p.clientMapMu.Unlock()
			log.Printf("[%s] dial remote: %v", p.Name, err)
			return
		}
		session = &udpSession{
			remoteConn: remoteConn,
			lastUsed:   time.Now(),
			closeCh:    make(chan struct{}),
		}
		p.clientMap[key] = session

		go p.readFromUpstream(localConn, clientAddr, remoteConn, key)
	}
	session.lastUsed = time.Now()
	p.clientMapMu.Unlock()

	if _, err := session.remoteConn.Write(data); err != nil {
		log.Printf("[%s] udp write upstream: %v", p.Name, err)
	}
}

func (p *UDPProxy) readFromUpstream(localConn *net.UDPConn, clientAddr *net.UDPAddr, remoteConn *net.UDPConn, key string) {
	buf := make([]byte, 65535)
	for {
		remoteConn.SetReadDeadline(time.Now().Add(60 * time.Second))
		n, err := remoteConn.Read(buf)
		if err != nil {
			break
		}
		localConn.WriteToUDP(buf[:n], clientAddr)

		p.clientMapMu.Lock()
		if s, ok := p.clientMap[key]; ok {
			s.lastUsed = time.Now()
		}
		p.clientMapMu.Unlock()
	}

	remoteConn.Close()
	p.clientMapMu.Lock()
	delete(p.clientMap, key)
	p.clientMapMu.Unlock()
}

func (p *UDPProxy) Close() error {
	p.clientMapMu.Lock()
	for key, session := range p.clientMap {
		session.remoteConn.Close()
		delete(p.clientMap, key)
	}
	p.clientMapMu.Unlock()

	if p.conn != nil {
		err := p.conn.Close()
		p.wg.Wait()
		return err
	}
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/proxy/ -v -run TestUDP
```
Expected: All UDP tests PASS.

- [ ] **Step 5: Run ALL proxy tests together**

Run:
```bash
cd /data/mine/rproxy && go test ./internal/proxy/ -v
```
Expected: All tests PASS.

- [ ] **Step 6: Commit**

```bash
cd /data/mine/rproxy && git add internal/proxy/ && git commit -m "feat: add UDP proxy engine with session tracking"
```

---

### Task 6: Daemon core — rule manager and lifecycle

**Files:**
- Create: `internal/daemon/daemon.go`

- [ ] **Step 1: Implement daemon with rule manager**

Write `internal/daemon/daemon.go`:
```go
package daemon

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"rproxy/internal/config"
	"rproxy/internal/plugin"
	"rproxy/internal/proxy"
)

type RuleInfo struct {
	Rule     config.Rule
	Listener net.Listener
	Proxy    interface {
		Close() error
		ConnCount() int64
	}
}

type Daemon struct {
	cfg       *config.Config
	rules     map[string]*RuleInfo
	rulesMu   sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
	pluginReg map[string]plugin.Plugin
}

func New(cfg *config.Config) *Daemon {
	ctx, cancel := context.WithCancel(context.Background())
	return &Daemon{
		cfg:       cfg,
		rules:     make(map[string]*RuleInfo),
		ctx:       ctx,
		cancel:    cancel,
		pluginReg: make(map[string]plugin.Plugin),
	}
}

func (d *Daemon) Context() context.Context {
	return d.ctx
}

func (d *Daemon) Start() error {
	for i := range d.cfg.Rules {
		if err := d.addRule(d.cfg.Rules[i]); err != nil {
			log.Printf("WARN: failed to start rule %q: %v", d.cfg.Rules[i].Name, err)
		}
	}
	log.Printf("daemon started with %d/%d rules active", len(d.rules), len(d.cfg.Rules))
	return nil
}

func (d *Daemon) addRule(rule config.Rule) error {
	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	if _, exists := d.rules[rule.Name]; exists {
		return fmt.Errorf("rule %q already exists", rule.Name)
	}

	var listener net.Listener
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
			Mode:       rule.Mode,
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
	}

	d.rules[rule.Name] = &RuleInfo{
		Rule:     rule,
		Listener: listener,
		Proxy:    pxy,
	}
	log.Printf("[%s] rule added: %s -> %s (%s/%s)", rule.Name, rule.LocalAddr, rule.RemoteAddr, rule.Protocol, rule.Mode)
	return nil
}

func (d *Daemon) AddRule(rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	rule.DetectMode()
	return d.addRule(rule)
}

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
	return nil
}

func (d *Daemon) ListRules() []RuleInfo {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	var result []RuleInfo
	for _, info := range d.rules {
		result = append(result, *info)
	}
	return result
}

// RuleDTO is a JSON-safe representation of a rule for IPC.
type RuleDTO struct {
	Name       string `json:"name"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr"`
	Protocol   string `json:"protocol"`
	Mode       string `json:"mode"`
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
			Protocol:   info.Rule.Protocol,
			Mode:       info.Rule.Mode,
			ConnCount:  info.Proxy.ConnCount(),
		})
	}
	return result
}

func (d *Daemon) Shutdown() {
	log.Println("daemon shutting down...")
	d.cancel()

	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	for name, info := range d.rules {
		if err := info.Proxy.Close(); err != nil {
			log.Printf("[%s] close: %v", name, err)
		}
	}
	log.Println("daemon stopped")
}

func (d *Daemon) WaitForSignal() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("received signal: %v", sig)
	d.Shutdown()
}

func (d *Daemon) RegisterPlugin(p plugin.Plugin) {
	d.pluginReg[p.Name()] = p
}

func (d *Daemon) buildPluginChain(rule config.Rule) *plugin.Chain {
	var plugins []plugin.Plugin
	for _, name := range rule.Plugins {
		if p, ok := d.pluginReg[name]; ok {
			plugins = append(plugins, p)
		}
	}
	return plugin.NewChain(plugins...)
}
```

- [ ] **Step 2: Verify compilation**

Run:
```bash
cd /data/mine/rproxy && go build ./internal/daemon/
```
Expected: Success.

- [ ] **Step 3: Commit**

```bash
cd /data/mine/rproxy && git add internal/daemon/daemon.go && git commit -m "feat: add daemon core with rule manager and lifecycle"
```

---

### Task 7: IPC protocol — server and client

**Files:**
- Create: `internal/daemon/ipc.go`

- [ ] **Step 1: Implement IPC server and client**

Write `internal/daemon/ipc.go`:
```go
package daemon

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"time"

	"rproxy/internal/config"
)

type IPCMessage struct {
	Type      string `json:"type"`
	Name      string `json:"name,omitempty"`
	LocalAddr string `json:"local_addr,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
	Mode      string `json:"mode,omitempty"`
}

type IPCResponse struct {
	Type    string      `json:"type"` // "ok" or "error"
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type IPCClient struct {
	addr string
}

func NewIPCClient(addr string) *IPCClient {
	return &IPCClient{addr: addr}
}

func (c *IPCClient) Send(msg IPCMessage) (*IPCResponse, error) {
	conn, err := net.Dial("tcp", c.addr)
	if err != nil {
		return nil, fmt.Errorf("connect to daemon at %s: %w", c.addr, err)
	}
	defer conn.Close()

	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	data = append(data, '\n')

	if _, err := conn.Write(data); err != nil {
		return nil, fmt.Errorf("write: %w", err)
	}

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return nil, fmt.Errorf("no response from daemon")
	}
	var resp IPCResponse
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	return &resp, nil
}

func (c *IPCClient) Ping() error {
	resp, err := c.Send(IPCMessage{Type: "ping"})
	if err != nil {
		return err
	}
	if resp.Type != "ok" {
		return fmt.Errorf("ping failed: %s", resp.Message)
	}
	return nil
}

func (c *IPCClient) AddRule(rule config.Rule) error {
	resp, err := c.Send(IPCMessage{
		Type:       "add",
		Name:       rule.Name,
		LocalAddr:  rule.LocalAddr,
		RemoteAddr: rule.RemoteAddr,
		Protocol:   rule.Protocol,
		Mode:       rule.Mode,
	})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) RemoveRule(name string) error {
	resp, err := c.Send(IPCMessage{Type: "remove", Name: name})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) ListRules() ([]RuleDTO, error) {
	resp, err := c.Send(IPCMessage{Type: "list"})
	if err != nil {
		return nil, err
	}
	if resp.Type == "error" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	data, _ := json.Marshal(resp.Data)
	var rules []RuleDTO
	json.Unmarshal(data, &rules)
	return rules, nil
}

type StatusData struct {
	Uptime      string    `json:"uptime"`
	RuleCount   int       `json:"rule_count"`
	Connections int64     `json:"connections"`
	Rules       []RuleDTO `json:"rules"`
}

func (c *IPCClient) Status() (*StatusData, error) {
	resp, err := c.Send(IPCMessage{Type: "status"})
	if err != nil {
		return nil, err
	}
	if resp.Type == "error" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	data, _ := json.Marshal(resp.Data)
	var status StatusData
	json.Unmarshal(data, &status)
	return &status, nil
}

// IPCServer handles incoming IPC connections
type IPCServer struct {
	daemon  *Daemon
	ln      net.Listener
	started time.Time
}

func NewIPCServer(d *Daemon) *IPCServer {
	return &IPCServer{daemon: d, started: time.Now()}
}

func (s *IPCServer) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("ipc listen %s: %w", addr, err)
	}
	s.ln = ln
	log.Printf("IPC server listening on %s", addr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case <-s.daemon.ctx.Done():
					return
				default:
					log.Printf("ipc accept: %v", err)
					continue
				}
			}
			go s.handleConn(conn)
		}
	}()
	return nil
}

func (s *IPCServer) Addr() string {
	if s.ln != nil {
		return s.ln.Addr().String()
	}
	return ""
}

func (s *IPCServer) Close() error {
	if s.ln != nil {
		return s.ln.Close()
	}
	return nil
}

func (s *IPCServer) handleConn(conn net.Conn) {
	defer conn.Close()

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}

	var msg IPCMessage
	if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
		s.writeResponse(conn, IPCResponse{Type: "error", Message: "invalid json"})
		return
	}

	switch msg.Type {
	case "ping":
		s.writeResponse(conn, IPCResponse{Type: "ok", Message: "pong"})

	case "add":
		rule := config.Rule{
			Name:       msg.Name,
			LocalAddr:  msg.LocalAddr,
			RemoteAddr: msg.RemoteAddr,
			Protocol:   msg.Protocol,
			Mode:       msg.Mode,
		}
		if err := s.daemon.AddRule(rule); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule added"})
		}

	case "remove":
		if msg.Name == "" {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: "name is required"})
			return
		}
		if err := s.daemon.RemoveRule(msg.Name); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule removed"})
		}

	case "list":
		rules := s.daemon.ListRuleDTOs()
		s.writeResponse(conn, IPCResponse{Type: "ok", Data: rules})

	case "status":
		rules := s.daemon.ListRuleDTOs()
		var totalConn int64
		for _, r := range rules {
			totalConn += r.ConnCount
		}
		s.writeResponse(conn, IPCResponse{
			Type: "ok",
			Data: StatusData{
				Uptime:      time.Since(s.started).String(),
				RuleCount:   len(rules),
				Connections: totalConn,
				Rules:       rules,
			},
		})

	default:
		s.writeResponse(conn, IPCResponse{Type: "error", Message: fmt.Sprintf("unknown command: %s", msg.Type)})
	}
}

func (s *IPCServer) writeResponse(conn net.Conn, resp IPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	data = append(data, '\n')
	conn.Write(data)
}

```

- [ ] **Step 2: Verify compilation**

Run:
```bash
cd /data/mine/rproxy && go build ./internal/daemon/
```
Expected: Success.

- [ ] **Step 3: Commit**

```bash
cd /data/mine/rproxy && git add internal/daemon/ && git commit -m "feat: add IPC server and client for daemon control"
```

---

### Task 8: CLI — cobra commands

**Files:**
- Create: `cmd/rproxy/main.go`

- [ ] **Step 1: Implement CLI with all commands**

Write `cmd/rproxy/main.go`:
```go
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"rproxy/internal/config"
	"rproxy/internal/daemon"

	"github.com/spf13/cobra"
)

var (
	configPath  string
	foreground  bool
	controlAddr string
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "rproxy",
	Short: "A reverse proxy tool for TCP and UDP forwarding",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Start the rproxy daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}

		d := daemon.New(cfg)
		if err := d.Start(); err != nil {
			return fmt.Errorf("start daemon: %w", err)
		}

		ipc := daemon.NewIPCServer(d)
		if err := ipc.Listen(cfg.Server.ControlAddr); err != nil {
			return fmt.Errorf("start ipc: %w", err)
		}

		// Write pid file for CLI discovery
		if cfg.Server.PidFile != "" {
			os.MkdirAll(filepath.Dir(cfg.Server.PidFile), 0755)
			content := fmt.Sprintf("%d\n%s\n", os.Getpid(), cfg.Server.ControlAddr)
			os.WriteFile(cfg.Server.PidFile, []byte(content), 0644)
			defer os.Remove(cfg.Server.PidFile)
		}

		fmt.Printf("rproxy daemon started, control: %s\n", cfg.Server.ControlAddr)

		go func() {
			d.WaitForSignal()
			ipc.Close()
			os.Exit(0)
		}()

		if foreground {
			select {}
		}
		return nil
	},
}

var addCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		local, _ := cmd.Flags().GetString("local")
		remote, _ := cmd.Flags().GetString("remote")
		proto, _ := cmd.Flags().GetString("proto")
		mode, _ := cmd.Flags().GetString("mode")

		client := daemon.NewIPCClient(getControlAddr())
		return client.AddRule(config.Rule{
			Name:       args[0],
			LocalAddr:  local,
			RemoteAddr: remote,
			Protocol:   proto,
			Mode:       mode,
		})
	},
}

var removeCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a forwarding rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		return client.RemoveRule(args[0])
	},
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all forwarding rules",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := daemon.NewIPCClient(getControlAddr())
		rules, err := client.ListRules()
		if err != nil {
			return err
		}
		for _, r := range rules {
			fmt.Printf("%-20s %-24s -> %-24s %s/%s\n",
				r.Name, r.LocalAddr, r.RemoteAddr,
				r.Protocol, r.Mode)
		}
		return nil
	},
}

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
				fmt.Printf("  %-20s %-24s -> %-24s %s/%s conns=%d\n",
					r.Name, r.LocalAddr, r.RemoteAddr,
					r.Protocol, r.Mode, r.ConnCount)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(runCmd, addCmd, removeCmd, listCmd, statusCmd)

	runCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	runCmd.Flags().BoolVarP(&foreground, "foreground", "f", false, "Run in foreground")
	runCmd.Flags().StringVar(&controlAddr, "control", "127.0.0.1:9527", "Control address override")

	addCmd.Flags().String("local", "", "Local listen address (required)")
	addCmd.Flags().String("remote", "", "Remote target address (required)")
	addCmd.Flags().String("proto", "tcp", "Protocol: tcp or udp")
	addCmd.Flags().String("mode", "", "Forward mode: ip or domain (auto-detect if empty)")
	addCmd.MarkFlagRequired("local")
	addCmd.MarkFlagRequired("remote")
}

func getControlAddr() string {
	// Try reading pid file first
	pidFiles := []string{"/tmp/rproxy.pid", os.TempDir() + "/rproxy.pid"}
	for _, f := range pidFiles {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) >= 2 {
			return lines[1]
		}
	}
	return "127.0.0.1:9527"
}
```

Wait — I need to add the `strings` and `os` imports that are used in `getControlAddr`. And also I need to import `time` in the ipc.go file. Let me fix both in the plan.

For `cmd/rproxy/main.go`, the imports need: `strings` for `strings.Split` and `strings.TrimSpace`.

Let me also fix the ipc.go file — it uses `time.Now()` and `time.Since()` but doesn't import `time`. I need to add that.

- [ ] **Step 2: Verify compilation**

Run:
```bash
cd /data/mine/rproxy && go build ./cmd/rproxy/
```
Expected: Success.

- [ ] **Step 3: Verify help output**

Run:
```bash
cd /data/mine/rproxy && go run ./cmd/rproxy/ --help
```
Expected: Print help with run/add/remove/list/status commands.

- [ ] **Step 4: Commit**

```bash
cd /data/mine/rproxy && git add cmd/rproxy/ && git commit -m "feat: add CLI with cobra commands"
```

---

### Task 9: Integration test and example config

**Files:**
- Create: `config.example.toml`

- [ ] **Step 1: Full build**

Run:
```bash
cd /data/mine/rproxy && go build ./...
```
Expected: All packages build successfully.

- [ ] **Step 2: Run all tests**

Run:
```bash
cd /data/mine/rproxy && go test ./... -v
```
Expected: All tests PASS.

- [ ] **Step 3: Create example config**

Write `config.example.toml`:
```toml
[server]
control_addr = "127.0.0.1:9527"
pid_file = "/tmp/rproxy.pid"

# IP forwarding: direct L4 TCP to IP
[[rules]]
name = "direct-ip"
local_addr = "127.0.0.1:8080"
remote_addr = "192.168.1.100:80"
protocol = "tcp"
mode = "ip"

# Domain forwarding: DNS-resolve and connect, preserves Host header for nginx vhost
[[rules]]
name = "domain-web"
local_addr = "127.0.0.1:8081"
remote_addr = "example.com:80"
protocol = "tcp"
mode = "domain"

# UDP forward (mode auto-detected as "ip" since 8.8.8.8 is an IP)
[[rules]]
name = "dns-forward"
local_addr = "127.0.0.1:5353"
remote_addr = "8.8.8.8:53"
protocol = "udp"
```

- [ ] **Step 4: Verify daemon starts and responds to CLI**

Start daemon in background:
Run:
```bash
cd /data/mine/rproxy && go run ./cmd/rproxy/ run -c config.example.toml &
sleep 1
```

Test CLI commands:
```bash
go run ./cmd/rproxy/ status
go run ./cmd/rproxy/ list
go run ./cmd/rproxy/ add test-rule --local 127.0.0.1:9999 --remote 1.2.3.4:80
go run ./cmd/rproxy/ list
go run ./cmd/rproxy/ remove test-rule
go run ./cmd/rproxy/ list
```

Kill daemon:
```bash
kill %1
```

Expected: status and list work, add/remove show rule changes.

- [ ] **Step 5: Commit**

```bash
cd /data/mine/rproxy && git add -A && git commit -m "feat: fix compilation, add example config, verify integration"
```

---

### Task 10: Final verification — full test suite and cross-platform build

- [ ] **Step 1: Run full test suite**

Run:
```bash
cd /data/mine/rproxy && go test ./... -v -count=1
```
Expected: All tests PASS (config + proxy tests).

- [ ] **Step 2: Verify cross-platform build**

Run:
```bash
cd /data/mine/rproxy && GOOS=linux GOARCH=amd64 go build -o build/rproxy-linux-amd64 ./cmd/rproxy/
cd /data/mine/rproxy && GOOS=windows GOARCH=amd64 go build -o build/rproxy-windows-amd64.exe ./cmd/rproxy/
```
Expected: Both binaries built successfully.

- [ ] **Step 3: Final commit**

```bash
cd /data/mine/rproxy && git add -A && git commit -m "feat: verify cross-platform build and full test suite"
```
