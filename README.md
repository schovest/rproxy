<p align="center">
  <img src="assets/logo/rproxy.svg" width="104" height="104" alt="rproxy logo">
</p>

# rproxy

跨平台反向代理工具，支持 TCP、UDP、HTTP、WebSocket 四种协议转发。单二进制、零依赖，带 CLI 和 Web UI。

[![Release](https://img.shields.io/github/v/release/schovest/rproxy?style=flat-square)](https://github.com/schovest/rproxy/releases)
[![License: MIT](https://img.shields.io/github/license/schovest/rproxy?style=flat-square)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go)](https://go.dev)

---

## 安装

### 一键安装 / 升级

```bash
curl -fsSL https://raw.githubusercontent.com/schovest/rproxy/main/scripts/install.sh | sh
```

自动检测最新版本，下载对应平台的二进制到 `~/.local/bin/rproxy`。再次运行即为升级——已是最新版则自动跳过。

### 手动下载

前往 [Releases](https://github.com/schovest/rproxy/releases) 页面，选择对应平台的二进制文件：

| 文件 | 平台 |
|------|------|
| `rproxy-linux-amd64` | Linux x86_64 |
| `rproxy-linux-arm64` | Linux ARM64 |
| `rproxy-darwin-amd64` | macOS Intel |
| `rproxy-darwin-arm64` | macOS Apple Silicon |
| `rproxy-windows-amd64.exe` | Windows x86_64 |
| `rproxy-windows-arm64.exe` | Windows ARM64 |
| `rproxy-desktop-windows-amd64.zip` | Windows x86_64 桌面应用（含启动器） |
| `rproxy-desktop-windows-arm64.zip` | Windows ARM64 桌面应用（含启动器） |
| `rproxy-desktop-linux-amd64.tar.gz` | Linux x86_64 桌面应用（含启动器） |
| `rproxy-desktop-darwin-amd64.zip` | macOS Intel 桌面应用（含启动器与 `.app`） |
| `rproxy-desktop-darwin-arm64.zip` | macOS Apple Silicon 桌面应用（含启动器与 `.app`） |

桌面版全部以压缩包形式发布，包内固定包含启动器 `launch`（Windows 为
`launch.exe`）与桌面程序（Windows/Linux 为 `rproxy-desktop`，macOS 为
`rproxy.app`）。解压后双击或运行 `launch` 即可，它会启动同目录下的桌面程序：

- **Windows**：双击 `launch.exe`。部分机器的 Explorer Shell 会静默拦截新构建的
  `rproxy-desktop.exe`（终端、`cmd start` 都能正常启动），`launch.exe` 通过
  CreateProcess 拉起主程序，可绕过该问题；找不到主程序时会弹出提示框。
- **Linux**：`./launch`。桌面版需要系统已安装 GTK4 与 WebKitGTK 6.0 运行库。
- **macOS**：运行 `launch`，或直接打开 `rproxy.app`。`.app` 为未签名版本，
  首次启动请右键 →「打开」。

Windows 与 macOS 的桌面程序都内嵌了 rproxy 图标。

```bash
chmod +x rproxy
sudo mv rproxy /usr/local/bin/
```

### 注册为系统服务

Linux（systemd）：

```bash
sudo rproxy service register -c /etc/rproxy/config.toml
# 用户级服务（无需 sudo）
rproxy service register --user -c ~/.config/rproxy/config.toml
```

该命令会生成 systemd unit（默认执行 `rproxy run --webui`），
然后 `daemon-reload`、`enable` 并启动服务。后续管理：

```bash
sudo rproxy service status
sudo rproxy service unregister
```

常用参数：

| 参数 | 说明 |
|------|------|
| `--listen ADDR` | Web UI 监听地址，默认 `localhost:9528` |
| `--no-start` | 只 enable，不立即启动 |
| `--force` | 覆盖内容不同的已有 unit |
| `--dry-run` | 打印 unit 和将执行的命令，不做任何修改 |
| `--name NAME` | 服务名，默认 `rproxy` |

> `service` 系列只管理系统服务定义，不会复制二进制或创建配置文件。
> 请先确认配置文件和二进制位于目标路径。systemd 作用域默认配置为
> `/etc/rproxy/config.toml`，用户作用域为
> `~/.config/rproxy/config.toml`。

Windows（nssm）需要先把 `nssm.exe` 加入 PATH、放到 `rproxy.exe` 同目录，
或通过 `--nssm PATH` 指定，然后以管理员身份运行：

```powershell
rproxy service register --config C:\ProgramData\rproxy\config.toml
rproxy service status
rproxy service unregister
```

---

## 功能特性

- **四协议支持** — TCP/UDP (L4 透传) + HTTP/WS (L7 反向代理)
- **运行时管理** — 无需重启，动态增删、暂停、恢复转发规则
- **Web UI** — Svelte 5 图形界面，实时日志流、连接统计、规则管理
- **系统服务** — 一条命令注册为 systemd（Linux）或 nssm（Windows）服务
- **透明反代** — Referer/Origin/Location/Set-Cookie 自动改写，X-Forwarded-For 原样透传
- **桌面模式** — 支持 Wails v3 原生窗口（可选）
- **IPC 控制** — JSON-line TCP 协议，CLI 与守护进程通信
- **插件接口** — `OnConnect` / `OnData` / `OnClose` 钩子，可扩展
- **内置日志** — 环形缓冲区 (1000 条) + 发布/订阅实时推送
- **跨平台** — Linux / macOS / Windows，amd64 + arm64

## 快速开始

### 前置要求

- Go 1.26+
- (可选) Node.js `^20.19.0` 或 `>=22.12.0`（Vite 8 要求）— 构建 Web UI 前端
- (可选) [Wails v3 CLI](https://wails.io/) — 桌面模式开发/构建

### 编译

```bash
# 当前平台（服务端 + 桌面端）
go build -o rproxy ./cmd/rproxy/
make build

# 全部平台交叉编译（服务端 + 纯 Go 桌面目标）
make allarch

# 单独平台（服务端 / 桌面端）
make linux-server
make windows-desktop
make darwin-desktop
```

构建产物输出到 `build/` 目录，命名规则同[下载安装](#手动下载)。版本和 commit 通过 `-ldflags` 注入：

```bash
VERSION=$(git describe --tags --dirty --always)
COMMIT=$(git rev-parse --short HEAD)
go build -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT" -o rproxy ./cmd/rproxy/
```

桌面发布包（每个架构一个压缩包，包内固定为 `launch` + 桌面程序）：

```bash
make windows-desktop-package   # rproxy-desktop-windows-{amd64,arm64}.zip
make linux-desktop-package     # rproxy-desktop-linux-<arch>.tar.gz（需本机能构建 Linux 桌面版）
make darwin-desktop-package    # rproxy-desktop-darwin-<arch>.zip（需在 macOS 上执行）
make desktop-packages          # 生成本机可构建的全部桌面包
```

### 构建前端

```bash
# 仅构建前端资源（不需要 Wails）
make build-frontend
# 等价于: cd frontend && npm run build

# Wails 桌面模式构建（需要 wails3 CLI）
make build-ui

# Wails 桌面模式开发
make dev-ui

# Web-only 模式开发（需要 wails3 CLI）
make dev-ui-server
```

### 测试

```bash
make test          # go test -count=1 ./...
make test-race     # go test -race -count=1 ./...
make vet           # go vet ./...
```

## 使用方法

### 1. 编写配置文件

复制示例配置：

```bash
cp config.example.toml config.toml
```

编辑 `config.toml`：

```toml
[server]
control_addr = "0.0.0.0:9527"   # IPC 控制地址
pid_file = "/tmp/rproxy.pid"     # PID 文件（CLI 自动发现守护进程）

# TCP 转发（域名自动解析）
[[rules]]
name = "ssh-proxy"
local_addr = "0.0.0.0:2222"
remote_addr = "192.168.1.100:22"
protocol = "tcp"

# UDP 转发
[[rules]]
name = "dns-forward"
local_addr = "0.0.0.0:5353"
remote_addr = "8.8.8.8:53"
protocol = "udp"

# HTTP 反向代理（本地明文 -> 远端 HTTPS）
[[rules]]
name = "google-proxy"
local_addr = "0.0.0.0:8080"
upstream = "https://www.google.com"
protocol = "http"

# WebSocket 反向代理（本地 WS -> 远端 WSS）
[[rules]]
name = "ws-proxy"
local_addr = "0.0.0.0:9090"
upstream = "wss://echo.example.com/ws"
protocol = "ws"
```

### 2. 启动

```bash
# 纯 CLI 守护进程（IPC 控制，无 Web UI）
./rproxy run -c config.toml

# 守护进程 + Web UI（同时开启 IPC 控制与 PID 文件）
./rproxy run --webui --listen 0.0.0.0:9528 -c config.toml

# 桌面窗口（仅 desktop 构建）
./rproxy run --gui -c config.toml
```

守护进程在前台运行，监听配置中的本地端口和 IPC 控制端口；`--webui`
模式还会在 `--listen`（默认 `localhost:9528`）提供 Web UI。按 `Ctrl+C`
发送 SIGINT 优雅关闭。

> `--webui` 与 `--gui` 互斥；`--listen` 需要配合 `--webui` 或 `--gui` 使用。

### 3. CLI 命令

守护进程运行后，使用 CLI 命令管理：

```bash
# 查看所有规则
./rproxy list

# 查看守护进程状态
./rproxy status

# 添加 TCP 规则
./rproxy add my-ssh --local 127.0.0.1:3333 --remote 10.0.0.1:22 --proto tcp

# 添加 HTTP 规则
./rproxy add my-api --local 127.0.0.1:9000 --upstream https://api.example.com --proto http

# 暂停规则
./rproxy remove my-ssh
```

CLI 通过读取 PID 文件自动发现守护进程的 IPC 地址。如果 PID 文件不可用，默认连接 `127.0.0.1:9527`。

### 4. 启动 Web UI / 桌面模式

```bash
# 浏览器访问（守护进程 + Web UI）
./rproxy run --webui --listen 0.0.0.0:9528 -c config.toml

# 原生窗口（需 desktop 构建：go build -tags desktop）
./rproxy run --gui -c config.toml
```

浏览器打开 `http://<host>:9528` 即可使用 Web UI，包含：

- **规则管理** — 增删、暂停、恢复规则，支持搜索和协议过滤
- **监控面板** — 实时连接数、流量统计
- **日志查看** — 实时日志流，按级别/规则/关键词过滤
- **系统设置** — 守护进程信息、配置导入导出、主题切换

## 配置详解

### `[server]` 段

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `control_addr` | `127.0.0.1:9527` | IPC 控制地址，CLI 和 UI 通过此地址与守护进程通信 |
| `pid_file` | `/tmp/rproxy.pid` | PID 文件路径，写入进程 PID 和控制地址，用于 CLI 自动发现 |
| `auth_username` | 空（关闭） | Web API 用户名；设置后非回环地址需登录，见「远程访问与认证」 |
| `auth_password` | 空（关闭） | Web API 密码，必须与 `auth_username` 同时设置 |

### `[[rules]]` 段

| 字段 | 必填 | 说明 |
|------|------|------|
| `name` | 是 | 规则名称，全局唯一 |
| `local_addr` | 是 | 本地监听地址，如 `0.0.0.0:8080` |
| `protocol` | 是 | 协议：`tcp` / `udp` / `http` / `ws` |
| `remote_addr` | L4 必填 | 远端目标地址（TCP/UDP），如 `192.168.1.1:22`，支持域名 |
| `upstream` | L7 必填 | 上游 URL（HTTP/WS），如 `https://example.com` 或 `wss://ws.example.com` |
| `rewrite_referer` | HTTP/WS，默认 `true` | Referer host 与代理 host 一致时改写为上游 origin |
| `rewrite_origin` | HTTP/WS，默认 `true` | Origin 与代理 origin 一致时改写为上游 origin |
| `rewrite_location` | HTTP，默认 `true` | 上游 Location 改写为当前代理 origin |
| `rewrite_cookie` | HTTP/WS，默认 `true` | Set-Cookie Domain/Secure 适配代理 origin（WS 为握手响应 Cookie） |
| `forward_ws_headers` | WS，默认 `true` | 转发 WS 握手头并协商子协议 |

**验证规则：**
- TCP/UDP：必须指定 `remote_addr`，不能指定 `upstream`
- HTTP/WS：必须指定 `upstream`（合法 URL + 正确 scheme），不能指定 `remote_addr`
- `mode` 字段已废弃（忽略并打印警告）

### 透明反代（HTTP/WS）

每条 HTTP/WS 规则都有一组“透明反代”开关，默认全部开启，也可以在 Web UI
的规则编辑弹窗中逐项切换。目标是让上游以为请求直接来自浏览器，让浏览器
以为服务就部署在代理地址上：

| 字段 | 默认 | 行为 |
|------|------|------|
| `rewrite_referer` | `true` | Referer 的 host 与访问代理时的 host 一致时，替换为上游 `scheme://host`，保留 path/query |
| `rewrite_origin` | `true` | Origin 与代理 origin 一致时替换为上游 origin；外部 Origin 和 `null` 不改 |
| `rewrite_location` | HTTP，`true` | 响应 Location 指向上游 host 时，改写为当前访问的 `scheme://host` |
| `rewrite_cookie` | HTTP/WS，`true` | `Set-Cookie` 的 Domain 改为代理 host；代理是 IP/localhost 时移除 Domain；按访问协议增删 Secure（WS 为握手响应 Cookie） |
| `forward_ws_headers` | WS，`true` | 转发客户端 WS 握手头（Cookie、Authorization、Referer、Origin 等），并转发/回显子协议 |

示例：代理 `http://127.0.0.1:80` → `https://baidu.com`

- 浏览器请求 `http://127.0.0.1:80/redirect?test=1`；
- 上游收到 `Referer: https://baidu.com/...`、`Origin: https://baidu.com`；
- 上游返回 `Location: https://baidu.com/redirect?test=1`；
- 浏览器收到 `Location: http://127.0.0.1:80/redirect?test=1`。

`X-Forwarded-For`、`X-Forwarded-Host`、`X-Forwarded-Proto`、`Forwarded`
改为**原样透传**，不会再自动追加客户端 IP。公开 origin 由请求的 `Host`
和连接是否 TLS 推导。

> 只改写与代理/上游地址匹配的 header；外部域名（CDN、第三方 CORS）不会被
> 改写。若 rproxy 部署在 TLS 终止代理之后，Location 的 scheme 按 rproxy
> 实际收到的连接判断，可能显示为 `http`。

## 协议说明

### TCP (L4)

透明字节流转发。接受本地连接，建立到 `remote_addr` 的远端连接，双向 `io.Copy` 转发。`remote_addr` 中的域名由 Go `net.Dial` 自动解析。

### UDP (L4)

数据包转发。每个客户端源地址对应一个独立的上游会话，上游响应按源地址路由回客户端。上游读取超时 60 秒，超时后清理会话。

### HTTP (L7)

基于 `net/http/httputil.ReverseProxy` 的反向代理。本地明文 HTTP 监听，转发到 `upstream` 指定的 URL（支持 `http://` 和 `https://`）。自动重写 Host 头和请求路径。

### WebSocket (L7)

基于 `nhooyr.io/websocket` 的反向代理。接受本地 `ws://` 连接，代理到远端 `ws://` 或 `wss://` 端点，双向消息中继。

## IPC 协议

守护进程通过 TCP 上的 JSON-line 协议接受控制命令。每条消息一行 JSON，响应也是一行 JSON。

### 请求格式

```json
{"type": "<command>", "name": "...", "local_addr": "...", "remote_addr": "...", "upstream": "...", "protocol": "..."}
```

### 响应格式

```json
{"type": "ok|error", "message": "...", "data": {...}}
```

### 支持的命令

| type | 说明 | 请求参数 |
|------|------|----------|
| `ping` | 心跳检测 | — |
| `add` | 添加规则 | `name`, `local_addr`, `protocol`, `remote_addr` 或 `upstream` |
| `remove` | 删除规则 | `name` |
| `list` | 列出所有规则 | — |
| `status` | 守护进程状态 | — |
| `pause` | 暂停规则 | `name` |
| `resume` | 恢复规则 | `name` |
| `stats` | 获取统计 | — |

### 手动示例

```bash
echo '{"type":"ping"}' | nc 127.0.0.1 9527
# {"type":"ok","message":"pong"}

echo '{"type":"add","name":"test","local_addr":"0.0.0.0:9999","remote_addr":"1.2.3.4:80","protocol":"tcp"}' | nc 127.0.0.1 9527
# {"type":"ok","message":"rule added"}

echo '{"type":"list"}' | nc 127.0.0.1 9527
# {"type":"ok","data":[...]}
```

## HTTP API (Web UI)

Web UI 模式下，所有 API 方法统一为：

```
POST /api/{Service}/{Method}
Content-Type: application/json
Body: JSON 数组，依次是该方法的**位置参数**
Response: {"result": <值>} 成功，{"error": "<消息>"} 失败
```

`Content-Type` 必须是 `application/json`（否则返回 415），API 不发送 CORS 头，
只能从同源的 Web UI 调用。

| 服务 | 方法 | 说明 |
|------|------|------|
| RuleService | `ListRules` | 列出所有规则 |
| RuleService | `AddRule` | 添加规则 |
| RuleService | `UpdateRule` | 修改规则（第一个参数是原名） |
| RuleService | `RemoveRule` | 删除规则 |
| RuleService | `PauseRule` | 暂停规则 |
| RuleService | `ResumeRule` | 恢复规则 |
| StatsService | `GetStats` | 获取统计数据 |
| LogService | `GetLogs` | 获取日志 |
| SystemService | `GetStatus` | 系统状态 |
| SystemService | `Shutdown` | 停止守护进程 |
| SystemService | `ExportConfig` | 导出配置 |
| SystemService | `ImportConfig` | 导入配置 |
| SystemService | `GetProxyConfig` / `SetProxyConfig` | 读取/设置全局上游代理 |
| — | `GET /ws` | WebSocket 事件流（`log:entry` / `rules:changed` / `stats:update`） |

### API 请求体示例

添加规则（参数顺序见 `internal/ui/bindings.go`）：

```bash
curl -X POST http://localhost:9528/api/RuleService/AddRule \
  -H "Content-Type: application/json" \
  -d '["test","0.0.0.0:9999","1.2.3.4:80","","tcp","",true,true,true,true,true]'
```

删除规则：

```bash
curl -X POST http://localhost:9528/api/RuleService/RemoveRule \
  -H "Content-Type: application/json" \
  -d '["test"]'
```

## 远程访问与认证

面板默认只建议监听回环地址。确需在局域网 / VPN 内访问（`--listen 0.0.0.0:9528`）时，
在配置里设置用户名密码即可开启 JWT 认证：

```toml
[server]
auth_username = "admin"
auth_password = "change-me"
```

行为：

| 来源地址 | 不带令牌 | 带有效令牌 |
|----------|----------|------------|
| `127.0.0.1` / `::1`（本机、桌面窗口、CLI 代理） | 放行 | 放行 |
| 其他地址（局域网、VPN、容器网段） | `401` | 放行 |
| 静态页面 `/`（HTML/JS/CSS） | 放行 | 放行 |

- 登录：`POST /api/SystemService/Login`，body `["用户名","密码"]`，返回
  `{"result":{"token":"...","expires_at":<unix>,"username":"..."}}`。
  之后所有 API 请求带 `Authorization: Bearer <token>`；`/ws` 无法设置请求头，
  改用 `ws://host/ws?token=<token>`（浏览器前端会自动这样连）。
- 令牌是 HS256 JWT，**签名密钥每次启动随机生成**，所以重启后旧令牌全部失效，
  前端会回到登录页。默认有效期 12 小时。修改密码需要重启进程。
- 连续 5 次密码错误会锁定该来源 IP 30 秒（返回 `429`）。
- `auth_username` / `auth_password` 必须成对设置，只设一个会启动失败。
- 两个都留空时认证关闭，非回环访问保持开放（启动日志会告警）。这种情况下请自行
  用反向代理或防火墙限制来源。
- 凭据不会被 `ExportConfig` 导出，也不会回传给前端。
- API 只接受 `Content-Type: application/json` 且不返回 CORS 头，所以别的网页无法
  跨站调用控制面；认证令牌只从同源页面提交。

## 项目结构

```
rproxy/
├── cmd/rproxy/
│   ├── main.go                  # 统一 CLI 入口（run/add/service/...）
│   ├── service.go               # service register/unregister/status
│   ├── desktop_run.go           # run --gui（desktop 构建）
│   └── server_run.go            # GUI 模式提示（server 构建）
├── internal/
│   ├── brand/icon.png           # 应用图标（嵌入二进制）
│   ├── config/config.go         # TOML 配置解析与规则验证
│   ├── daemon/
│   │   ├── daemon.go            # 核心运行时：规则生命周期、统计、插件
│   │   ├── control.go           # IPC + PID 文件生命周期
│   │   └── ipc.go               # IPC 服务端/客户端（JSON-line TCP）
│   ├── service/                 # 系统服务管理
│   │   ├── systemd.go           # Linux systemd
│   │   └── nssm.go              # Windows nssm
│   ├── logger/
│   │   ├── logger.go            # 分级日志器
│   │   └── ring.go              # 环形缓冲区 + 发布/订阅
│   ├── plugin/plugin.go         # 插件接口与链式调用
│   ├── proxy/
│   │   ├── tcp.go               # TCP 代理引擎
│   │   ├── udp.go               # UDP 代理引擎
│   │   ├── http.go              # HTTP 反向代理引擎
│   │   ├── ws.go                # WebSocket 代理引擎
│   │   └── stats.go             # 原子计数器（连接数、字节数）
│   └── ui/
│       ├── app.go               # UI 应用：资源嵌入、配置解析
│       ├── app_desktop.go       # 桌面模式 (build tag: desktop)
│       ├── app_server.go        # Web 模式 (build tag: !desktop)
│       ├── bindings.go          # Go 服务暴露给前端
│       ├── events.go            # 事件常量
│       ├── webserver.go         # HTTP API + WebSocket 日志流
│       └── frontend/dist/       # 嵌入的前端构建产物
├── frontend/                    # Svelte 5 前端源码
│   ├── src/
│   │   ├── App.svelte           # 根布局
│   │   ├── components/          # UI 组件
│   │   ├── lib/
│   │   │   ├── api.ts           # API 层（Wails 绑定 / HTTP fetch）
│   │   │   ├── theme.ts         # 主题切换
│   │   │   └── stores/          # Svelte stores
│   │   └── routes/              # 页面组件
│   ├── package.json
│   └── vite.config.ts
├── assets/logo/                 # Logo 源文件、ICO/ICNS 与 PNG 图标
├── config.example.toml          # 示例配置
├── Makefile                     # 构建脚本
├── go.mod
└── go.sum
```

## 依赖

### Go 直接依赖

| 包 | 用途 |
|----|------|
| `github.com/BurntSushi/toml` | TOML 配置解析 |
| `github.com/spf13/cobra` | CLI 框架 |
| `nhooyr.io/websocket` | WebSocket 代理 + UI 实时日志 |
| `github.com/wailsapp/wails/v3` | 桌面 UI 框架（间接依赖，仅桌面模式需要） |

### 前端依赖

| 包 | 用途 |
|----|------|
| `svelte ^5.55` | UI 框架 |
| `tailwindcss ^4.3` | CSS 框架 |
| `vite ^8.0` | 构建工具 |
| `@wailsio/runtime ^3.0` | Wails JS 运行时（桌面模式） |

## Makefile 速查

| 目标 | 说明 |
|------|------|
| `make` / `make all` | 交叉编译全部 6 个平台 |
| `make build` | 编译当前平台 |
| `make linux` | Linux amd64 + arm64 |
| `make windows` | Windows amd64 + arm64 |
| `make darwin` | macOS amd64 + arm64 |
| `make test` | 运行测试 |
| `make test-race` | 竞态检测测试 |
| `make vet` | 静态分析 |
| `make build-frontend` | 构建前端资源 |
| `make install` | 安装二进制、hicolor 图标与 .desktop（Linux） |
| `make darwin-app` | 把桌面二进制打包为 macOS `.app`（需在 macOS 上执行） |
| `make launcher` | 构建全部平台 `launch` 启动器 |
| `make windows-desktop-package` | 生成 Windows 桌面压缩包（`launch.exe` + `rproxy-desktop.exe`） |
| `make linux-desktop-package` | 生成 Linux 桌面压缩包（`launch` + `rproxy-desktop`） |
| `make darwin-desktop-package` | 生成 macOS 桌面压缩包（`launch` + `rproxy.app`，需 macOS） |
| `make desktop-packages` | 生成本机可构建的全部桌面压缩包 |
| `make icons` | 从 `assets/logo/rproxy.svg` 重新生成全部图标 |
| `make winres` | 重新生成 Windows `.syso`（图标 + 版本信息） |
| `make build-ui` | Wails 桌面模式构建 |
| `make build-ui-server` | Wails Web 模式构建 |
| `make dev-ui` | Wails 桌面开发模式 |
| `make dev-ui-server` | Wails Web 开发模式 |
| `make clean` | 清理构建产物 |

## 许可证

[MIT](LICENSE)
