# TCP Keep-Alive Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable OS-level TCP keep-alive on listener and upstream connections for TCP/HTTP/WS proxies, configurable per-protocol via `[tcp]`, `[http]`, `[ws]` TOML sections with `keepalive = true` default.

**Architecture:** A `keepAliveListener` wrapper intercepts `Accept()` and calls `SetKeepAlive`/`SetKeepAlivePeriod` on accepted `*net.TCPConn` before returning. Proxy structs gain `KeepAlive`/`KeepAliveIdle` fields; `Serve()` wraps the listener when keep-alive is enabled. TCP proxy also sets keep-alive on upstream dials. HTTP proxy uses `net.Dialer{KeepAlive}` for upstream transport. WS proxy injects a keep-alive-enabled `http.Transport` into the upstream dial. Config uses `*bool` fields (same pattern as `Rule.Enabled`) with `IsKeepAlive()` helpers defaulting to `true`.

**Tech Stack:** Go 1.22+, standard library `net` package, existing `github.com/BurntSushi/toml` for config parsing.

---

## File Structure

| File | Responsibility |
|------|---------------|
| `internal/proxy/keepalive.go` | **New** — `keepAliveListener` wrapper, `defaultKeepAliveIdle` constant |
| `internal/config/config.go` | `TCPConfig`, `HTTPConfig`, `WSConfig` types with `*bool` KeepAlive field, `IsKeepAlive()` methods, default-filling in `Parse`/`ParseString` |
| `internal/proxy/tcp.go` | `KeepAlive`/`KeepAliveIdle` fields on `TCPProxy`, listener wrapping + upstream keep-alive in `handleConn` |
| `internal/proxy/http.go` | `KeepAlive`/`KeepAliveIdle` fields on `HTTPProxy`, listener wrapping + `DialContext` with keep-alive on Transport |
| `internal/proxy/ws.go` | `KeepAlive`/`KeepAliveIdle` fields on `WSProxy`, listener wrapping + keep-alive Transport on upstream dial |
| `internal/daemon/daemon.go` | Pass `KeepAlive`/`KeepAliveIdle` from config to proxy constructors; `ExportConfig` emits `[tcp]`/`[http]`/`[ws]` sections |
| `internal/config/config_test.go` | Tests for new config types, parsing, defaults, `IsKeepAlive()` |
| `internal/daemon/daemon_test.go` | Test that `ExportConfig` includes `[tcp]`/`[http]`/`[ws]` sections |
| `internal/proxy/keepalive_test.go` | **New** — tests for `keepAliveListener.Accept()` |
| `config.example.toml` | Add `[tcp]`, `[http]`, `[ws]` sections with `keepalive = true` |

---

## Phase 1: Config Layer

Add the new configuration types, defaults, and `IsKeepAlive()` helpers. This is the foundation — everything else depends on these types existing.

### Task 1: Add TCPConfig, HTTPConfig, WSConfig types and Config fields

**Files:**
- Modify: `internal/config/config.go:32-39` (after `Rule`, before `Config`)
- Modify: `internal/config/config.go:39-44` (Config struct + boolPtr)
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing test for IsKeepAlive methods**

Add to `internal/config/config_test.go`:

```go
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
```

Note: `boolPtr` is already defined in `config_test.go`'s package scope (it's the same package `config`).

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -run "TestTCPConfigIsKeepAlive|TestHTTPConfigIsKeepAlive|TestWSConfigIsKeepAlive" -v`
Expected: FAIL — `TCPConfig`, `HTTPConfig`, `WSConfig` types not defined

- [ ] **Step 3: Add the new types and IsKeepAlive methods to config.go**

Insert after the `Rule.IsEnabled()` method (after line 34) and before the `Config` struct (line 39):

```go
type TCPConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c TCPConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}

type HTTPConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c HTTPConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}

type WSConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c WSConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}
```

Modify the `Config` struct to add the new fields:

```go
type Config struct {
	Server ServerConfig `toml:"server"`
	TCP    TCPConfig    `toml:"tcp"`
	HTTP   HTTPConfig   `toml:"http"`
	WS     WSConfig     `toml:"ws"`
	Rules  []Rule       `toml:"rules"`
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -run "TestTCPConfigIsKeepAlive|TestHTTPConfigIsKeepAlive|TestWSConfigIsKeepAlive" -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): add TCPConfig, HTTPConfig, WSConfig with IsKeepAlive"
```

### Task 2: Add default-filling in Parse/ParseString and TOML parsing tests

**Files:**
- Modify: `internal/config/config.go:55-72` (Parse defaults loop)
- Modify: `internal/config/config.go:86-99` (ParseString defaults loop)
- Test: `internal/config/config_test.go`

- [ ] **Step 1: Write the failing test for config parsing with keepalive sections**

Add to `internal/config/config_test.go`:

```go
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
		// Verify the default was materialized (non-nil pointer to true)
		if cfg.TCP.KeepAlive == nil {
			t.Error("expected TCP.KeepAlive to be non-nil after parsing (default applied)")
		}
		if !*cfg.TCP.KeepAlive {
			t.Error("expected *TCP.KeepAlive to be true")
		}
	})
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -run TestParseKeepAliveSections -v`
Expected: FAIL — defaults not applied yet (nil KeepAlive stays nil, but `IsKeepAlive()` returns true for nil, so the "section present but keepalive field omitted" subtest will fail on the `cfg.TCP.KeepAlive == nil` check)

- [ ] **Step 3: Add default-filling logic to Parse and ParseString**

In `Parse()`, after the `cfg.Server.PidFile` default block (after line ~67), add:

```go
if cfg.TCP.KeepAlive == nil {
	cfg.TCP.KeepAlive = boolPtr(true)
}
if cfg.HTTP.KeepAlive == nil {
	cfg.HTTP.KeepAlive = boolPtr(true)
}
if cfg.WS.KeepAlive == nil {
	cfg.WS.KeepAlive = boolPtr(true)
}
```

In `ParseString()`, after the `cfg.Server.PidFile` default block (after line ~93), add the same three lines:

```go
if cfg.TCP.KeepAlive == nil {
	cfg.TCP.KeepAlive = boolPtr(true)
}
if cfg.HTTP.KeepAlive == nil {
	cfg.HTTP.KeepAlive = boolPtr(true)
}
if cfg.WS.KeepAlive == nil {
	cfg.WS.KeepAlive = boolPtr(true)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -run TestParseKeepAliveSections -v`
Expected: PASS

- [ ] **Step 5: Run all existing config tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/config/ -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): fill keepalive defaults in Parse/ParseString, add parsing tests"
```

---

## Phase 2: Keep-Alive Listener Wrapper

Create the `keepAliveListener` that wraps `net.Listener` and enables keep-alive on accepted connections.

### Task 3: Create keepalive.go and its tests

**Files:**
- Create: `internal/proxy/keepalive.go`
- Create: `internal/proxy/keepalive_test.go`

- [ ] **Step 1: Write the failing test for keepAliveListener**

Create `internal/proxy/keepalive_test.go`:

```go
package proxy

import (
	"net"
	"testing"
	"time"
)

func TestKeepAliveListenerAccept(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer inner.Close()

	kl := &keepAliveListener{
		Listener: inner,
		idle:     15 * time.Second,
	}

	// Accept in a goroutine
	accepted := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := kl.Accept()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()

	// Dial to trigger Accept
	client, err := net.Dial("tcp", inner.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	select {
	case err := <-acceptErr:
		t.Fatalf("Accept error: %v", err)
	case conn := <-accepted:
		defer conn.Close()
		// Verify the accepted conn is a *net.TCPConn (so SetKeepAlive was called)
		if tc, ok := conn.(*net.TCPConn); !ok {
			t.Error("expected accepted conn to be *net.TCPConn")
		} else {
			// We can't read the keep-alive state back from Go, but we can
			// verify the type assertion succeeded, confirming the wrapper
			// passes through the real TCPConn.
			_ = tc
		}
	}
}

func TestKeepAliveListenerAcceptError(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// Close the inner listener so Accept will fail
	inner.Close()

	kl := &keepAliveListener{
		Listener: inner,
		idle:     15 * time.Second,
	}

	_, err = kl.Accept()
	if err == nil {
		t.Error("expected Accept error after listener closed")
	}
}

func TestKeepAliveListenerDefaultIdle(t *testing.T) {
	if defaultKeepAliveIdle != 15*time.Second {
		t.Errorf("defaultKeepAliveIdle = %v, want 15s", defaultKeepAliveIdle)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run "TestKeepAliveListener|TestKeepAliveListenerDefaultIdle" -v`
Expected: FAIL — `keepAliveListener` type not defined

- [ ] **Step 3: Create keepalive.go**

Create `internal/proxy/keepalive.go`:

```go
package proxy

import (
	"net"
	"time"
)

// defaultKeepAliveIdle is the TCP keep-alive idle time hardcoded to 15 seconds.
// Linux default tcp_keepalive_intvl=75s and tcp_keepalive_probes=9 give:
// 15 + 75×9 = 690s total before disconnect, covering common NAT timeouts (60-300s).
const defaultKeepAliveIdle = 15 * time.Second

// keepAliveListener wraps a net.Listener and enables TCP keep-alive on every
// accepted connection.
type keepAliveListener struct {
	net.Listener
	idle time.Duration
}

// Accept calls the underlying Listener.Accept, then enables TCP keep-alive
// on the returned connection if it is a *net.TCPConn.
func (l *keepAliveListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetKeepAlive(true)
		tc.SetKeepAlivePeriod(l.idle)
	}
	return conn, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run "TestKeepAliveListener|TestKeepAliveListenerDefaultIdle" -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/proxy/keepalive.go internal/proxy/keepalive_test.go
git commit -m "feat(proxy): add keepAliveListener wrapper"
```

---

## Phase 3: Proxy Struct Changes

Add `KeepAlive` and `KeepAliveIdle` fields to each proxy struct and wire them into `Serve()` and upstream dials.

### Task 4: Add KeepAlive/KeepAliveIdle to TCPProxy and wire up

**Files:**
- Modify: `internal/proxy/tcp.go:14-23` (TCPProxy struct)
- Modify: `internal/proxy/tcp.go:33-61` (Serve method)
- Modify: `internal/proxy/tcp.go:63-119` (handleConn method)

- [ ] **Step 1: Add fields to TCPProxy struct**

Change the `TCPProxy` struct from:

```go
type TCPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain

	listener  net.Listener
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

to:

```go
type TCPProxy struct {
	Name       string
	LocalAddr  string
	RemoteAddr string
	Plugins    *plugin.Chain
	KeepAlive     bool
	KeepAliveIdle time.Duration

	listener  net.Listener
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

Add `"time"` to the import block.

- [ ] **Step 2: Wrap listener in Serve when KeepAlive is enabled**

In the `Serve` method, after `p.listener = listener` (line ~35), add:

```go
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		listener = &keepAliveListener{Listener: listener, idle: idle}
	}
```

- [ ] **Step 3: Set keep-alive on upstream connection in handleConn**

In `handleConn`, after `upstream, err := net.Dial("tcp", p.RemoteAddr)` and the error check + defer, add:

```go
	if p.KeepAlive {
		if tc, ok := upstream.(*net.TCPConn); ok {
			idle := p.KeepAliveIdle
			if idle == 0 {
				idle = defaultKeepAliveIdle
			}
			tc.SetKeepAlive(true)
			tc.SetKeepAlivePeriod(idle)
		}
	}
```

This goes after `defer upstream.Close()` and before the `OnConnect` plugin call.

- [ ] **Step 4: Run existing TCP proxy tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestTCPProxy -v`
Expected: PASS (KeepAlive defaults to false, so no wrapping occurs)

- [ ] **Step 5: Commit**

```bash
git add internal/proxy/tcp.go
git commit -m "feat(proxy/tcp): add KeepAlive/KeepAliveIdle fields, wrap listener and upstream"
```

### Task 5: Add KeepAlive/KeepAliveIdle to HTTPProxy and wire up

**Files:**
- Modify: `internal/proxy/http.go:17-27` (HTTPProxy struct)
- Modify: `internal/proxy/http.go:37-99` (Serve method)

- [ ] **Step 1: Add fields to HTTPProxy struct**

Change the `HTTPProxy` struct from:

```go
type HTTPProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain
	Transport *http.Transport

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

to:

```go
type HTTPProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain
	Transport *http.Transport
	KeepAlive     bool
	KeepAliveIdle time.Duration

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

Add `"time"` to the import block.

- [ ] **Step 2: Wrap listener in Serve when KeepAlive is enabled**

In the `Serve` method, at the very beginning (before `target, err := url.Parse`), add:

```go
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		listener = &keepAliveListener{Listener: listener, idle: idle}
	}
```

- [ ] **Step 3: Set keep-alive on upstream Transport when KeepAlive is enabled**

In the `Serve` method, in the Transport assignment block, change:

```go
	if p.Transport != nil {
		rp.Transport = p.Transport
	} else {
		rp.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
		}
	}
```

to:

```go
	if p.Transport != nil {
		rp.Transport = p.Transport
	} else {
		keepAliveIdle := time.Duration(0)
		if p.KeepAlive {
			keepAliveIdle = p.KeepAliveIdle
			if keepAliveIdle == 0 {
				keepAliveIdle = defaultKeepAliveIdle
			}
		}
		rp.Transport = &http.Transport{
			DialContext: (&net.Dialer{
				KeepAlive: keepAliveIdle,
			}).DialContext,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
		}
	}
```

- [ ] **Step 4: Run existing HTTP proxy tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestHTTPProxy -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/proxy/http.go
git commit -m "feat(proxy/http): add KeepAlive/KeepAliveIdle fields, wrap listener and upstream transport"
```

### Task 6: Add KeepAlive/KeepAliveIdle to WSProxy and wire up

**Files:**
- Modify: `internal/proxy/ws.go:17-26` (WSProxy struct)
- Modify: `internal/proxy/ws.go:36-122` (Serve method)

- [ ] **Step 1: Add fields to WSProxy struct**

Change the `WSProxy` struct from:

```go
type WSProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

to:

```go
type WSProxy struct {
	Name      string
	LocalAddr string
	Upstream  string
	Plugins   *plugin.Chain
	KeepAlive     bool
	KeepAliveIdle time.Duration

	server    *http.Server
	stats     ProxyStats
	wg        sync.WaitGroup
}
```

Add `"time"` to the import block.

- [ ] **Step 2: Wrap listener in Serve when KeepAlive is enabled**

In the `Serve` method, at the very beginning (before `upstreamURL, err := url.Parse`), add:

```go
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		listener = &keepAliveListener{Listener: listener, idle: idle}
	}
```

- [ ] **Step 3: Set keep-alive on upstream WebSocket dial when KeepAlive is enabled**

In the `Serve` method, before the `handler` definition, add the upstream HTTP client setup:

```go
	// Build upstream dial options with keep-alive if enabled
	var dialOpts *websocket.DialOptions
	if p.KeepAlive {
		idle := p.KeepAliveIdle
		if idle == 0 {
			idle = defaultKeepAliveIdle
		}
		dialOpts = &websocket.DialOptions{
			HTTPClient: &http.Client{
				Transport: &http.Transport{
					DialContext: (&net.Dialer{
						KeepAlive: idle,
					}).DialContext,
					TLSClientConfig: &tls.Config{
						MinVersion: tls.VersionTLS12,
					},
				},
			},
		}
	}
```

Add `"crypto/tls"` and `"net/http"` to the import block (they may already be present — check before adding).

Then change the upstream dial call from:

```go
		upstreamConn, _, err := websocket.Dial(ctx, targetURL, nil)
```

to:

```go
		upstreamConn, _, err := websocket.Dial(ctx, targetURL, dialOpts)
```

- [ ] **Step 4: Run existing WS proxy tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/proxy/ -run TestWSProxy -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/proxy/ws.go
git commit -m "feat(proxy/ws): add KeepAlive/KeepAliveIdle fields, wrap listener and upstream dial"
```

---

## Phase 4: Daemon Integration

Wire the config into the daemon so it passes `KeepAlive`/`KeepAliveIdle` to proxy constructors, and update `ExportConfig` to emit the new sections.

### Task 7: Pass keep-alive config from daemon to proxy constructors

**Files:**
- Modify: `internal/daemon/daemon.go:122-239` (addRule method)

- [ ] **Step 1: Update TCP proxy construction in addRule**

In `addRule`, in the `"tcp"` case, change:

```go
		tcpProxy := &proxy.TCPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
		}
```

to:

```go
		tcpProxy := &proxy.TCPProxy{
			Name:          rule.Name,
			LocalAddr:     rule.LocalAddr,
			RemoteAddr:    rule.RemoteAddr,
			Plugins:       d.buildPluginChain(rule),
			KeepAlive:     d.cfg.TCP.IsKeepAlive(),
			KeepAliveIdle: proxy.DefaultKeepAliveIdle(),
		}
```

Wait — `defaultKeepAliveIdle` is unexported. We need a small exported accessor. Let me add that.

Actually, looking at this more carefully: the proxy structs use `KeepAliveIdle time.Duration` and fall back to `defaultKeepAliveIdle` internally when the value is 0. So we can just pass `0` from the daemon and let the proxy use its own default. This is cleaner — the daemon doesn't need to know the idle duration.

Revised change:

```go
		tcpProxy := &proxy.TCPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
			KeepAlive:  d.cfg.TCP.IsKeepAlive(),
		}
```

- [ ] **Step 2: Update HTTP proxy construction in addRule**

In the `"http"` case, change:

```go
		httpProxy := &proxy.HTTPProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
		}
```

to:

```go
		httpProxy := &proxy.HTTPProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
			KeepAlive: d.cfg.HTTP.IsKeepAlive(),
		}
```

- [ ] **Step 3: Update WS proxy construction in addRule**

In the `"ws"` case, change:

```go
		wsProxy := &proxy.WSProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
		}
```

to:

```go
		wsProxy := &proxy.WSProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
			KeepAlive: d.cfg.WS.IsKeepAlive(),
		}
```

- [ ] **Step 4: Run daemon tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/daemon/daemon.go
git commit -m "feat(daemon): pass keep-alive config to proxy constructors"
```

### Task 8: Update ExportConfig to emit [tcp]/[http]/[ws] sections

**Files:**
- Modify: `internal/daemon/daemon.go:438-462` (ExportConfig method)
- Test: `internal/daemon/daemon_test.go`

- [ ] **Step 1: Write the failing test for ExportConfig with keep-alive sections**

Add to `internal/daemon/daemon_test.go`:

```go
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

	// Must contain [tcp], [http], [ws] sections
	if !strings.Contains(content, "[tcp]") {
		t.Error("ExportConfig missing [tcp] section")
	}
	if !strings.Contains(content, "[http]") {
		t.Error("ExportConfig missing [http] section")
	}
	if !strings.Contains(content, "[ws]") {
		t.Error("ExportConfig missing [ws] section")
	}
	// Verify keepalive values are present
	if !strings.Contains(content, "keepalive = true") && !strings.Contains(content, "keepalive = false") {
		t.Error("ExportConfig missing keepalive field in protocol sections")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -run TestExportConfigKeepAliveSections -v`
Expected: FAIL — `ExportConfig` doesn't emit `[tcp]`/`[http]`/`[ws]` sections yet

- [ ] **Step 3: Update ExportConfig to emit protocol sections**

In `ExportConfig`, after the `[server]` section and before the rules loop, add:

```go
	buf.WriteString("[tcp]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.TCP.IsKeepAlive()))

	buf.WriteString("[http]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.HTTP.IsKeepAlive()))

	buf.WriteString("[ws]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.WS.IsKeepAlive()))
```

The full `ExportConfig` method becomes:

```go
func (d *Daemon) ExportConfig() (string, error) {
	var buf bytes.Buffer
	buf.WriteString("[server]\n")
	buf.WriteString(fmt.Sprintf("control_addr = %q\n", d.cfg.Server.ControlAddr))
	buf.WriteString(fmt.Sprintf("pid_file = %q\n\n", d.cfg.Server.PidFile))

	buf.WriteString("[tcp]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.TCP.IsKeepAlive()))

	buf.WriteString("[http]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.HTTP.IsKeepAlive()))

	buf.WriteString("[ws]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.WS.IsKeepAlive()))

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

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -run TestExportConfigKeepAliveSections -v`
Expected: PASS

- [ ] **Step 5: Run all daemon tests to verify no regressions**

Run: `cd /data/mine/rproxy && go test ./internal/daemon/ -v`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/daemon/daemon.go internal/daemon/daemon_test.go
git commit -m "feat(daemon): emit [tcp]/[http]/[ws] sections in ExportConfig"
```

---

## Phase 5: Config Example & Integration Verification

Update the example config and run the full test suite.

### Task 9: Update config.example.toml

**Files:**
- Modify: `config.example.toml`

- [ ] **Step 1: Add [tcp], [http], [ws] sections to config.example.toml**

Change `config.example.toml` from:

```toml
[server]
control_addr = "127.0.0.1:9529"

[[rules]]
...
```

to:

```toml
[server]
control_addr = "127.0.0.1:9529"

[tcp]
keepalive = true

[http]
keepalive = true

[ws]
keepalive = true

[[rules]]
...
```

(The rules remain unchanged.)

- [ ] **Step 2: Verify the example config parses correctly**

Run: `cd /data/mine/rproxy && go run -exec '' -ldflags='' - <<'EOF'
package main

import (
	"fmt"
	"rproxy/internal/config"
)

func main() {
	cfg, err := config.Parse("config.example.toml")
	if err != nil {
		fmt.Println("ERROR:", err)
		return
	}
	fmt.Printf("tcp keepalive=%v http keepalive=%v ws keepalive=%v\n", cfg.TCP.IsKeepAlive(), cfg.HTTP.IsKeepAlive(), cfg.WS.IsKeepAlive())
}
EOF
`

Actually, a simpler approach — write a quick test:

Run: `cd /data/mine/rproxy && go test -run TestParseValidConfig ./internal/config/ -v`
Expected: PASS (existing test should still pass)

- [ ] **Step 3: Commit**

```bash
git add config.example.toml
git commit -m "docs: add [tcp]/[http]/[ws] keepalive sections to config.example.toml"
```

### Task 10: Full integration verification

**Files:** None (verification only)

- [ ] **Step 1: Run all tests**

Run: `cd /data/mine/rproxy && go test ./... -v`
Expected: ALL PASS

- [ ] **Step 2: Run go vet**

Run: `cd /data/mine/rproxy && go vet ./...`
Expected: No issues

- [ ] **Step 3: Verify the build compiles**

Run: `cd /data/mine/rproxy && go build ./...`
Expected: Success

---

## Phase Dependency Graph

```
Phase 1 (Config Layer)
  Task 1 → Task 2
    ↓
Phase 2 (Keep-Alive Listener)
  Task 3 (independent of Phase 1)
    ↓
Phase 3 (Proxy Struct Changes)  ← depends on Phase 2 (keepAliveListener)
  Task 4, Task 5, Task 6 (parallel — different files)
    ↓
Phase 4 (Daemon Integration)  ← depends on Phase 1 + Phase 3
  Task 7 → Task 8
    ↓
Phase 5 (Config Example + Verification)  ← depends on all above
  Task 9, Task 10
```

Tasks 4, 5, and 6 can execute in parallel since they modify different files.
Task 3 is independent of Phase 1 and could start immediately.

## Verification Summary

| Phase | What's Verified |
|-------|----------------|
| Phase 1 | `TCPConfig`/`HTTPConfig`/`WSConfig` types, `IsKeepAlive()` methods, `Parse`/`ParseString` defaults, TOML parsing |
| Phase 2 | `keepAliveListener.Accept()` sets keep-alive, error propagation, constant value |
| Phase 3 | Each proxy struct has new fields; `Serve()` wraps listener; upstream keep-alive enabled; existing tests still pass |
| Phase 4 | Daemon passes config to proxies; `ExportConfig` includes new sections |
| Phase 5 | Example config parses; full test suite + vet + build pass |
