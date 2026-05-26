# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Workflow

**所有项目迭代、新功能开发、bug 修复都必须在 git worktree 中进行，禁止直接在 `main` 分支上修改代码。**

开工前调用 `superpowers:using-git-worktrees` skill 创建隔离工作区（优先使用原生 `EnterWorktree` 工具）。这样可以：
- 保持 `main` 干净，便于随时切换上下文 / 紧急修复
- 多任务并行不会互相污染
- 实验性改动失败时可直接丢弃 worktree

仅在以下场景可以直接在 `main` 上动手：
- 修改 `CLAUDE.md`、`README.md`、`CHANGELOG.md` 等纯文档（且改动 trivial）
- 用户明确指示"在 main 上改"

如果发现自己已经在 `main` 上误改了业务代码，先 `git checkout --` 回退，再开 worktree 重做。

## Project Overview

rproxy 是一个多协议反向代理工具，支持 TCP、UDP、HTTP、WebSocket 四种协议的透明代理，带有插件链系统、实时统计、Web UI（Svelte 5）和可选的 Wails v3 桌面模式。配置使用 TOML 格式。当前版本 v1.3.0。

## Build Commands

```bash
make build              # 构建当前平台的 server + desktop 二进制
make build-server       # 仅构建 server 二进制 (默认 build tag)
make build-desktop      # 仅构建 desktop 二进制 (Wails 模式)
make build-frontend     # 构建 Svelte 前端并复制到 embed 位置
make run-web            # 构建并启动 web UI (0.0.0.0:9528)
make test               # 运行所有测试 (go test -count=1 ./...)
make test-race          # 带竞态检测运行测试（见下方"已知问题"）
make vet                # go vet ./...
make clean              # 清理 build/ 目录
```

手动构建：`go build -o rproxy ./cmd/rproxy/` 或 `go build -tags "desktop" -o rproxy-desktop ./cmd/rproxy/`

版本通过 ldflags 注入：`-X main.version=$(VERSION) -X main.commit=$(COMMIT)`。`VERSION` 默认取自 `git describe --tags --dirty`，所以打 tag (`git tag -a vX.Y.Z`) 即可发布新版本。

## Running Tests

```bash
make test                                          # 全部测试
go test -count=1 -run TestTCPProxy ./internal/proxy/  # 单个测试
go test -race -count=1 ./internal/config/             # 单个包 + 竞态检测
```

测试全部使用标准 `testing` 包，无第三方测试框架。测试在相同 package 内，使用真实网络监听（`127.0.0.1:0` 随机端口），不使用 mock。用 `t.TempDir()` 处理临时文件，`context.WithCancel` 管理生命周期。

## Architecture

```
cmd/rproxy/          Cobra CLI 入口，main.go 定义所有子命令；run() 入口在
                     cli_server.go (!desktop) / cli_desktop.go (desktop) 二选一
  ├── !desktop       → main_server.go: 纯 CLI 模式，子命令 run/add/remove/list/status/ui/update
  └── desktop        → main.go 自带 cobra root + cli_desktop.go: Wails 桌面窗口模式

internal/config/     TOML 配置解析与校验，Rule.Enabled 用 *bool 区分缺省(true)与显式 false
internal/daemon/     核心：Daemon 管理 map[string]*RuleInfo，IPC JSON-line TCP 协议
internal/proxy/      四种代理引擎 (TCP/UDP/HTTP/WS) + 原子统计计数器
internal/plugin/     Plugin 接口 + Chain 责任链模式
internal/logger/     全局单例 Default，RingBuffer (1000 条) + pub/sub，可 SetOutput 重定向到文件
internal/ui/         Web UI：app.go (公共) + app_server.go (!desktop) / app_desktop.go (desktop)
                     WebServer 暴露 /api/* (Bindings) 和 /ws (WebSocket 实时事件)
                     Bindings: RuleService / StatsService / LogService / SystemService
frontend/            Svelte 5 + Vite + Tailwind 4，构建产物 embed 到 Go 二进制
                     api.ts 提供 callBinding (HTTP fallback) 和 onEvent (WebSocket 订阅)
```

依赖方向：`cmd → config/daemon/ui → proxy → plugin`，`logger` 无内部依赖。`ui` 同时依赖 `daemon` 和 `logger`。

## Key Design Patterns

- **Build tags**: `desktop` / `!desktop` 条件编译，选择 Wails 桌面窗口或纯 HTTP server
- **Proxy 接口**: 各协议代理导出字段（无构造函数），实现 `Serve(ctx, listener) / Close() / ConnCount() / Stats()` 方法集
- **Plugin 链**: `Plugin` 接口 `OnConnect/OnData/OnClose`，`Chain` 顺序迭代所有插件
- **IPC 协议**: JSON-line over TCP，`IPCServer` 接收命令分发到 Daemon，`IPCClient` 提供类型化方法
- **配置持久化**: `Daemon.saveConfig()` 原子写入（tmp + rename）
- **统计**: `ProxyStats` 使用 `atomic.Int64`，`ProxyStatsSnapshot` 为线程安全值类型
- **并发**: `sync.RWMutex` 保护 map，`sync.WaitGroup` 跟踪 goroutine，`context.Context` 取消传播

## Logging

**所有业务代码必须使用 `internal/logger`，不要直接用 stdlib `log` 或 `fmt.Printf`。** 唯一例外：`internal/ui/app.go:43` 的 `log.Fatal(err)`（go:embed 初始化错误，发生在 logger 系统就绪前），以及 `cmd/rproxy/main.go` 中 list/status 子命令面向用户的表格输出。

API：
- 规则相关：`logger.Infof/Warnf/Errorf/Debugf(rule.Name, format, args...)` — rule 字段是结构化的
- 系统级：`logger.SysInfof/SysWarnf/SysErrorf/SysDebugf(format, args...)` — rule 字段固定 `"system"`
- 级别原则：Info=lifecycle (启动/停止/规则添加)；Warn=per-request/per-connection 错误 (dial 失败、copy error)；Error=系统级失败 (config save 失败、PANIC)

输出路径：
- `logger.Default.out` 默认是 `os.Stdout`
- Desktop 模式：`internal/ui/app_desktop.go` 的 `initFileLog` 调用 `logger.Default.SetOutput(MultiWriter(stdout, rproxy.log))`，所有日志同时进控制台、`~/.cache/rproxy/rproxy.log` (Windows 为 `%APPDATA%/rproxy/rproxy.log`) 和 ring buffer
- Server 模式：不创建日志文件，由 systemd/docker 接管 stdout
- Web UI：所有日志进入 1000 条 ring buffer，前端通过 `/ws` WebSocket 订阅 `log:entry` 事件实时拉取

## Frontend

Svelte 5 应用在 `frontend/`，Vite 构建。产物复制到 `internal/ui/frontend/dist/`，通过 `//go:embed` 嵌入 Go 二进制。桌面模式与 Web 模式都通过 `127.0.0.1:9529/ws` 的 WebSocket 接收实时事件（不使用 Wails event API）。

`frontend/src/lib/api.ts` 提供：
- `callBinding(service, method, ...args)` — HTTP POST 到 `/api/<service>/<method>`
- `onEvent(name, handler) → cleanup` — 模块级 WebSocket 单例订阅，指数退避自动重连 (1s → 30s 上限)

修改前端后需 `make build-frontend` 再 `make build`（或 `make build-server`）。如果 `internal/ui/frontend/dist/` 已有旧产物，Makefile 会跳过重建——必要时先 `rm -rf internal/ui/frontend/dist`。

## Config

TOML 格式，示例见 `config.example.toml`。Rule 的 `remote_addr` 与 `upstream` 互斥（L7 协议用 upstream URL，L4 用 remote_addr）。Protocol 必须是 `tcp|udp|http|ws`。`mode` 字段已弃用。CLI `--control` 可覆盖 `server.control_addr`。

## Error Handling

使用 `fmt.Errorf("context: %w", err)` 风格，冒号分隔的上下文链。

## Known Issues

- **TestUpdateRule 在 `-race` 下失败**：`TCPProxy.Serve` 读 `p.listener` 与 `Close` 写 `p.listener` 存在竞态（`internal/proxy/tcp.go`）。不影响实际运行，`make test`（不带 `-race`）正常通过。修复需在 TCPProxy 上加 mutex 保护 `listener` 字段。

## Release Process

1. 在 `CHANGELOG.md` 顶部新增版本条目（遵循 Keep a Changelog 格式）
2. 更新本文件 `Project Overview` 中的版本号
3. 提交：`git commit -m "docs: bump version to vX.Y.Z"`
4. 打 annotated tag：`git tag -a vX.Y.Z -m "vX.Y.Z — 简述"`
5. 构建：`make build-server` / `make build-desktop`（ldflags 自动从 git tag 取版本）
