# TCP Keep-Alive Design

## Status
Approved — 2026-05-23

## Goal
为 TCP/HTTP/WebSocket 代理的本地监听连接和上游连接启用操作系统级 TCP keep-alive，防止长连接被 NAT/防火墙静默断开。

## Non-Goals
- 不暴露 keep-alive 的 interval/count 参数（使用 OS 默认值）
- 不涉及 UDP 代理（UDP 无 TCP keep-alive 概念）
- 不改变现有规则 IPC/API 行为

## Configuration

### config.toml 新增段

```toml
[tcp]
keepalive = true     # 默认开启

[http]
keepalive = true

[ws]
keepalive = true
```

### Go 结构

```go
type TCPConfig struct {
    KeepAlive *bool `toml:"keepalive,omitempty"`
}
type HTTPConfig struct { KeepAlive *bool `toml:"keepalive,omitempty"` }
type WSConfig   struct { KeepAlive *bool `toml:"keepalive,omitempty"` }

type Config struct {
    Server ServerConfig `toml:"server"`
    TCP    TCPConfig    `toml:"tcp"`
    HTTP   HTTPConfig   `toml:"http"`
    WS     WSConfig     `toml:"ws"`
    Rules  []Rule       `toml:"rules"`
}
```

### 默认值逻辑

使用 `*bool`（与 `Rule.Enabled` 模式一致）：

- `nil`（用户未配置该段或未写 `keepalive` 字段）→ 视为 `true`
- `*bool` 指向 `false`（用户显式写 `keepalive = false`）→ 视为 `false`

`Parse` / `ParseString` 中：若段存在但 keepalive 字段为 nil → 填充 `boolPtr(true)`。`IsKeepAlive()` 辅助方法：`return cfg.TCP.KeepAlive == nil || *cfg.TCP.KeepAlive`。

keep-alive idle time **硬编码 15 秒**。Linux 默认 `tcp_keepalive_intvl=75s`、`tcp_keepalive_probes=9`，配合 15s idle：连接闲置 15s 后发送首个探测，之后每 75s 一次，9 次失败后断开（总约 15+75×9=690s）。覆盖常见 NAT 超时（60-300s）。

## Implementation

### 新增文件: `internal/proxy/keepalive.go`

```go
type keepAliveListener struct {
    net.Listener
    idle time.Duration
}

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

三个协议代理的 `Serve` 方法统一使用此 wrapper。

### 修改: `internal/proxy/tcp.go`

- 新增字段：`KeepAlive bool`、`KeepAliveIdle time.Duration`
- `Serve`：若 `KeepAlive=true`，用 `keepAliveListener` 包裹 listener
- `handleConn`：`net.Dial` 成功后对上游连接 cast `*net.TCPConn` 并 `SetKeepAlive(true)` + `SetKeepAlivePeriod`

### 修改: `internal/proxy/http.go`

- 新增字段：`KeepAlive bool`、`KeepAliveIdle time.Duration`
- `Serve`：若 `KeepAlive=true`，用 `keepAliveListener` 包裹 listener
- Transport 上游连接：`DialContext` 使用 `net.Dialer{KeepAlive: 15s}`

### 修改: `internal/proxy/ws.go`

- 新增字段：`KeepAlive bool`、`KeepAliveIdle time.Duration`
- `Serve`：若 `KeepAlive=true`，用 `keepAliveListener` 包裹 listener
- 上游 WebSocket dial：通过 `DialOptions.HTTPClient.Transport` 传入带 keepalive 的 Transport

### 修改: `internal/config/config.go`

- 新增 `TCPConfig`、`HTTPConfig`、`WSConfig` 类型（`KeepAlive` 字段为 `*bool`）
- `Config` 新增 `TCP`、`HTTP`、`WS` 字段
- 新增 `IsKeepAlive()` 方法：`return c.KeepAlive == nil || *c.KeepAlive`
- `Parse` / `ParseString` 填充默认值：若 `KeepAlive == nil`，设为 `boolPtr(true)`

### 修改: `internal/daemon/daemon.go`

- `addRule` 中：`d.cfg.TCP.IsKeepAlive()` → proxy 构造参数
- `ExportConfig` 始终输出 `[tcp]`/`[http]`/`[ws]` 段

### 非修改项

- `RuleInfo`、`RuleDTO` 不变 —— keep-alive 是 proxy 内部行为，不暴露
- IPC 协议不变
- HTTP API 不变

## Testing

| 模块 | 测试 |
|------|------|
| `config` | `[tcp]/[http]/[ws]` 段解析、nil 默认→true、`keepalive=false` 覆盖、`IsKeepAlive()` 行为 |
| `proxy` | `keepAliveListener.Accept()` 验证返回的 conn 设置了 keepalive |
| `proxy` | TCP proxy 端到端：验证 upstream dial 后的 conn 设了 keepalive |
| `daemon` | keepalive 配置从 `Config` 正确传递到 proxy 结构 |
| `ExportConfig` | 输出含 `[tcp]`/`[http]`/`[ws]` 段 |

测试环境：loopback listener + `net.Dial`。OS 级 keep-alive 标志无法直接从 Go 读取（需 syscall），验证策略为：确保 `SetKeepAlive(true)` + `SetKeepAlivePeriod` 调用出现在正确的 conn 上（通过类型断言 `*net.TCPConn` 验证 conn 类型正确），并验证 wrapper 逻辑正确传递了 conn。

## Files Changed

| 文件 | 操作 |
|------|------|
| `internal/proxy/keepalive.go` | 新增 |
| `internal/proxy/tcp.go` | 修改 |
| `internal/proxy/http.go` | 修改 |
| `internal/proxy/ws.go` | 修改 |
| `internal/config/config.go` | 修改 |
| `internal/config/config_test.go` | 修改 |
| `internal/daemon/daemon.go` | 修改 |
| `internal/daemon/daemon_test.go` | 修改 |
| `config.example.toml` | 修改 |
