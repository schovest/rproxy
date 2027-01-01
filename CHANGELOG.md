# Changelog

All notable changes to rproxy are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.6.0] - 2027-01-01

### 变更
- **规则表单拆分监听地址**：原先要手写 `host:port` 的「本地地址」改为「绑定地址 + 本地端口」两项。绑定地址是下拉选项（`0.0.0.0` 所有网卡 / `127.0.0.1` 仅本机 / 自定义），本地端口为 0-65535 的数字输入；提交时仍组装为 `host:port` 写入 `local_addr`，编辑已有规则时自动拆回两项（IPv6 地址自动补方括号）。
- **规则弹窗适配矮窗口**：`max-height: 90vh` + 内部滚动，小屏上表单变长后不会把提交按钮挤出视口。

### 修复（认证闭环）
- **规则变更后重启会静默关闭认证**：`saveConfig` 复用 `ExportConfig` 的 TOML，而 `ExportConfig` 从不写 `auth_username/auth_password`，于是任何一次新增/暂停/删除规则都会把凭据从配置文件里抹掉，下次启动 `Enabled()` 为 false，整个 Web UI 与 API 对局域网敞开。现在拆分为 `exportConfig(includeSecrets bool)`：落盘保留凭据，面向用户的 `ExportConfig()` 继续不含密码（避免通过 API/文本框泄露）。


### Added

- Web UI / API 支持 JWT 认证：在 `[server]` 配置 `auth_username` +
  `auth_password` 后，来自非回环地址的请求必须先用
  `POST /api/SystemService/Login` 换取令牌（`Authorization: Bearer`，`/ws`
  用 `?token=`），`127.0.0.1`/`::1` 始终免认证。签名密钥每次启动随机生成
  （重启即失效），令牌默认 12h；密码常时比较，连续 5 次失败锁定来源 IP 30s。
  前端新增登录页，令牌失效（401）时自动回到登录页；凭据不会被导出。

### Fixed

- 删除/暂停/更新规则不再冻结整个控制面：`Close()` 现在主动断开活跃连接
  并立刻返回（TCP/HTTP/WS），daemon 也不再持有 `rulesMu` 期间关闭代理。
  此前一条空闲连接就能让 `RemoveRule` 永久阻塞，连带所有 IPC/UI 操作卡死。
- `UpdateRule`/`ResumeRule` 失败时回滚，规则不再凭空消失；`TCPProxy` 的
  `listener`/`WaitGroup` 并发访问修复，`go test -race ./internal/...` 恢复通过。
- WS 代理不再继承库默认的 32 KiB 单消息上限（大帧此前被直接断连）；WS 规则
  重新尊重规则级/全局 `Dialer`（此前静默绕过上游代理）；HTTP/WS 反代保留上游
  URL 自带的 query string。
- HTTP CONNECT 代理认证改为标准 Base64（此前是百分号编码的 `user:pass`，
  带认证的上游代理必然返回 407）；上游拨号改为尊重 context 并带 10s 超时。
- TCP 代理支持半关闭：客户端 `CloseWrite` 后仍能收到上游回复。
- HTTP 反代的上游错误改走 `internal/logger` 并返回 502，不再落到标准库日志。
- 配置持久化不再丢数据：`saveConfig` 用唯一临时文件 + 串行化写入（并发保存
  不再互相截断），`ExportConfig` 保留规则的 `plugins` 字段（此前经 UI/CLI
  保存一次就会静默清空插件列表）。
- 设置页修改全局上游代理现在立即生效：`SetProxyConfig` 重建所有运行中规则的
  dialer；配置导入改为原子换表，任一规则启动失败则恢复旧配置并返回错误
  （此前会先删光旧规则，再静默丢弃失败的规则）。
- pid 文件具备排他性：第二个实例会因「已在运行」而启动失败；崩溃遗留的过期
  pid 文件会被识别并替换；`Close` 不再删除不属于当前进程的 pid 文件。
- IPC 控制端点增加 30s 读写超时与 64 个并发连接上限，空闲客户端不再无限占用
  goroutine；关闭服务器时的 accept 忙等也一并修复。
- 实时事件恢复：`rules:changed` 与 `stats:update` 现在通过 `/ws` 真正推送
  （此前 `EmitEvent` 是空函数，监控页只在挂载时取一次数据）；慢客户端丢帧而
  不是阻塞 daemon。
- HTTP API/WS/反代服务补上 `ReadHeaderTimeout`（10s）与 `IdleTimeout`（90s），
  半截请求（Slowloris）不再能长期占住连接；取消 App context 会关闭 HTTP 服务。
- UDP 代理不再按包起 goroutine：单会话单读协程，`clientMap` 上限 1024 个会话，
  `ConnCount` 改为统计存活会话（此前统计在途包数），`Close` 会关闭上游 socket
  并等待读协程退出。
- Web API 只接受 `Content-Type: application/json`（挡掉浏览器跨站「简单请求」），
  并且不再返回 `Access-Control-Allow-Origin: *`；前端改为同源调用，行为不变。
- 前端 API 调用加 15s 超时，并检查 HTTP 状态与响应体（此前后端返回 HTML 错误页
  时只报 `Unexpected token`）；WebSocket 重连加入抖动，且不再被「连上就断」的
  服务端重置退避，避免每 1s 重连一次。
- 文档修正：README 的 HTTP API 表改为真实的 `POST /api/{Service}/{Method}` +
  位置参数协议并补全方法列表，Node 版本改为 Vite 8 要求的 `^20.19.0 || >=22.12.0`；
  `config.example.toml` 的 `control_addr` 从 9529 改回 9527；补 `src/vite-env.d.ts`
  让 `svelte-check` 归零。

## [1.5.2] - 2026-12-05

### Added

- 桌面版发布产物统一改为「启动器 + 桌面程序」压缩包，三个平台都用 `launch`
  作为唯一入口（Windows 为 `launch.exe`）：
  - `rproxy-desktop-windows-{amd64,arm64}.zip`：`launch.exe` + `rproxy-desktop.exe`
  - `rproxy-desktop-linux-amd64.tar.gz`：`launch` + `rproxy-desktop`
  - `rproxy-desktop-darwin-{amd64,arm64}.zip`：`launch` + `rproxy.app`
- `cmd/rproxy-launcher` 由 Windows 专用扩展为跨平台启动器：包内程序名固定，
  macOS 通过 `open` 启动同目录的 `rproxy.app`，Linux/macOS 以独立会话启动
  `rproxy-desktop`；同时兼容旧的 `rproxy-desktop-<os>-<arch>` 命名。
- 新增 `make launcher` / `{linux,darwin}-launcher`、
  `make {windows,linux,darwin}-desktop-package` 与 `make desktop-packages` 目标，
  以及 `scripts/make-desktop-package.sh` 打包脚本。
- 发布流程新增 Linux 桌面构建 job（GTK4 + WebKitGTK 6.0），Linux 桌面包首次
  进入 GitHub Release。

### Changed

- Windows 桌面不再发布裸 exe，也不再单独发布启动器 exe，统一收进 zip。
- macOS 桌面包由 `rproxy-darwin-<arch>.app.zip` 改为
  `rproxy-desktop-darwin-<arch>.zip`（内含 `launch` + `rproxy.app`）。

## [1.5.1] - 2026-12-05

### Added

- Windows 桌面启动器 `rproxy-launcher-windows-{amd64,arm64}.exe`：部分机器的
  Explorer Shell 会静默拦截新构建的 `rproxy-desktop-*.exe`（终端、`cmd start`、
  `rundll32` 均可启动）。启动器与主程序放在同一目录，双击启动器即可通过
  CreateProcess 拉起主程序，缺文件时弹窗提示。

### Fixed

- 修正 Windows ICO 的 BMP 帧 `biSizeImage`：应为 XOR 位图大小，原实现写成了
  XOR+AND mask，导致 Explorer 解析图标资源越界、显示通用图标。
- 发布二进制不再带 `-dirty` 版本后缀：CI 用 tag 名注入 `VERSION`。

## [1.5.0] - 2026-12-05

### Added

- 品牌 Logo：定制的几何 "r" 单体标（靛蓝 → 青色渐变），源文件为
  `assets/logo/rproxy.svg`，并提供 `rproxy-mark.svg` 与 16–1024px PNG。
- 全平台应用图标：Windows `.exe` 通过 `.syso` 资源内嵌 7 个尺寸（含 256px）
  与版本信息；macOS 生成带 `.icns` 和 `Info.plist` 的 `rproxy.app`；Linux
  安装 hicolor 图标，`.desktop` 使用 `Icon=rproxy` 与 `StartupWMClass=rproxy`。
- `internal/brand` 包，嵌入 256px 图标供 Wails 窗口和关于框使用；
  `Linux.ProgramName = "rproxy"` 让桌面环境按 rproxy 图标归组窗口。
- Web UI 新增 favicon（SVG + ICO 回退）和侧边栏 Logo。
- `make icons`（从 SVG 重建 PNG/ICO/ICNS）、`make winres`（重建 Windows
  `.syso`）、`make darwin-app`（打包 macOS `.app`）；`make install` 现在
  安装图标与桌面条目。
- macOS 发布产物新增 `rproxy-darwin-amd64.app.zip` 和
  `rproxy-darwin-arm64.app.zip`。

## [1.4.0] - 2026-12-04

### Added

- 透明反代（HTTP/WS）：每条规则新增 `rewrite_referer`、`rewrite_origin`、
  `rewrite_location`、`rewrite_cookie`、`forward_ws_headers` 开关，默认开启。
  - Referer/Origin 只在 host 与代理访问地址一致时改写为上游 origin；
    外部域名和 `Origin: null` 不受影响。
  - Location 指向上游 host 时改写为当前访问代理的 `scheme://host`。
  - `Set-Cookie` 的 Domain 改写为代理 host（IP/localhost 时移除），
    按访问协议增删 `Secure`。
  - WS 握手转发 Cookie/Authorization/Referer/Origin 等头，转发并回显
    子协议，转发上游 Set-Cookie；上游拨号失败返回 502。
- Web UI 规则编辑弹窗新增“透明反代”开关区块。
- CLI `add`/`update` 新增 `--rewrite-referer`、`--rewrite-origin`、
  `--rewrite-location`、`--rewrite-cookie`、`--forward-ws-headers`。
- `RuleDTO`、IPC 和 `ExportConfig` 同步新增透明反代字段。
- `rproxy service` 子命令：`register`（别名 `install`）、`unregister`
  （别名 `uninstall`）、`status`。Linux 使用 systemd，Windows 使用 nssm；
  支持 `--user`、`--name`、`--config`、`--bin`、`--listen`、`--force`、
  `--no-start`、`--dry-run`、`--nssm`。
- systemd unit 默认执行 `rproxy run --webui`，并带 `Restart=on-failure`、
  `RestartSec=3`、`LimitNOFILE=65535`；Windows nssm 服务同样默认带 Web UI。
- `rproxy run` 新增 `--webui`、`--listen`、`--gui` 参数。
- `--webui` 模式现在同时启动 IPC 控制和 PID 文件，CLI 可以直接管理该进程。
- 新增 `internal/service` 包（systemd/nssm 后端、unit 渲染、dry-run）和
  `daemon.StartControl`；PID 文件改为 tmp+rename 原子写入，不再跟随符号链接。
- 新增透明反代与 service CLI 的设计/计划文档。
- 新增远程安装/升级脚本 `scripts/install.sh`，可从 GitHub Release 下载并安装。
- 新增 MIT License 文件。

### Changed

- HTTP 反代从 `ReverseProxy.Director` 切换为 `Rewrite`：
  `X-Forwarded-For`、`X-Forwarded-Host`、`X-Forwarded-Proto`、`Forwarded`
  现在原样透传，不再自动追加客户端 IP。
- WS 反代在完成上游拨号后再接受客户端握手，以便回显子协议与
  Set-Cookie；上游不可达时返回 502，而不是先升级再断开。
- `rproxy ui` 子命令移除，改用 `rproxy run --webui`。
- server 与 desktop 构建统一使用同一套 Cobra CLI；desktop 二进制无参数
  启动时仍打开 GUI，`run --gui` 在 server 构建中会给出明确提示。
- `--listen` 默认值统一为 `localhost:9528`（此前 desktop 二进制的
  web-only 分支默认为 `0.0.0.0:9528`）。
- Makefile `run-web` 目标改用 `run --webui`。
- README 增加安装/升级说明、项目徽章和许可证说明。

### Fixed

- 修复 `HTTPProxy`/`WSProxy` 的 `server` 指针在 `Serve` 与 `Close` 之间的
  数据竞态。

### Removed

- `rproxy ui` 子命令及其 `--web-only` 文档残留。

## [1.3.1] - 2026-07-11

### Added

- GitHub Actions 发布工作流：推送 `v*.*.*` tag 自动构建
  Linux/Windows/macOS server 与 Windows/macOS desktop，生成校验和并创建
  GitHub Release。

## [1.3.0] - 2026-05-26

### Added

- 上游代理支持：新增 `[proxy]` 全局配置段，支持 SOCKS5 和 HTTP CONNECT
  两种代理协议。规则级 `proxy` 字段可覆盖全局设置或指定直连。
- Web UI 规则编辑表单新增代理选择（全局/直连/自定义 URL）。
- Web UI 系统设置页新增全局代理配置（类型、地址、用户名、密码）。
- CLI `add`/`update` 子命令新增 `--proxy` flag，`list` 输出显示代理配置。
- Makefile 新增 `darwin-desktop` 交叉编译目标。
- 新增 `doc/AGENTS.md` AI 编码代理开发参考文档。

### Changed

- `Config` 结构新增 `Proxy` 字段（`ProxyConfig` 类型）。
- `Rule` 结构新增 `Proxy` 字段。
- `TCPProxy`/`HTTPProxy`/`WSProxy` 新增 `Dialer` 字段。
- `RuleDTO` 新增 `proxy` 字段，IPC 协议同步更新。

## [1.2.0] - 2026-05-23

### Added

- TCP keep-alive 支持：新增 `[tcp]`、`[http]`、`[ws]` 配置段，
  每个协议可独立配置 `keepalive = true/false`（默认开启）。
  监听端接受的连接和上游连接均启用操作系统级 TCP keep-alive
  （idle 15s），防止长连接被 NAT/防火墙静默断开。

### Changed

- `Config` 结构新增 `TCP`、`HTTP`、`WS` 字段。
- `ExportConfig` 始终输出 `[tcp]`/`[http]`/`[ws]` 段。

## [1.1.3] - 2026-05-22

## [1.1.2] - 2026-05-22

### Fixed

- 规则列表顺序不再因 pause/resume/编辑而抖动。之前 `ListRules` /
  `ListRuleDTOs` 直接遍历 `map[string]*RuleInfo`，Go 的 map 迭代
  顺序是随机的，导致每次前端 `fetch()` 后行位置都会洗牌，点击
  「暂停」可能让该行立刻跳到中间或末尾。`RuleInfo` 新增单调递增的
  `Order` 字段，`UpdateRule` / `ResumeRule` 复用旧序号以保留位置，
  新规则追加到末尾，列表返回前按 `Order` 排序。CLI `list` 命令同样
  受益。

## [1.1.1] - 2026-05-22

### Fixed

- WebSocket 代理跳过 `Origin` 同源校验：作为反向代理不应代替上游
  服务执行同源策略。修复 Hoppscotch、浏览器扩展、其他主机来的页面
  连接时出现 `request Origin is not authorized for Host` 的 403
  拒绝问题。

## [1.1.0] - 2026-05-22

### Added

- 日志查看页面现在真正工作：所有业务代码统一通过 `internal/logger`
  输出，前端通过 WebSocket 实时订阅。
- Desktop 模式将 `logger.Default` 接入 `rproxy.log` 文件，
  代理事件、daemon 生命周期、HTTP 服务器启停等全部落盘。
- `logger` 包新增 `SetOutput`、`Output`、`SysInfof`/`SysWarnf`/
  `SysErrorf`/`SysDebugf` 等便捷函数，并发安全。
- 前端 `api.ts` 的 `onEvent` 实现为 WebSocket 单例订阅，含指数退避
  重连（1s → 30s 上限），重连成功后自动恢复实时日志流。

### Changed

- 侧边栏与日志页面文案从 “日志告警” 改为 “日志查看”，图标 📝 → 📋。
- 业务代码（proxy、daemon、ui、config、cmd）的 `log.Printf` /
  `fmt.Printf` 全部替换为结构化 `logger.*` 调用：
  规则相关日志使用 `Infof/Warnf/Errorf(rule.Name, ...)`，
  系统级日志使用 `SysInfof/SysWarnf/SysErrorf`。
- Server 模式日志只输出到控制台（适配 systemd / Docker 部署）；
  Desktop 模式同时输出到控制台、`rproxy.log`、前端查看页面。

### Removed

- 侧边栏红色错误数量徽章（与新文案语义不符）。
- 桌面与服务器 `App` 上的空壳 `forwardLogs` goroutine
  (WebSocket handler 直接订阅 logger)。
- `cmd/rproxy/main.go` 启动时多余的 `fmt.Printf("rproxy daemon
  started, ...")`，与 daemon/IPC 的 logger 输出重复。

### Known Issues

- `TestUpdateRule` 在 `go test -race` 下失败：`TCPProxy.Serve` 与
  `Close` 在 `p.listener` 字段上存在竞态。该问题在 v1.0.1 即已存在，
  不影响实际运行，将在后续版本修复。

## [1.0.1] - 2026-05-21

### Fixed

- 切换协议时清理无关字段：L4 (TCP/UDP) → L7 (HTTP/WS) 切换会清空
  `remoteAddr`，反向切换会清空 `upstream`。
- 前端提交规则前校验 `remote_addr` 格式（`host:port`，端口 0-65535）。
- `daemon.saveConfig` 使用 `ExportConfig` 产出干净的 TOML 输出。

### Changed

- Makefile 平台目标重命名：`linux` → `linux-server`、
  `windows` → `windows-server`、`darwin` → `darwin-server`；
  聚合目标 `linux`/`windows`/`darwin` 同时构建 server 与 desktop。

## [1.0.0] - 2026-05-20

### Added

- 首个公开版本。
- 支持 TCP、UDP、HTTP、WebSocket 四种协议的反向代理。
- Cobra CLI：`run`/`add`/`remove`/`list`/`status`/`ui`/`update`
  子命令；通过 IPC (JSON-line over TCP) 控制后台 daemon。
- TOML 配置：每条规则含 `name`/`local_addr`/`remote_addr` 或
  `upstream`/`protocol`/`enabled`/`plugins`；运行时变更自动持久化。
- Web UI（Svelte 5 + Vite + Tailwind 4）：规则管理、连接监控、
  日志查看、系统设置；通过 `//go:embed` 内嵌到 Go 二进制。
- Wails v3 桌面模式（`-tags desktop`）：原生窗口指向内置 HTTP
  服务器，文件日志写入 `~/.cache/rproxy/rproxy.log`
  (Windows: `%APPDATA%/rproxy/`)。
- 插件框架（`OnConnect`/`OnData`/`OnClose` 钩子，链式调用）。
- 跨平台构建：Linux/Windows/macOS 的 amd64 与 arm64，
  server 与 desktop 双形态，Makefile 一键完成。
