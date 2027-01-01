# CLAUDE.md

This file is the authoritative reference for AI coding agents (Claude Code, Copilot, etc.) working on rproxy. Read it before writing any code.

---

## 1. Project Identity

rproxy is a **multi-protocol reverse proxy** supporting TCP, UDP, HTTP, and WebSocket forwarding. It features a plugin chain, real-time stats, a Svelte 5 Web UI, and an optional Wails v3 desktop mode. Configuration is TOML. Current version: v1.5.2.

**Module path:** `rproxy` (go.mod line 1).

---

## 2. Workflow Rules (CRITICAL)

1. **Always use git worktrees.** Never modify `main` directly. Before any implementation, create a worktree:
   ```bash
   EnterWorktree name="feat/<feature-name>"
   ```
   This keeps `main` clean for context switching, enables parallel tasks, and allows discarding failed experiments. Exception: trivial doc-only changes to CLAUDE.md, README.md, CHANGELOG.md. If you accidentally modify business code on `main`, `git checkout --` immediately and redo in a worktree.

2. **Use superpowers skills.** For new features invoke `superpowers:brainstorming` first, then `superpowers:writing-plans`, then `superpowers:subagent-driven-development`. For bugs, invoke `superpowers:systematic-debugging` before proposing fixes.

3. **TDD.** Write failing tests first, then implementation, then verify. Tests use stdlib `testing` only — no ginkgo, testify, or mocks.

4. **Commit frequently.** One commit per task, descriptive `feat(x):` / `fix(x):` / `test(x):` / `docs:` prefix.

5. **Design docs go in `docs/superpowers/specs/`**, plans in `docs/superpowers/plans/`.

---

## 3. Directory Map

```
cmd/rproxy/              CLI entry (Cobra, unified for server + desktop builds)
  main.go                Root command + run/add/remove/list/status/update
  service.go             service register/unregister/status (systemd/nssm)
  main_entry.go          main() used by both build variants
  desktop_run.go         runGUI + runDefault for the desktop build
  server_run.go          GUI-unavailable stub + help for the server build

cmd/rproxy-launcher/     Minimal cross-platform launcher, shipped inside every
                         desktop archive as `launch`; on Windows it starts the
                         desktop exe via CreateProcess (works around Explorer
                         silently blocking the freshly built exe)

internal/
  brand/
    icon.png             256px app icon embedded for the Wails window
  config/
    config.go            Config, ServerConfig, Rule, ProxyConfig, TCPConfig, HTTPConfig, WSConfig
                         Parse(path), ParseString(content), Rule.Validate()
    config_test.go
  daemon/
    daemon.go            Daemon (core runtime): Start/Shutdown, addRule, AddRule/RemoveRule/
                         UpdateRule/PauseRule/ResumeRule, ListRules, ExportConfig, saveConfig,
                         SetProxyConfig, Cfg()
    control.go           StartControl: IPC listener + atomic PID file for a running daemon
    ipc.go               IPCMessage, IPCResponse, IPCClient (CLI→daemon), IPCServer (daemon listener)
  service/
    service.go           Manager interface, Scope/Target, Runner, path defaults, atomic writes
    systemd.go           Linux systemd backend (unit rendering, register/unregister/status)
    nssm.go              Windows nssm backend
    manager_*.go         OS selection (linux/windows/other)
  proxy/
    dialer.go            ProxyDialer interface, NewProxyDialer, ResolveProxyDialer, dialContext
    dialer_socks5.go     SOCKS5 dialer (golang.org/x/net/proxy)
    dialer_http.go       HTTP CONNECT dialer + bufferedConn
    dialer_test.go       Resolver / factory unit tests
    dialer_http_test.go  HTTP CONNECT integration test (echo through proxy)
    tcp.go               TCPProxy struct + Serve / handleConn / Close
    udp.go               UDPProxy struct + Serve / handlePacket / Close
    http.go              HTTPProxy struct + Serve (httputil.ReverseProxy) / Close
    rewrite.go           RewriteConfig + Referer/Origin/Location/Set-Cookie helpers
    ws.go                WSProxy struct + Serve (nhooyr.io/websocket) / Close
    keepalive.go         keepAliveListener wrapper + defaultKeepAliveIdle const
    stats.go             ProxyStats (atomic) + ProxyStatsSnapshot + copyCount helper
    *_test.go            Per-protocol tests (real network listeners)
  plugin/
    plugin.go            Plugin interface (OnConnect/OnData/OnClose) + Chain
  logger/
    logger.go            Level, Logger (RingBuffer + io.Writer), Default singleton
                         Infof/Warnf/Errorf/Debugf, SysInfof/SysWarnf/SysErrorf/SysDebugf
  ui/
    app.go               App struct, startAPIServer, go:embed frontend/dist
    app_server.go        Server-mode entry (no Wails)
    app_desktop.go       Desktop-mode entry (Wails + file log)
    auth.go              Authenticator: HS256 JWT (secret per process), login lockout,
                         IsLoopbackAddr; loopback clients bypass auth
    bindings.go          RuleService, StatsService, LogService, SystemService + ProxyConfigDTO
    webserver.go         WebServer: HTTP mux (explicit routes per API method),
                         wrapToPOST, handleCallBinding, dispatch*Service, WebSocket handler
    events.go            Event constants (EventRulesChanged, EventLogEntry, etc.)
    frontend/dist/       Built Svelte assets (gitignored, regenerated by make build-frontend)

frontend/
  src/
    App.svelte           Root layout + router
    lib/
      api.ts             callBinding (HTTP→Go bindings), onEvent (WebSocket), RuleDTO type
      stores/            Svelte stores: rules.ts, stats.ts, logs.ts, settings.ts, auth.ts
      theme.ts           Dark/light theme toggle
    components/
      RuleModal.svelte   Add/edit rule modal form
      Sidebar.svelte     Navigation sidebar
      StatsCard.svelte   Dashboard stat cards
      LogEntry.svelte    Single log line
      ThemeToggle.svelte Theme switch button
    routes/
      LoginPage.svelte   Login form shown when the server requires a token
      MonitorPage.svelte Dashboard / monitor
      RulesPage.svelte   Rule table + filters
      LogsPage.svelte    Live log viewer
      SettingsPage.svelte System settings + global proxy config
  package.json
  vite.config.ts

assets/logo/             Brand source: rproxy.svg master, PNG set, .ico, .icns
scripts/
  gen-icons.sh           SVG → PNG/ICO/ICNS generator (ImageMagick + python3)
  make-ico.py            ICO packer (BMP frames ≤64px, PNG frames 128/256px)
  make-icns.py           ICNS packer (PNG payloads, includes @2x)
  make-app-bundle.sh     Wraps a desktop binary in a macOS .app
  make-desktop-package.sh  Per-arch desktop archives (`launch` + desktop)
  install.sh             Remote install/upgrade script

config.example.toml      Annotated example config
Makefile                 Build, test, cross-compile targets
CHANGELOG.md             Keep a Changelog format
```

Layer dependency: `cmd → config/daemon/ui → proxy → plugin`; `cmd → service` (stdlib only). `logger` has no internal deps. `ui` depends on `daemon` and `logger`.

---

## 4. Build & Test Commands

```bash
# Essentials
make build                # server + desktop for host OS
make build-server         # server only (tag: server, no Wails dependency)
make build-desktop        # desktop only (tag: desktop, requires webkitgtk/macOS SDK)
make build-frontend       # npm build + copy to internal/ui/frontend/dist/
make test                 # go test -count=1 ./...

# Brand assets
make icons                # SVG → PNG/ICO/ICNS + internal/brand + frontend/public
make winres               # ICO → cmd/rproxy/rsrc_windows_{amd64,arm64}.syso
make launcher             # cross-platform `launch` launchers (win/linux/darwin)
make windows-desktop-package  # Windows desktop archives: launch.exe + rproxy-desktop.exe
make linux-desktop-package    # Linux desktop archives: launch + rproxy-desktop
make darwin-desktop-package   # macOS desktop archives: launch + rproxy.app (run on macOS)
make darwin-app           # wrap desktop binaries in macOS .app (run on macOS)
make test-race            # go test -race -count=1 ./...
make vet                  # go vet ./...
make clean                # rm -rf build/ frontend/dist internal/ui/frontend/dist

# Cross-compile
make allarch              # linux + windows + darwin (server + desktop, all ARCH)
make linux                # linux-server + linux-desktop (amd64 + arm64)
make windows              # windows-server + windows-desktop (amd64 + arm64)
make darwin               # darwin-server + darwin-desktop (amd64 + arm64)

# Manual / granular
go build -o rproxy ./cmd/rproxy/                           # simple server build
go build -tags "desktop" -o rproxy-desktop ./cmd/rproxy/   # desktop build
go test -count=1 -run TestTCPProxy ./internal/proxy/       # single test
go test -race -count=1 ./internal/config/                  # race detector on one pkg
go test -count=1 ./internal/config/ ./internal/proxy/ ...  # core pkgs only (skip embed)

# Frontend development
cd frontend && npm run dev      # Vite dev server on :5173
cd frontend && npm run build    # production build
npx svelte-check                # type check
```

**Windows resources:** `cmd/rproxy/rsrc_windows_{amd64,arm64}.syso` embed the
app icon (7 sizes) and VERSIONINFO. They are committed and linked automatically
for `GOOS=windows`; regenerate with `make winres` after changing the `.ico`.
The release workflow reruns `make winres` so the version matches the tag and
copies the resources into `cmd/rproxy-launcher/` for the launcher exes.

**LDFLAGS:** Version injected via `-X main.version=$(git describe --tags --dirty)`. Tagging (`git tag -a vX.Y.Z`) + `make build` auto-bakes the version.

**Frontend rebuild note:** If `internal/ui/frontend/dist/index.html` exists, Makefile skips npm build. Run `rm -rf internal/ui/frontend/dist` to force rebuild. After frontend changes, always `make build-frontend` before `make build-server`.

**Desktop cross-compilation notes:**
- `linux-amd64-desktop` requires CGO + GTK4/WebKitGTK 6.0 dev headers
  (Ubuntu: `libgtk-4-dev libwebkitgtk-6.0-dev`); release CI builds it in the
  `build-linux-desktop` job
- `linux-arm64-desktop` requires `gcc-aarch64-linux-gnu` (SKIPs gracefully if absent)
- `darwin-*-desktop` requires osxcross (`o64-clang`/`oa64-clang`) on Linux hosts (SKIPs gracefully if absent)
- `windows-*-desktop` uses `CGO_ENABLED=0` (pure Go, cross-compiles everywhere)

---

## 5. Configuration Reference

### Full TOML Schema

```toml
[server]
control_addr = "127.0.0.1:9527"   # daemon IPC listener
pid_file = "/tmp/rproxy.pid"      # PID file path
auth_username = ""                # optional: non-loopback clients must log in
auth_password = ""                # must be set together with auth_username

[tcp]
keepalive = true                  # enable TCP keep-alive on listener + upstream

[http]
keepalive = true                  # enable keep-alive for HTTP reverse proxy

[ws]
keepalive = true                  # enable keep-alive for WebSocket connections

[proxy]                           # global upstream forward proxy (optional)
type = "socks5"                   # socks5 | http (HTTP CONNECT)
address = "127.0.0.1:1080"        # proxy server host:port
username = ""                     # optional auth
password = ""                     # optional auth

[[rules]]
name = "my-rule"                  # unique name (required)
local_addr = "0.0.0.0:8080"       # listen address (required)
remote_addr = "10.0.0.1:80"       # L4 target (tcp/udp) — mutually exclusive with upstream
upstream = "https://example.com"  # L7 target (http/ws)  — mutually exclusive with remote_addr
protocol = "tcp"                  # tcp | udp | http | ws (required)
enabled = true                    # defaults to true if omitted
proxy = ""                        # "" = inherit global, "direct" = bypass, "socks5://host:port" = custom
plugins = []                      # plugin names from daemon registry

# transparent reverse proxy (HTTP/WS; all default true)
rewrite_referer = true            # Referer -> upstream origin (HTTP/WS)
rewrite_origin = true             # Origin -> upstream origin (HTTP/WS)
rewrite_location = true           # upstream Location -> public proxy origin (HTTP)
rewrite_cookie = true             # Set-Cookie Domain/Secure -> public proxy origin (HTTP/WS)
forward_ws_headers = true         # forward WS handshake headers + subprotocols (WS)
```

### Key Validation Rules

| Field | Constraint |
|-------|-----------|
| `name` | required, must be unique |
| `local_addr` | required, `host:port` format |
| `remote_addr` | required for tcp/udp, forbidden for http/ws |
| `upstream` | required for http/ws, forbidden for tcp/udp |
| `protocol` | one of: `tcp`, `udp`, `http`, `ws` |
| `proxy` (rule) | empty / `"direct"` / valid URL with scheme `socks5` or `http` |
| `proxy.type` (global) | `socks5` or `http` |
| `proxy.address` (global) | `host:port`, required when type is set |
| transparent options | per-rule toggles, default `true`; ignored for tcp/udp |
| `auth_username`/`auth_password` | both or neither; enables JWT auth for non-loopback clients |

`Rule.Enabled` uses `*bool` to distinguish absent (defaults to true) from explicit false. `mode` field is deprecated and ignored.

---

## 6. Architecture Deep Dive

### Layer Dependency

```
cmd → config → daemon → proxy → plugin
  ├─→ ui      (also depends on daemon + logger)
  └─→ service (stdlib only: systemd/nssm CLI wrappers)
```

### Proxy Interface

Every protocol proxy is a plain struct with exported fields (no constructor). Must satisfy:

```go
Serve(ctx context.Context, listener net.Listener) error  // or *net.UDPConn for UDP
Close() error
ConnCount() int64
Stats() ProxyStatsSnapshot
```

Proxies are created in `Daemon.addRule()` via struct literals. The daemon passes config-derived values (KeepAlive, Dialer) directly into the fields.

### ProxyDialer (Upstream Forward Proxy)

```go
type ProxyDialer interface {
    Dial(network, addr string) (net.Conn, error)
}
```

Implementations: `directDialer` (std `net.Dial`), `socks5Dialer` (golang.org/x/net/proxy), `httpConnectDialer` (custom CONNECT handshake).

Resolution: `ResolveProxyDialer(global ProxyConfig, ruleProxy string) → (ProxyDialer, error)`:
- `ruleProxy == ""` && global enabled → dialer from global
- `ruleProxy == ""` && global disabled → nil (direct)
- `ruleProxy == "direct"` → nil (direct)
- otherwise → parse URL, create dialer

UDP is excluded from proxy support (SOCKS5 UDP ASSOCIATE too complex for the use case).

### Plugin System

```go
type Plugin interface {
    Name() string
    OnConnect(local, remote net.Addr) error
    OnData(direction string, data []byte) ([]byte, error)
    OnClose(local, remote net.Addr, err error)
}
```

`Chain` wraps `[]Plugin` and iterates sequentially. Plugins are registered on the daemon by name and resolved per-rule via `buildPluginChain()`.

### Stats

`ProxyStats` uses `sync/atomic.Int64` fields. `ProxyStatsSnapshot` is a plain value type (safe to copy). Stats are collected during `copyCount` (io.Copy wrapper) and surfaced via `ProxyStatsSnapshot` through IPC/API.

### Daemon Lifecycle

1. `New(cfg)` — creates daemon with parsed config
2. `Start()` — iterates rules; enabled rules get listeners + proxy goroutines; disabled get noopProxy
3. `addRule(rule, preserveOrder)` — creates listener, builds proxy struct, resolves dialer, launches goroutine
4. `Shutdown()` — cancels context, closes all proxies
5. `saveConfig()` — `ExportConfig()` → atomic write (tmp + rename)

### IPC Protocol

JSON-line over TCP. `IPCServer` listens on `control_addr`, one JSON message per connection, one JSON response. `IPCClient` wraps the TCP connection with typed methods (`AddRule`, `ListRules`, etc.).

Message types: `ping`, `add`, `remove`, `list`, `status`, `pause`, `resume`, `stats`, `update`.

### Service Management

`internal/service` exposes a `Manager` interface with `Register`, `Unregister`, and
`Status`. Platform selection is build-tagged: systemd on Linux, nssm on Windows,
unsupported elsewhere. Registration only writes the service definition and calls
the service manager; it never copies the binary or creates a config file.

- Systemd units run `<binary> run --webui --config <config> --listen <addr>`.
- `--user` produces a systemd user unit under `$XDG_CONFIG_HOME/systemd/user`.
- The `Runner` interface is the test seam; tests inject a fake runner plus a temp
  unit directory, so no real systemd/nssm state is touched.

### Transparent Reverse Proxy (HTTP/WS)

`internal/proxy/rewrite.go` holds the per-rule `RewriteConfig` and the
Referer/Origin/Location/Set-Cookie rewrite helpers. `HTTPProxy` uses
`httputil.ReverseProxy.Rewrite` (not `Director`) so the client's
`Forwarded`/`X-Forwarded-*` headers are copied verbatim and no client IP is
appended. A per-request public origin (`scheme://Host`) is carried in the
request context for `ModifyResponse` Location/Set-Cookie rewriting.

`WSProxy` copies client handshake headers (minus hop-by-hop, WebSocket, and
content headers) into `websocket.DialOptions.HTTPHeader`, rewrites
Referer/Origin to the upstream HTTP origin (`ws`→`http`, `wss`→`https`),
forwards subprotocols, and dials the upstream before accepting the client so
the selected subprotocol and upstream `Set-Cookie` headers can be relayed.
Upstream dial failure returns 502.

All options default to true and are per-rule; `RuleDTO`, the IPC message, CLI
`add`/`update`, and the rule modal expose them.

### Web UI Architecture

Single Svelte app, three run modes through the unified Cobra CLI:

| Mode | Command | Build | HTTP | Window |
|------|---------|-------|------|--------|
| Headless daemon | `run` | both | none (IPC only) | none |
| Web UI | `run --webui` | both | `--listen` (default `localhost:9528`) | browser |
| Desktop | `run --gui` | `desktop` only | internal `127.0.0.1:9529`, optional `--listen` | Wails v3 native window |

Running the desktop binary without a subcommand opens the GUI. `run --webui`
is a full daemon: it starts the IPC control server and writes `server.pid_file`
so CLI commands work against it.

All web modes serve the API at `/api/*`, WebSocket at `/ws`, frontend at `/`. The frontend uses `callBinding` which tries Wails bindings first, falls back to HTTP POST.

**API Protocol:** POST `/api/{Service}/{Method}`, body = JSON array of positional args, response = `{"result": <value>}` on success or `{"error": "<message>"}` on failure. Requests must send `Content-Type: application/json` (415 otherwise) and no CORS headers are emitted.

**Authentication:** `internal/ui/auth.go` issues an HS256 JWT whose secret is random per process (tokens die on restart, TTL 12h). When `[server] auth_username/auth_password` are set, `WebServer.guardAuth` requires a token for every `/api/*` and `/ws` request whose `RemoteAddr` is not loopback; `/api/SystemService/Login` and `/api/SystemService/AuthStatus` stay open, and `/ws` accepts `?token=` because browsers cannot set handshake headers. Passwords are compared in constant time, 5 failures lock a client IP for 30s, and the frontend stores the token in localStorage and shows `LoginPage.svelte` when a 401 arrives. Loopback clients (CLI, desktop window) never need a login.

**CRITICAL — Adding a new API method requires all of:**
1. Go method on the service struct (`internal/ui/bindings.go`)
2. Dispatch case in the appropriate `dispatch*Service` function (`internal/ui/webserver.go`)
3. Explicit route registration via `mux.HandleFunc` in `Handler()` (`internal/ui/webserver.go`)
4. Frontend method in `api.ts` (`api.<service>.<method>`)

Missing step 3 is the most common bug — the method compiles but requests return HTML error pages.

---

## 7. Adding a New Feature — Checklist

1. **Config layer** (`internal/config/config.go`): Add struct + fields + validation + default in `Parse`/`ParseString`
2. **Daemon layer** (`internal/daemon/daemon.go`): Wire into `addRule`, update `ExportConfig`, add to `RuleDTO` if rule-scoped
3. **IPC layer** (`internal/daemon/ipc.go`): Add to `IPCMessage` if CLI needs it, update `IPCClient` methods
4. **UI bindings** (`internal/ui/bindings.go`): Expose via service methods, add DTO types
5. **WebServer routes** (`internal/ui/webserver.go`): Add dispatch case AND register route in `Handler()`
6. **Frontend API** (`frontend/src/lib/api.ts`): Add to `RuleDTO`, add `api.*` method
7. **Frontend stores** (`frontend/src/lib/stores/`): Wire new API methods
8. **Frontend UI** (`frontend/src/routes/`, `components/`): Add form fields, display columns
9. **CLI** (`cmd/rproxy/main.go`): Add flags, wire into IPC calls. Service-related
   flags live in `cmd/rproxy/service.go` and the `internal/service` package
10. **Config example** (`config.example.toml`): Add annotated example
11. **Tests**: config parsing, daemon behavior, proxy integration
12. **Docs**: Update CHANGELOG.md, bump version

---

## 8. Logging Rules

**All business code must use `internal/logger`. Never use stdlib `log` or `fmt.Printf` for operational logging.**

- **Rule-scoped:** `logger.Infof/Warnf/Errorf/Debugf(ruleName, format, args...)` — rule field is structured
- **System-scoped:** `logger.SysInfof/SysWarnf/SysErrorf/SysDebugf(format, args...)` — rule field fixed to `"system"`
- **Level semantics:** Info = lifecycle events (start/stop/add rule). Warn = per-connection errors (dial fail, copy error). Error = system failures (config save fail, PANIC).

**Exceptions:** `internal/ui/app.go:43` `log.Fatal(err)` for embed errors before logger init; `cmd/rproxy/main.go` list/status table output to user.

**Output destinations:**
- Server mode: stdout (systemd/docker capture)
- Desktop mode: stdout + `~/.cache/rproxy/rproxy.log` (Windows: `%APPDATA%/rproxy/rproxy.log`) + ring buffer
- Ring buffer: 1000 entries, frontend subscribes via `/ws` WebSocket `log:entry` event

---

## 9. Frontend Deep Dive

### Tech Stack
Svelte 5 (runes mode: `$state`, `$derived`, `$effect`, `$props`), Vite 8, Tailwind CSS 4.

Build output at `frontend/dist/`, copied to `internal/ui/frontend/dist/` and embedded into Go binary via `//go:embed all:frontend/dist`.

### State Management
Plain Svelte stores (`writable` from `svelte/store`). Each store module exports a singleton:

| Store | File | Key methods |
|-------|------|------------|
| `rulesStore` | `stores/rules.ts` | `fetch()`, `add()`, `edit()`, `remove()`, `pause()`, `resume()` |
| `logsStore` | `stores/logs.ts` | `add(entry)`, auto-prunes to 500 |
| `statsStore` | `stores/stats.ts` | `fetch()`, `update(data)` |
| `settingsStore` | `stores/settings.ts` | `setTheme(theme)`, persists to localStorage |

### API Layer

`callBinding(service, method, ...args)` — POST to `/api/{Service}/{Method}` with JSON array body. Returns `data.result` from `{"result": <value>}` response.

`onEvent(name, handler) → cleanup` — module-level WebSocket singleton. Auto-reconnects with exponential backoff (1s → 30s max).

The `isDesktop` flag auto-detects Wails vs browser mode. In Wails mode, dynamically imports binding JS; falls back to HTTP.

### Adding a Page
1. Create `src/routes/NewPage.svelte`
2. Add to `App.svelte` routing logic
3. If needed, add to `Sidebar.svelte` navigation

### CSS Variables
```
var(--bg)          page background
var(--card-bg)     card/section background
var(--text)        primary text
var(--text-muted)  secondary text
var(--border)      borders
var(--accent)      primary action color
var(--error)       error/danger red
var(--success)     success green
var(--warning)     warning yellow
var(--hover-bg)    hover state background
```

---

## 10. Testing Patterns

Tests live in the same package (`package proxy`, not `package proxy_test`). Use real network listeners on `127.0.0.1:0` for random free ports. Use `t.TempDir()` for temp files, `context.WithCancel` for lifecycle.

```go
func TestNewFeature(t *testing.T) {
    // 1. Start upstream echo server
    upstream, _ := net.Listen("tcp", "127.0.0.1:0")
    defer upstream.Close()
    go func() { /* accept + echo */ }()

    // 2. Start rproxy listener
    local, _ := net.Listen("tcp", "127.0.0.1:0")
    defer local.Close()

    // 3. Create proxy, serve
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()
    p := &TCPProxy{Name: "test", LocalAddr: local.Addr().String(), RemoteAddr: upstream.Addr().String()}
    go p.Serve(ctx, local)

    // 4. Connect client, send data, verify
    conn, _ := net.Dial("tcp", local.Addr().String())
    defer conn.Close()
    // ...
}
```

Config tests use `ParseString()` for inline TOML or `t.TempDir()` + `os.WriteFile` + `Parse()`.

**Note:** `go test ./...` may fail on `cmd/rproxy` and `internal/ui` due to go:embed requiring `frontend/dist`. Use `make build-frontend` first, or run core packages only: `go test ./internal/config/ ./internal/proxy/ ...`.

---

## 11. Common Pitfalls

1. **New API method without route registration** — the most common bug. Always add `mux.HandleFunc` in `Handler()` for every new method (see §6, API Protocol section).
2. **Forgetting `build-frontend`** — after frontend changes, run `make build-frontend` before `make build-server`, or the binary embeds stale JS.
3. **Edit tool whitespace issues** — Go files use tabs. The Edit tool may convert tabs to spaces in `old_string`. For tab-indented Go code, prefer `sed` or `python3 -c` for surgical edits.
4. **`ExportConfig` must stay in sync** — when adding config fields, update both the TOML parse path and the `ExportConfig` serialization.
5. **`RuleDTO` must mirror Rule changes** — client-facing DTO must include any new user-visible fields.
6. **UDP proxy exclusion** — UDP does not use ProxyDialer (SOCKS5 UDP ASSOCIATE is out of scope). Proxy config on UDP rules is silently ignored at runtime.
7. **Do not go back to `ReverseProxy.Director`** without handling X-Forwarded-For explicitly: Director auto-appends the client IP. The transparent proxy relies on `Rewrite` + `copyForwardingHeaders` to preserve the client values verbatim.
8. **New rule fields must flow through all layers** — `config.Rule` → `RuleDTO` → UI bindings/websocket dispatch → `api.ts`/RuleModal → IPC/CLI → `ExportConfig`. Missing a layer silently resets the option.

---

## 12. Known Issues

- **`nhooyr.io/websocket` is deprecated** — the library moved to `github.com/coder/websocket`. All WS code currently uses the deprecated import. Migration is tracked separately.

---

## 13. Release Process

1. Add version entry to `CHANGELOG.md` (Keep a Changelog format)
2. Update version in `§1 Project Identity` of this file
3. `git commit -m "docs: bump version to vX.Y.Z"`
4. `git tag -a vX.Y.Z -m "vX.Y.Z — summary"`
5. `make build-server && make build-desktop` (ldflags auto-read git tag)
6. Package desktop archives: `make windows-desktop-package`,
   `make linux-desktop-package`, `make darwin-desktop-package` (each on its
   native runner; see `.github/workflows/release.yml`)
7. Distribute binaries and desktop archives from `build/`

Desktop assets are **always archives with a fixed layout** — `launch`
(launch.exe on Windows) next to `rproxy-desktop` / `rproxy.app` — never bare
desktop binaries or standalone launcher executables.
