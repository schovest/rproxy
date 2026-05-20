# rproxy UI 设计规格

**日期**: 2026-05-20
**状态**: 已批准

## 概述

为 rproxy 反向代理工具添加图形化管理界面，支持桌面应用和浏览器访问两种模式。采用 Wails v3 框架统一方案——Go 后端 + Svelte 5 前端，一套代码同时提供原生桌面窗口和 Web 访问。

## 架构

### 技术栈

- **框架**: Wails v3
- **前端**: Svelte 5 + TypeScript
- **后端**: Go（直接导入现有 internal 包）
- **实时通信**: Wails Events（桌面）/ WebSocket（Web）

### 内嵌守护进程

Wails 应用直接导入 `internal/daemon` 包，将守护进程嵌入同一进程。前端通过 Wails bindings 调用 Go 函数，无需 IPC。同时启动内置 HTTP Server 供浏览器远程访问同一前端。

### 进程模型

- 单进程运行：Wails 应用 = 守护进程 + UI 服务
- 桌面模式：Wails 窗口 + 内嵌 WebView
- Web 模式：内置 HTTP Server 监听可配置端口（如 `0.0.0.0:9528`）
- 两种模式共享同一个 Go 后端和 Svelte 前端

### 后端绑定层

新增 `internal/ui/` 包，提供：
- Wails bindings（桌面模式）
- HTTP API handlers（Web 模式）
- 两者调用相同的业务逻辑函数，与 `internal/daemon` 直接交互

## 页面与功能模块

侧边栏导航，深浅双主题。

### 1. 规则管理

- **规则列表**：表格展示，列：名称、协议、本地地址、远程地址/上游、状态、连接数、操作
- **操作**：添加、启停、删除规则
- **添加/编辑弹窗**：表单按协议动态变化——L4 显示 `remote_addr`，L7 显示 `upstream`，复用 `config.Rule` 验证逻辑
- **搜索过滤**：按名称/协议/状态筛选

### 2. 连接监控

- **统计卡片**：总活跃连接、总入站流量、总出站流量
- **规则级监控**：每条规则实时连接数、进出流量、连接速率
- **连接详情**：点击规则展开，显示活跃连接列表（源/目标 IP:端口、已传输字节、连接时长）
- **自动刷新**：前端定时 1-2s 拉取，Go 端通过扩展的 `Stats()` 方法提供数据

### 3. 日志告警

- **日志流**：实时滚动显示，按级别颜色区分（INFO/WARN/ERROR）
- **过滤器**：按级别、规则名称、关键词筛选
- **告警提示**：错误事件通过侧边栏图标角标 + 系统通知

### 4. 系统设置

- **守护进程控制**：启动/停止/重启，运行时长和版本
- **配置管理**：编辑全局 server 配置、导入/导出 TOML 配置文件
- **界面设置**：主题切换（深/浅）、自动刷新间隔
- **关于**：版本信息、项目链接

## 数据流与实时通信

### Proxy 接口扩展

```go
type ProxyStats struct {
    ConnCount    int64   // 活跃连接数
    BytesIn      int64   // 入站总字节
    BytesOut     int64   // 出站总字节
    ConnTotal    int64   // 历史总连接数
}

type Proxy interface {
    Serve(ctx context.Context, listener net.Listener) error
    Close() error
    Stats() ProxyStats
}
```

各代理引擎在 `io.Copy` 处增加字节计数，`Stats()` 返回实时快照。

### 日志捕获

新增 `internal/logger` 包，实现环形缓冲区（默认保留最近 1000 条），替代 `log.Printf`。日志条目含时间戳、级别、规则名称、消息。UI 绑定层读取缓冲区获取历史日志，同时通过事件推送新日志。

### 实时推送

```
Go 后端事件源
  ├── 规则变更（添加/删除/启停）
  ├── 连接统计更新（每 1s 聚合）
  └── 新日志条目

推送路径：
  桌面模式 → Wails Events (runtime.EventsEmit)
  Web 模式 → WebSocket (nhooyr.io/websocket)
```

### HTTP API 接口规范（Web 模式）

Web 模式下前端通过 HTTP 调用后端。接口遵循 callBinding 约定——与 Wails 桌面模式 bindings 保持一致的调用方式。

**通用规范：**
- 所有 API 端点仅接受 **POST** 请求
- 请求体为 **JSON 数组**，元素是方法的**位置参数**
- 成功响应：`{"result": <值>}`（void 方法返回 `{}`）
- 失败响应：`{"error": "<错误消息>"}`
- 所有响应包含 `Access-Control-Allow-Origin: *` 头

**端点列表：**

| 端点 | 参数（JSON 数组） | 返回值 |
|------|-------------------|--------|
| `POST /api/RuleService/ListRules` | `[]` | `RuleDTO[]` |
| `POST /api/RuleService/AddRule` | `[name, localAddr, remoteAddr, upstream, protocol]` | void |
| `POST /api/RuleService/RemoveRule` | `[name]` | void |
| `POST /api/RuleService/PauseRule` | `[name]` | void |
| `POST /api/RuleService/ResumeRule` | `[name]` | void |
| `POST /api/StatsService/GetStats` | `[]` | `StatsSnapshot` |
| `POST /api/LogService/GetLogs` | `[]` | `LogEntry[]` |
| `POST /api/SystemService/GetStatus` | `[]` | `{uptime, ruleCount, version}` |
| `POST /api/SystemService/Shutdown` | `[]` | void |
| `POST /api/SystemService/ExportConfig` | `[]` | TOML 字符串 |
| `POST /api/SystemService/ImportConfig` | `[tomlContent]` | void |

**WebSocket 端点：**

| 端点 | 方向 | 消息格式 |
|------|------|----------|
| `GET /ws` | 服务端→客户端 | `{"event":"log:entry","data":LogEntry}` |

**前端调用示例（api.ts）：**
```typescript
// 列出所有规则
api.rules.list()                         // → POST /api/RuleService/ListRules, body: []
// 添加规则
api.rules.add('ssh', ':2222', '1.2.3.4:22', '', 'tcp')
  // → POST /api/RuleService/AddRule, body: ["ssh",":2222","1.2.3.4:22","","tcp"]
// 获取系统状态
api.system.status()                      // → POST /api/SystemService/GetStatus, body: []
```

**新增/修改后端 API 的步骤：**
1. 在 `internal/ui/bindings.go` 中给对应 Service struct 添加方法
2. 在 `internal/ui/webserver.go` 的 `Handler()` 中注册路由 `POST /api/{Service}/{Method}`
3. 在 `dispatch{Service}Service()` 中添加 method case，解析 args 并调用 Service 方法
4. 在 `frontend/src/lib/api.ts` 的 `api` 对象中添加对应的 `callBinding` 封装

### 前端状态管理

```
Svelte Store（状态中心）
  ├── rulesStore      — 规则列表 + 状态
  ├── statsStore      — 连接/流量统计
  ├── logsStore       — 日志缓冲区
  └── settingsStore   — 主题/配置

数据源：
  初始化 → Go bindings 调用拉取全量数据
  更新   → 监听 Wails Events / WebSocket 消息，增量更新 Store
```

## 错误处理与边界情况

### 启动模式

- **桌面模式**（默认）：`rproxy ui` 启动 Wails 窗口，内置 HTTP Server 可选启动
- **纯 Web 模式**：`rproxy ui --web-only --listen 0.0.0.0:9528` 仅 HTTP Server，不打开窗口
- **兼容现有 CLI**：`rproxy run` 保持原有行为不变

### 端口冲突

- 守护进程监听端口冲突：UI 弹出提示，显示冲突详情，提供重试或修改端口选项
- Web 服务端口冲突：自动递增端口尝试，或提示用户指定其他端口

### 连接中断与重连

- WebSocket 断连：前端显示"连接断开"横幅，自动指数退避重连，重连成功后重新拉取全量数据
- 守护进程内部错误：通过事件推送错误日志，UI 日志页实时展示

### 规则操作异常

- 添加失败（端口占用/地址无效）：表单显示具体错误，保留已填写内容
- 删除有活跃连接的规则：弹出确认对话框，显示当前连接数，确认后强制关闭并删除

### 数据一致性

- 规则状态变更通过 Go 端事件推送保证前后端一致
- Web 多标签页同时访问：共享同一 Go 后端，各标签页通过独立 WebSocket 接收事件

## 项目结构扩展

```
internal/
  ui/                  # 新增：UI 绑定层
    app.go             # Wails 应用主入口
    bindings.go        # Wails bindings 定义
    handlers.go        # HTTP API handlers
    websocket.go       # WebSocket 连接管理
    events.go          # 事件广播（同时推送到 Wails Events 和 WebSocket）
  logger/              # 新增：日志捕获
    ring.go            # 环形缓冲区
    logger.go          # 带级别的 Logger

ui/                    # 新增：前端源码
  src/
    lib/
      stores/          # Svelte stores
      api.ts           # Go bindings / HTTP API 封装
    routes/            # 页面组件
    components/        # 通用组件
  static/              # 静态资源
  svelte.config.js
  vite.config.ts
  tsconfig.json

cmd/
  rproxy/
    main.go            # 新增 ui 子命令
```
