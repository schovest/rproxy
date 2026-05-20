# Vhost & Upstream 设计规格

**日期**: 2026-05-20
**状态**: 已确认

## 概述

为 rproxy 新增 L7 协议支持（HTTP、WebSocket），引入 upstream 概念，简化 L4 配置。参考 nginx 的 `proxy_pass` 和 `upstream` 模式，实现本地明文端口到远程 HTTPS/WSS 的反向代理。

## 设计动机

当前 rproxy 是纯 L4 转发工具，无法正确处理 HTTP Host 头和 TLS。典型需求：

```
curl http://127.0.0.1:8080 → rproxy → https://google.com
```

要求 rproxy 在 L7 层正确设置 Host 头、发起 TLS 连接，使远程 nginx vhost 路由正常工作。

## 配置格式

### 变更总览

| 变更项 | 旧 | 新 |
|--------|----|----|
| `protocol` 可选值 | `tcp`, `udp` | `tcp`, `udp`, `http`, `ws` |
| `mode` 字段 | 必填/自动检测 | 删除（向后兼容：忽略 + warn 日志） |
| `remote_addr` | 所有协议 | 仅 L4（tcp/udp） |
| `upstream` | 不存在 | L7 协议专用，完整 URL |

### 配置示例

```toml
[server]
control_addr = "0.0.0.0:9527"
pid_file = "/tmp/rproxy.pid"

# L4 TCP 透明转发（域名自动解析，无需 mode 字段）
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

# L7 HTTP 反向代理
[[rules]]
name = "google-proxy"
local_addr = "0.0.0.0:8080"
upstream = "https://google.com"
protocol = "http"

# L7 WebSocket 反向代理
[[rules]]
name = "ws-proxy"
local_addr = "0.0.0.0:9090"
upstream = "wss://echo.example.com/ws"
protocol = "ws"
```

### 验证规则

- `protocol = "tcp"|"udp"`：必须提供 `remote_addr`，不能提供 `upstream`
- `protocol = "http"|"ws"`：必须提供 `upstream`，不能提供 `remote_addr`
- `upstream` 必须是合法 URL，`http` 协议仅允许 `http://` 或 `https://` scheme，`ws` 协议仅允许 `ws://` 或 `wss://` scheme
- `mode` 字段：解析时忽略，输出 warn 日志

## 协议行为

### TCP（简化）

- 删除 `Mode` 字段和 Host 头重写逻辑
- 始终 `net.Dial("tcp", remoteAddr)` — Go 自动 DNS 解析
- 纯 L4 透传，`io.Copy` 双向转发
- 需要 Host 头处理时应使用 `http` 协议

### UDP（不变）

- 行为与现有实现一致
- 无 `mode` 字段影响

### HTTP 反向代理

数据流：
```
客户端 → rproxy:8080 (明文 HTTP) → rproxy 发起 TLS → https://google.com
```

实现：基于 `net/http/httputil.ReverseProxy`

```go
type HTTPProxy struct {
    Name      string
    LocalAddr string
    Upstream  string
    server    *http.Server
    connCount atomic.Int64
}
```

行为：
- `ReverseProxy.Director` 重写请求：设置 `req.URL.Scheme`、`req.URL.Host`、`req.Host` 为 upstream 的 scheme/host
- 如果 upstream URL 含路径前缀（如 `https://example.com/api`），客户端路径拼接到该前缀后
- `https://` upstream 自动 TLS，`http://` upstream 明文连接
- 响应流式回传，不缓存
- 自动处理 hop-by-hop 头（`Connection`、`Transfer-Encoding` 等）
- 请求路径保持客户端原始路径（如 `GET /search?q=test`），仅改写 scheme/host/host-header

### WebSocket 反向代理

数据流：
```
客户端 WS → rproxy:9090 (ws://) → rproxy 发起 WSS → wss://echo.example.com/ws
```

实现：基于 `nhooyr.io/websocket`

```go
type WSProxy struct {
    Name      string
    LocalAddr string
    Upstream  string
    server    *http.Server
    connCount atomic.Int64
}
```

行为：
- 接受客户端 WS 升级请求
- 向 upstream URL 拨号建立 WS/WSS 连接
- 路径处理与 HTTP 一致：upstream 无路径时保留客户端路径；upstream 含路径前缀时，客户端路径拼接到前缀后（如 upstream `wss://example.com/ws` + 客户端 `/chat` → `wss://example.com/ws/chat`）
- `wss://` 自动 TLS，`ws://` 明文
- 使用 `websocket.Proxy()` 双向转发消息
- 消息类型透传（text/binary）
- 客户端原始查询参数透传

## 配置结构体变更

```go
type Rule struct {
    Name       string   `toml:"name"`
    LocalAddr  string   `toml:"local_addr"`
    RemoteAddr string   `toml:"remote_addr"`  // L4 协议
    Upstream   string   `toml:"upstream"`      // L7 协议
    Protocol   string   `toml:"protocol"`      // "tcp" | "udp" | "http" | "ws"
    Mode       string   `toml:"mode"`          // 向后兼容，忽略 + warn
    Plugins    []string `toml:"plugins"`
}
```

## Daemon 变更

`addRule()` 根据 `protocol` 创建对应引擎：

| protocol | 引擎 | 文件 |
|----------|------|------|
| tcp | `TCPProxy` | `internal/proxy/tcp.go` |
| udp | `UDPProxy` | `internal/proxy/udp.go` |
| http | `HTTPProxy` | `internal/proxy/http.go` |
| ws | `WSProxy` | `internal/proxy/ws.go` |

`RuleInfo.Proxy` 接口需扩展：

```go
type Proxy interface {
    Serve(ctx context.Context, listener net.Listener) error
    Close() error
    ConnCount() int64
}
```

`TCPProxy`、`UDPProxy`、`HTTPProxy`、`WSProxy` 均实现此接口。

## CLI 变更

`add` 命令：

```
rproxy add <name> --local addr --remote addr --proto tcp|udp
rproxy add <name> --local addr --upstream url --proto http|ws
```

- 新增 `--upstream` 标志
- `--proto` 可选值扩展为 `tcp|udp|http|ws`
- 验证：`--proto http|ws` 时必须提供 `--upstream`，不能提供 `--remote`
- `--mode` 标志：保留但忽略 + warn

`list` 命令输出扩展：

- L4 规则显示 `remote_addr`
- L7 规则显示 `upstream`

## IPC 变更

`IPCMessage` 新增字段：

```go
type IPCMessage struct {
    Type      string `json:"type"`
    Name      string `json:"name,omitempty"`
    LocalAddr string `json:"local_addr,omitempty"`
    RemoteAddr string `json:"remote_addr,omitempty"`
    Upstream  string `json:"upstream,omitempty"`    // 新增
    Protocol  string `json:"protocol,omitempty"`
}
```

`RuleDTO` 新增字段：

```go
type RuleDTO struct {
    Name       string `json:"name"`
    LocalAddr  string `json:"local_addr"`
    RemoteAddr string `json:"remote_addr,omitempty"`
    Upstream   string `json:"upstream,omitempty"`    // 新增
    Protocol   string `json:"protocol"`
    ConnCount  int64  `json:"conn_count"`
}
```

## 错误处理

- upstream URL 解析失败：daemon 启动失败，返回明确错误
- TLS 握手失败：返回 502 Bad Gateway，记录日志
- upstream 连接拒绝：返回 502 Bad Gateway
- WS 升级失败：关闭客户端连接，记录日志
- 配置验证失败：与现有行为一致

## 测试策略

- **单元测试**：config 解析新字段、URL 验证规则、upstream scheme 校验
- **集成测试 HTTP**：启动 HTTPProxy，用 httptest.Server 模拟上游，验证 Host 头、路径转发、TLS
- **集成测试 WS**：启动 WSProxy，用 websocket 测试服务器模拟上游，验证双向消息转发
- **集成测试 TCP 简化**：验证域名自动解析、mode 字段忽略
- **并发测试**：多连接同时通过 HTTPProxy/WSProxy 转发

## 目录结构变更

```
internal/proxy/
├── tcp.go        # 简化：删除 Mode、Host 重写
├── udp.go        # 不变
├── http.go       # 新增：HTTP 反向代理引擎
└── ws.go         # 新增：WebSocket 反向代理引擎
```

## 不做的事

- 不实现 upstream 负载均衡（轮询/加权/ip_hash/least_conn）
- 不实现基于路径的路由分流
- 不实现 TLS 服务端（rproxy 不监听 TLS）
- 不实现 HTTP/2 或 HTTP/3
- 不实现连接池优化
- 不实现健康检查
