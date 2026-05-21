# 规则持久化 & 编辑功能设计

## 问题

rproxy 通过 WebUI/GUI 或 IPC 在运行时修改规则（add/remove/pause/resume）时，变更仅存在于内存中。进程重启后所有运行时变更丢失。用户必须手动在设置页 Export/Import 才能保留配置。此外，修改规则只能先删除再添加，无法直接编辑。

## 核心原则：持久化在守护进程底层实现

**持久化逻辑必须放在 `daemon.go` 的底层方法中**，而非 WebUI bindings 或 IPC 处理层。这样无论是 WebUI、GUI（Wails）还是 CLI（通过 IPC）触发的规则变更，都会自动保存到配置文件。所有入口（WebUI/IPC/未来新增的接口）无需关心持久化，守护进程统一处理。

## 方案选择

**方案 A（采纳）：守护进程自动写回** — 在 `daemon.go` 的每个规则变更方法成功后立即调用 `saveConfig()` 将配置写回 TOML 文件。简单可靠，规则变更是低频操作，无需防抖或 WAL。

弃用方案：B（事件防抖，不必要复杂度）、C（WAL 日志，严重过度设计）。

## 数据模型变更

### `config.Rule` 新增 `Enabled` 字段

```go
type Rule struct {
    Name       string   `toml:"name"`
    LocalAddr  string   `toml:"local_addr"`
    RemoteAddr string   `toml:"remote_addr"`
    Upstream   string   `toml:"upstream"`
    Protocol   string   `toml:"protocol"`
    Mode       string   `toml:"mode"`
    Plugins    []string `toml:"plugins"`
    Enabled    *bool    `toml:"enabled"` // 新增，nil 表示 true（兼容旧配置）
}
```

- `Enabled` 使用 `*bool`：`nil` = 旧配置未指定，视为 `true`；显式 `false` = 暂停
- `pause` 将 `Enabled` 设为 `false`，`resume` 设为 `true`
- 守护进程启动时，`Enabled=false` 的规则加载到内存但不启动代理监听

### 兼容性

旧配置文件无 `enabled` 字段时，TOML 反序列化为 `nil`，`Parse()` 中将 `nil` 视为 `true`。这样旧配置文件无需修改即可使用。

## 守护进程持久化逻辑

### 新增字段

```go
type Daemon struct {
    // ...existing fields...
    configPath string // 启动时加载的配置文件路径
}
```

### `saveConfig()` 方法

1. 在 `d.mu` 锁内遍历 `d.rules`，构建 `config.Config`（包含所有规则及 `Enabled` 状态）
2. 释放锁后，使用 `toml.Encode()` 序列化为 TOML 字符串
3. 原子写入：先写同目录下 `config.toml.tmp`，再 `os.Rename()` 为 `config.toml`
4. 失败时记录 ERROR 日志，**不阻塞规则操作本身**

### 调用点

以下操作成功后调用 `saveConfig()`：
- `AddRule()` — 新增规则后
- `RemoveRule()` — 删除规则后
- `PauseRule()` — 暂停规则后
- `ResumeRule()` — 恢复规则后
- `UpdateRule()` — 编辑规则后
- `ImportConfig()` — 导入配置后

### 启动逻辑调整

`Start()` 中根据每条规则的 `Enabled` 字段决定是否启动代理：
- `Enabled == nil || *Enabled == true` → 调用 `addRule()` 启动代理
- `Enabled == false` → 加载到 `d.rules` 映射但跳过 `addRule()`

## 规则编辑功能

### 后端 `UpdateRule(originalName string, rule config.Rule) error`

1. 在 `d.mu` 锁内查找 `originalName` 对应的旧规则
2. 如果旧规则正在运行，关闭其代理监听
3. 从 `d.rules` 映射中移除旧条目
4. 验证新规则，调用 `addRule()` 启动新代理（如果 `Enabled != false`）
5. 将新规则加入 `d.rules` 映射
6. 调用 `saveConfig()`

### Web UI API

`RuleService` 新增 `UpdateRule(originalName, name, localAddr, remoteAddr, upstream, protocol)` 方法，委托给 `daemon.UpdateRule()`。

### IPC 协议

新增 `update` 命令：

```json
{"action": "update", "name": "old-name", "rule": {"name": "new-name", "local_addr": "...", ...}}
```

### CLI

新增 `rproxy update <old-name>` 子命令，参数与 `rproxy add` 类似：

```
rproxy update <old-name> --name <new-name> --local-addr <addr> --remote-addr <addr> --upstream <url> --protocol <proto>
```

## 前端调整

### RuleModal 复用为编辑模式

- 规则列表每行新增「编辑」按钮
- 点击后打开 RuleModal，预填充当前规则值
- 提交时调用 `api.rules.update(originalName, ...)` 而非 `api.rules.add(...)`
- Modal 标题根据模式显示「添加规则」或「编辑规则」

### 前端 API 层

`api.ts` 新增 `update` 方法：

```typescript
api.rules.update(originalName, name, localAddr, remoteAddr, upstream, protocol)
```

### rules store

`rules.ts` 新增 `update` 方法，调用 API 后自动 re-fetch。

### SettingsPage

保持现有 Export/Import 功能（作为高级操作）。可选显示「配置自动保存已开启」提示。

## 错误处理与边界情况

### 写入失败

- `saveConfig()` 失败时记录 ERROR 日志，不阻塞规则操作
- 不重试，避免阻塞主流程

### 配置文件缺失

- `configPath` 为空时（如通过 IPC 启动无文件），`saveConfig()` 跳过并记录 WARN
- 首次保存时如果文件不存在，创建新文件

### 并发安全

- `saveConfig()` 在 `d.mu` 锁内读取规则状态，写文件操作在锁外执行
- 原子写入保证不会出现半写状态

### 兼容性

- 旧配置文件无 `enabled` 字段 → 视为 `true`，无需修改旧文件
