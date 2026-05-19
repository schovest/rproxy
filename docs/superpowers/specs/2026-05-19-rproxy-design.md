# Rproxy 设计规格

**日期**: 2026-05-19
**状态**: 已确认

## 概述

Rproxy 是一个纯 Go 实现的跨平台反向代理工具。客户端部署在需要穿透的网络中，将本地端口流量透明转发到远程服务。支持 L4 TCP/UDP 转发，并通过可选插件机制实现协议感知增强。

## 核心约束

- 仅客户端安装，远程端无需部署任何组件
- Go 实现，跨平台 Windows/Linux
- 不依赖 nginx（全部自实现，便于版本迭代）
- goroutine-per-connection 并发模型

## 架构

```
┌─────────────────────────────────────────────────┐
│                   rproxy CLI                     │
│  run / add / remove / list / status             │
└──────────────────────┬──────────────────────────┘
                       │ 本地 TCP (127.0.0.1:9527)
┌──────────────────────▼──────────────────────────┐
│                  Daemon (核心进程)                │
│  ┌─────────────┐  ┌──────────────────────────┐  │
│  │ IPC Server  │  │      Rule Manager        │  │
│  │ (tcp ctrl)  │──│  增删改查运行时规则        │  │
│  └─────────────┘  └──────────┬───────────────┘  │
│                              │                   │
│  ┌───────────────────────────▼───────────────┐  │
│  │            Proxy Engine                   │  │
│  │  ┌─────────┐           ┌─────────┐        │  │
│  │  │ TCP LSN │           │ UDP LSN │        │  │
│  │  └────┬────┘           └────┬────┘        │  │
│  │       │                     │              │  │
│  │  ┌────▼─────────────────────▼──────────┐  │  │
│  │  │     Plugin Pipeline (可选)           │  │  │
│  │  │  OnConnect → OnData → OnClose      │  │  │
│  │  └────────────────┬───────────────────┘  │  │
│  │                   │                      │  │
│  │  ┌────────────────▼───────────────────┐  │  │
│  │  │     Upstream Dialer + io.Copy      │  │  │
│  │  └────────────────────────────────────┘  │  │
│  └──────────────────────────────────────────┘  │
└─────────────────────────────────────────────────┘
```

## 组件说明

### CLI (cmd/rproxy/)

基于 cobra 库，提供以下命令：

- `rproxy run [-c config.toml]` — 启动 daemon，支持 `--foreground` 前台运行
- `rproxy add <name> --local addr --remote addr --proto tcp|udp [--plugin name]` — 添加规则
- `rproxy remove <name>` — 删除规则
- `rproxy list` — 列出所有规则（含运行状态）
- `rproxy status` — daemon 运行状态（uptime、连接数）

CLI 通过本地 TCP (127.0.0.1:9527) 与 daemon 通信，使用简单的 JSON 行协议。

**发现机制**：daemon 启动时将控制地址写入 pidfile，CLI 读取 pidfile 获取控制地址后连接。

### 转发模式：IP 转发 vs 域名转发

Rproxy 区分两种转发模式，解决远程 nginx vhost 路由问题：

| 模式 | remote_addr | 行为 | 用途 |
|------|------------|------|------|
| `ip` | 纯 IP（如 `1.2.3.4:80`） | 直接 TCP 连接到该 IP，不做 DNS 解析 | 纯 L4 透传，访问 `curl http://1.2.3.4:80` |
| `domain` | 域名（如 `example.com:80`） | DNS 解析域名后连接，HTTP Host header 保持域名 | 远程 nginx 根据 Host header 正确匹配 vhost |

**核心区别**：域名模式下，客户端 curl 请求中的 `Host: example.com` 原封不动到达远程 nginx，nginx 能根据 Host 匹配正确的虚拟主机，避免因 IP 直连导致返回默认 vhost 内容。

**自动检测**：配置加载时，解析 `remote_addr` 的 host 部分——是 IP 则默认为 `ip` 模式，是域名则默认为 `domain` 模式。可手动指定 `mode` 覆盖。

### Config (internal/config/)

TOML 配置文件格式：

```toml
[server]
control_addr = "127.0.0.1:9527"
pid_file = "/tmp/rproxy.pid"

# IP 转发：直接连 IP，纯 L4
[[rules]]
name = "direct-ip"
local_addr = "127.0.0.1:8080"
remote_addr = "192.168.1.100:80"
protocol = "tcp"
mode = "ip"

# 域名转发：DNS 解析后连接，保持 Host header
[[rules]]
name = "domain-web"
local_addr = "127.0.0.1:8081"
remote_addr = "example.com:80"
protocol = "tcp"
mode = "domain"

# mode 可省略，自动检测
[[rules]]
name = "dns-forward"
local_addr = "127.0.0.1:5353"
remote_addr = "8.8.8.8:53"
protocol = "udp"
```

### Daemon (internal/daemon/)

守护进程核心，负责：
- 加载配置文件，初始化转发规则
- 启动 IPC 控制服务器，监听 `control_addr`
- 处理 CLI 的增删改查请求
- 优雅关闭：收到 SIGINT/SIGTERM 时关闭所有 listener，等待现有连接完成后退出

### Proxy Engine (internal/proxy/)

- **TCP IP 转发**：`net.Dial("tcp", "1.2.3.4:80")` 直接连接，不解析 DNS，纯 L4 字节流双向 `io.Copy`
- **TCP 域名转发**：`net.Dial("tcp", "example.com:80")` 由 Go net 库解析 DNS 后连接。客户端发送的 `Host: example.com` 原样到达远程 nginx，确保 vhost 匹配正确
- **UDP 转发**：`net.ListenUDP` → 单 goroutine 读本地 UDP 包，记录 client addr，异步写上游 UDP 响应并回传
- **连接追踪**：维护连接计数器，供 status 命令查询
- **超时**：可配置空闲超时，默认无超时（纯转发，尊重上层协议自身的超时）

### Plugin (internal/plugin/)

插件接口定义：

```go
type Plugin interface {
    Name() string
    OnConnect(local, remote net.Addr) error
    OnData(direction string, data []byte) ([]byte, error)
    OnClose(local, remote net.Addr, err error)
}
```

内置插件（后续迭代）：
- `http-host-rewrite` — 改写 HTTP Host header
- `tls-sni` — 根据 SNI 路由到不同后端
- `log` — 连接/数据日志

## 目录结构

```
rproxy/
├── cmd/rproxy/
│   └── main.go              # CLI 入口
├── internal/
│   ├── config/
│   │   └── config.go         # TOML 解析
│   ├── daemon/
│   │   ├── daemon.go         # 守护进程主逻辑
│   │   └── ipc.go            # IPC 控制协议
│   ├── proxy/
│   │   ├── tcp.go            # TCP 转发
│   │   └── udp.go            # UDP 转发
│   └── plugin/
│       └── plugin.go         # 插件接口
├── config.example.toml
├── go.mod
└── go.sum
```

## 并发模型

每个转发规则一个 listener goroutine，每个入站连接一个 handler goroutine 处理双向 io.Copy。所有连接通过 context.Context 管理生命周期，daemon 关闭时级联取消。

## 错误处理

- 上游连接失败：立即关闭客户端连接，返回连接拒绝
- 转发中断：关闭双向连接，记录日志
- 配置解析失败：daemon 启动失败，返回明确错误信息
- 端口冲突：启动 listener 时失败，记录错误但不影响其他已运行规则

## 测试策略

- 单元测试：config 解析、plugin 接口
- 集成测试：启动 daemon，用真实 TCP/UDP echo server 验证转发正确性
- 并发测试：多连接同时转发，验证 goroutine 安全性
