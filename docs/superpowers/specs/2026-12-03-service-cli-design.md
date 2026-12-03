# rproxy service CLI Design

**Date:** 2026-12-03
**Status:** Approved

## Goal

Make rproxy deployable as a system service from the command line, and unify the
daemon/Web UI/GUI entry points:

- `rproxy service register` — register, enable, and start the service.
- `rproxy service unregister` — stop, disable, and remove the service.
- `rproxy service status` — show installed/running/enabled state.
- The service manager is systemd on Linux and [nssm](https://nssm.cc/) on
  Windows. The service commands only manage the service registration
  (unit file / service entry + systemctl/nssm calls); they do **not** install
  the binary or create configuration files.
- systemd units run `rproxy run --webui` by default.
- Replace `rproxy ui` with `rproxy run --webui`.
- Add `rproxy run --gui` for the desktop build.

## CLI Changes

### `rproxy run`

```
rproxy run [flags]
  -c, --config PATH    Config file (default "config.toml")
      --control ADDR   Override IPC control address
      --webui          Also serve the Web UI (and IPC/PID control endpoint)
      --listen ADDR    Web UI listen address (default "localhost:9528")
      --gui            Run the native desktop window (desktop build only)
```

- `--webui` and `--gui` are mutually exclusive.
- `--listen` requires `--webui` or `--gui` (in GUI mode it additionally starts
  an external HTTP listener).
- Plain `rproxy run` keeps the current headless daemon behavior.
- `rproxy ui` is removed.

### `rproxy service`

```
rproxy service <register|unregister|status> [flags]

Persistent flags:
      --user           per-user service (systemd --user; Linux only)
      --name NAME      service name (default "rproxy")
      --nssm PATH      path to nssm executable (Windows only)

register flags:
  -c, --config PATH    config file used by the service
      --bin PATH       binary used in ExecStart (default: current executable)
      --listen ADDR    Web UI listen address (default "localhost:9528")
      --force          overwrite an existing unit/service with different settings
      --no-start       enable but do not start the service
      --dry-run        print the unit and commands without changing anything

unregister flags:
      --dry-run

status flags:
      (uses the persistent flags)
```

Aliases: `register` ↔ `install`, `unregister` ↔ `uninstall`.

### Unified entry point

`cmd/rproxy` gets a single Cobra entry point for both build variants:

- No arguments: desktop build opens the GUI; server build prints help.
- `run --gui` on the server build returns a clear error telling the user to
  build with `-tags desktop`.
- `run --webui` works in both builds (desktop binary runs headless).

## Service Manager Abstraction

New package `internal/service`:

```go
type Manager interface {
    Register(opts RegisterOptions) (*RegisterResult, error)
    Unregister(opts UnregisterOptions) (*UnregisterResult, error)
    Status(t Target) (*Status, error)
}
```

- `New(ManagerOptions)` selects systemd (`//go:build linux`) or nssm
  (`//go:build windows`); other platforms return an unsupported error.
- All external commands go through a `Runner` interface
  (`Run(name string, args ...string) (string, error)`). Tests inject a fake
  runner and temp directories; production uses `os/exec`.
- The `service` package does not import `internal/config`; the CLI validates
  the config file before calling the manager (the manager only verifies that
  binary and config exist and resolve the paths to absolute form).

### Linux / systemd

Paths:

| Scope  | Config                              | Unit                                   |
|--------|-------------------------------------|----------------------------------------|
| system | `/etc/rproxy/config.toml`           | `/etc/systemd/system/rproxy.service`   |
| user   | `$XDG_CONFIG_HOME/rproxy/config.toml` | `$XDG_CONFIG_HOME/systemd/user/rproxy.service` |

Unit template:

```ini
[Unit]
Description=rproxy reverse proxy (web UI)
Documentation=https://github.com/schovest/rproxy
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/rproxy run --webui --config /etc/rproxy/config.toml --listen localhost:9528
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
```

- User units use `WantedBy=default.target` and `systemctl --user`.
- Arguments are quoted with systemd escaping (`%` → `%%`, `$` → `$$`, spaces
  and quotes via double quotes).
- Register writes the unit atomically, then `daemon-reload`, `enable`, and
  `restart` (unless `--no-start`).
- An existing unit is only overwritten with `--force` unless the generated
  content is identical.
- System scope requires root; `--user` must not be run as root.
- Unregister stops and disables the unit (ignoring “not loaded” style errors),
  removes the unit file and runs `daemon-reload`. It is idempotent when the
  service is not installed.
- Status reads `systemctl show --property=LoadState,ActiveState,SubState,
  UnitFileState,MainPID,FragmentPath`.

### Windows / nssm

- The service manager shell is `nssm` (resolved from `--nssm`, `PATH`, or
  `nssm.exe` next to `rproxy.exe`).
- Register:
  1. `nssm install <name> <binary>` (or `nssm set` when updating with
     `--force`)
  2. `nssm set <name> Application <binary>`
  3. `nssm set <name> AppParameters run --webui --config <config> --listen <addr>`
  4. `nssm set <name> AppDirectory <binary dir>`
  5. `nssm set <name> Start SERVICE_AUTO_START`
  6. redirect stdout/stderr to `<config dir>\rproxy.out.log` / `rproxy.err.log`
  7. `nssm start` / `nssm restart` unless `--no-start`.
- Unregister: `nssm stop`, `nssm remove <name> confirm`.
- Status: `nssm status` + `nssm get <name> Start`.
- Per-user services are not supported on Windows.

## Web UI Daemon Control

`run --webui` must behave like a daemon, not only an HTTP server:

- Start the IPC control server on `server.control_addr`.
- Write the PID/control-address file at `server.pid_file`.
- Shutdown cleanly on SIGINT/SIGTERM.

A new `daemon.StartControl` helper centralizes this for plain `run` and both
web-UI run paths. PID files are written atomically via a temp file + rename.
GUI mode does not start the IPC/pid control endpoint to avoid clobbering a
running system service.

## Validation / Warnings

- Service names are limited to `[A-Za-z0-9][A-Za-z0-9_.-]*` (safe for unit
  paths and systemctl/nssm arguments).
- `--listen` must be `host:port`; the port must be numeric.
- A warning is printed when the Web UI binds to a non-loopback address, since
  the UI has no authentication.
- A warning is printed for per-user services about `loginctl enable-linger`.

## Out of Scope

- Installing/copying the rproxy binary or generating config files.
- launchd (macOS) and other init systems.
- Authenticating the Web UI.

## Test Seams

1. `internal/service` public behavior with a fake `Runner` and temp unit
   directories: unit rendering, register/unregister/status for systemd and
   nssm, force/dry-run behavior.
2. CLI `rproxy service register --dry-run` executed through Cobra with captured
   output; no real system mutation.
