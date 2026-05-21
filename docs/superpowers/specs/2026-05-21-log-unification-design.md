# 日志统一化设计

**日期**: 2026-05-21
**主题**: 接通日志查看功能，统一 server/desktop 日志通道
**状态**: 待批准

## 背景

`internal/logger` 包（ring buffer + pub/sub）和前端 LogsPage 已存在，但业务代码全部使用标准库 `log.Printf`，从未调用 `logger.*`，导致：

1. Ring buffer 永远为空 → LogService 返回空数组 → 页面空白
2. WebSocket 已订阅 `logger.Subscribe()`，但永远收不到事件
3. 前端 `api.ts` 的 `onEvent` 是 no-op，即使后端有事件也送不到前端 store
4. Desktop 模式只有 stdlib `log` 写入 rproxy.log，logger 输出不进文件
5. 页面命名"日志告警"具有误导性 —— 当前无任何告警逻辑

## 目标

- **server 模式**：所有日志统一打印到控制台（由 systemd/docker 接管）
- **desktop 模式**：所有日志同时进入 stdout、rproxy.log 文件、前端日志查看页面
- 三个出口内容一致，含规则名上下文与系统级事件
- 重命名"日志告警"→"日志查看"，移除误导性的红色告警徽章

## 非目标

- 不实现真正的告警（阈值、通知、规则引擎）
- 不实现日志轮转 / 持久查询 / 全文检索
- 不引入第三方日志库（zerolog/zap 等）

## 架构总览

```
业务代码 (proxy/daemon/ui/config)
    │
    ▼
logger.Infof/Warnf/Errorf/Debugf   ◄── 唯一日志入口
logger.SysInfof/SysWarnf/SysErrorf
    │
    ▼
┌──────────────┐
│  Logger.log()│
└──────┬───────┘
       │
       ├──► RingBuffer.Push()  ──► Subscribe channels ──► WebSocket ──► 前端 store
       │
       └──► l.out (io.Writer)
                  │
                  ├── server 模式: os.Stdout
                  └── desktop 模式: io.MultiWriter(os.Stdout, rproxy.log)
```

**关键不变量**: 业务代码不再直接使用 stdlib `log`。`logger.Default.out` 在 desktop 启动时被替换为 MultiWriter，server 启动时保持默认 stdout。

## 组件改造

### 1. `internal/logger/logger.go`

新增能力：

- `Logger.SetOutput(w io.Writer)` — 线程安全替换主输出
- `Logger.Output() io.Writer` — 读取当前输出（便于测试）
- 便捷函数 `SysInfof/SysWarnf/SysErrorf/SysDebugf(format, args...)` — 内部委托 `Infof("system", ...)` 等，rule 字段固定为 `"system"`

stdout 写入加锁保护，避免并发写入交错。

### 2. 业务代码 log.Printf 全量替换

| 文件 | 替换规则 |
|------|----------|
| `internal/proxy/tcp.go` | `log.Printf("[%s] ...", p.Name, ...)` → `logger.Infof/Warnf(p.Name, "...", ...)` |
| `internal/proxy/udp.go` | 同上 |
| `internal/proxy/http.go` | 同上 |
| `internal/proxy/ws.go` | 同上 |
| `internal/daemon/daemon.go` 规则相关 | `log.Printf("[%s] ...", rule.Name, ...)` → `logger.Infof/Warnf/Errorf(rule.Name, ...)` |
| `internal/daemon/daemon.go` 系统级 | `daemon started/stopped/shutting down/received signal/ERROR config save` → `logger.SysInfof/SysErrorf` |
| `internal/daemon/ipc.go` | `IPC server listening / ipc accept` → `logger.SysInfof/SysWarnf` |
| `internal/ui/app.go` | `HTTP server listening / HTTP server %s: %v` → `logger.SysInfof/SysErrorf`；`log.Fatal` 保留（fs.Sub 失败属不可恢复初始化错） |
| `internal/ui/app_desktop.go` | `rproxy-desktop starting / rproxy UI server started / PANIC` → `logger.SysInfof/SysErrorf` |
| `internal/ui/webserver.go` | `ws accept: %v` → `logger.SysWarnf` |
| `internal/config/config.go` | `mode is deprecated` → `logger.SysWarnf` |

**级别原则**:
- Info: 启动/停止/规则生命周期/连接建立
- Warn: 上游不可达、accept 失败、单连接拷贝错误、配置 deprecated 提示
- Error: 配置持久化失败、PANIC 恢复

### 3. Desktop 模式接通文件日志

`internal/ui/app_desktop.go` 的 `initFileLog`:

```go
w := io.MultiWriter(f, os.Stdout)
log.SetOutput(w)              // 兜底：捕获任何遗漏的 stdlib log 调用
logger.Default.SetOutput(w)   // 新增：让 logger.* 输出也写入文件
```

效果：rproxy.log 包含
- 系统启动："rproxy-desktop X.Y.Z starting (log: ...)"
- HTTP："HTTP server listening on 127.0.0.1:9529"
- daemon："daemon started with 3/5 rules active"
- 规则："[15:04:05] INFO rule-a: TCP proxy started: ..."
- 错误："[15:04:08] WARN rule-a: upstream dial 1.2.3.4:80: connection refused"

`forwardLogs` goroutine 当前是个空壳（订阅了但什么都不做），可删除。

### 4. Server 模式：零改动

`cmd/rproxy/main_server.go` 不需要任何修改。`logger.Default.out` 默认就是 `os.Stdout`，所有日志直接进控制台。无文件落盘 —— 符合容器/systemd 部署习惯。

### 5. 前端改名 + 移除告警语义

| 文件 | 改动 |
|------|------|
| `frontend/src/components/Sidebar.svelte:7` | `'📝 日志告警'` → `'📋 日志查看'` |
| `frontend/src/components/Sidebar.svelte:38-40` | 删除 errorCount 红色徽章块及相关 prop |
| `frontend/src/routes/LogsPage.svelte:46` | `<h2>日志告警</h2>` → `<h2>日志查看</h2>` |
| `frontend/src/routes/LogsPage.svelte:40-41` | 删除 errorCount 计算（如未被其他地方使用） |
| `frontend/src/App.svelte` 路由 key | 保持 `logs`（不影响 URL/状态） |

### 6. 前端 WebSocket 实时订阅

`frontend/src/lib/api.ts` 的 `onEvent` 当前是 no-op，需要实现为真正的 WebSocket 订阅。

实现策略：
- **单例 WebSocket 连接**：模块级 `let ws: WebSocket | null` 与 `handlers: Map<string, Set<Handler>>`
- **首次订阅时建立连接**：`new WebSocket(\`ws://\${location.host}/ws\`)`
- **onmessage**：解析 `{event, data}`，分发到 `handlers.get(event)`
- **断线重连**：onclose 后 setTimeout 重连，指数退避（1s, 2s, 4s, 上限 30s）
- **返回 cleanup**：从 handlers Set 移除回调；当某 event 无订阅者且全局无订阅者时关闭连接（可选优化，初版不做）
- **Web/Desktop 统一**：desktop 模式也走内部 `127.0.0.1:9529/ws`，无需区分

不实现：消息缓冲、ping/pong 心跳、压缩 —— YAGNI。


## 数据流验证

**Server 模式启动**：
1. `main_server.go` → cobra run → `daemon.New().Start()`
2. `daemon.Start()` 调用 `logger.SysInfof("daemon started with %d/%d rules active", ...)`
3. `logger.Default.log()` → ring buffer + 写 `os.Stdout` → 终端显示

**Desktop 模式启动并访问页面**：
1. `main_desktop.go` → `ui.InitFileLog(version)` → 创建 rproxy.log，设置 `log.SetOutput(MultiWriter)` 与 `logger.Default.SetOutput(MultiWriter)`
2. `app.Run()` → `logger.SysInfof("rproxy-desktop X.Y.Z starting (log: ...)")` → ring + stdout + file
3. 用户在窗口打开"日志查看"页 → 前端 `logsStore.fetch()` → `LogService.GetLogs()` → `logger.Entries()` 返回 ring buffer 历史
4. 同时 `onEvent('log:entry', cb)` 建立 ws 连接 → 后端 `handleWebSocket` 订阅 `logger.Subscribe()`
5. 新增日志 `logger.Infof("rule-a", "...")` → ring.Push() → 触发订阅 channel → ws 推送 → 前端 store 追加 → UI 滚动

## 错误处理

- `Logger.SetOutput` 用 `sync.RWMutex` 保护读写竞态
- WebSocket 重连失败：浏览器 console.error，不阻塞 UI
- 文件日志在 desktop 启动时打开失败：`initFileLog` 返回 error，调用方决定 fatal 还是降级到仅 stdout（保持现有行为：fatal）
- Ring buffer 满（1000 条）：自动覆盖最旧（现有行为，无需变更）

## 测试

新增/扩展测试：

- `internal/logger/logger_test.go`:
  - `TestLoggerSetOutput`：用 `bytes.Buffer` 替换 stdout，调用 `Infof` 后断言 buffer 含预期文本
  - `TestSysInfof`：断言 rule 字段为 `"system"`
  - `TestSetOutputConcurrent`：并发 `SetOutput` + `log()` 不 panic（go test -race）

- 现有 `internal/proxy/*_test.go`、`internal/daemon/daemon_test.go`：替换 stdlib log 后行为不变，无需修改。如有捕获 stdout 的断言，需相应调整为捕获 `logger.Default.Output()`。

- 前端无新增测试（项目本身无前端单元测试）；手动验收：`make run-web` 后访问 9528，加规则、连一次代理，观察"日志查看"页面有实时滚动。

## 验收清单

- [ ] `go test -race ./...` 全通过
- [ ] `make run-web` 启动后，新增规则、产生连接，日志查看页面有实时滚动
- [ ] desktop 构建运行后，rproxy.log 含规则连接事件与系统启动事件
- [ ] server 构建运行后，控制台显示所有日志（含规则名），不创建任何 .log 文件
- [ ] 侧边栏显示"📋 日志查看"，无红色徽章；页面标题为"日志查看"
- [ ] 断开后重连 WebSocket：手动 kill 后端再启动，前端能在 30 秒内恢复实时流

## 范围外（明确不做）

- 真正的告警系统（阈值、通知、Webhook、邮件）
- 日志轮转 / 归档 / 压缩
- 历史日志持久化到数据库
- 日志导出 / 下载按钮
- 多 rproxy.log 文件路径配置项
