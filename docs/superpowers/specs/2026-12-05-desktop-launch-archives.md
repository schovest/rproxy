# Desktop launch archives — design

**Date:** 2026-12-05
**Status:** implemented
**Related:** `cmd/rproxy-launcher/`, `Makefile`, `scripts/make-desktop-package.sh`,
`.github/workflows/release.yml`

## Problem

Desktop releases were inconsistent across platforms and inconvenient for users:

- Windows shipped two loose files (`rproxy-desktop-windows-*.exe` and
  `rproxy-launcher-windows-*.exe`) that had to be downloaded and kept together.
- macOS shipped `rproxy-darwin-*.app.zip` without a launcher.
- Linux shipped no desktop artifact at all (only the server binary), and a bare
  binary loses its executable bit when distributed through some channels.

The Windows launcher exists because some Explorer shells silently refuse to
open a freshly built `rproxy-desktop.exe`; starting it through `CreateProcess`
works. A single, stable entry point is also easier to document: users always
double-click the same thing regardless of platform or architecture.

## Decision

Every desktop release is a **single archive per platform/architecture** with a
**fixed layout at the archive root**:

| Platform | Archive | Contents |
|----------|---------|----------|
| Windows | `rproxy-desktop-windows-<arch>.zip` | `launch.exe`, `rproxy-desktop.exe` |
| Linux | `rproxy-desktop-linux-<arch>.tar.gz` | `launch`, `rproxy-desktop` |
| macOS | `rproxy-desktop-darwin-<arch>.zip` | `launch`, `rproxy.app` |

Users extract the archive and start `launch`; it locates the desktop program in
its own directory. No standalone desktop binary or launcher executables are
published anymore. Server binaries stay bare and unchanged.

### Launcher

`cmd/rproxy-launcher` is now cross-platform and shipped as `launch`:

- **Windows** — starts `rproxy-desktop.exe` via `os/exec` (CreateProcess), shows
  a native message box when the target is missing or fails to start, and is
  built with `-H windowsgui` plus the rproxy icon/version resources.
- **Linux** — starts `rproxy-desktop` in a new session (`Setsid`) so it survives
  the launcher exiting; errors go to stderr.
- **macOS** — when `rproxy.app` exists next to it, starts the bundle through
  `open -a` so Finder/Dock activation behaves normally; otherwise falls back to
  the bare binary. Errors are shown with `osascript` when available.

Target resolution tries fixed names first, then running-architecture names, then
the other architecture, then any `rproxy-desktop*` file (useful for local `make`
builds and older downloads). The launcher never starts itself.

### Packaging

`scripts/make-desktop-package.sh <os> <arch>` keeps packaging logic out of the
Makefile:

1. validates inputs exist in `build/`,
2. stages the files under fixed names in `build/.pkg-<os>-<arch>/`,
3. creates the archive (`zip` for Windows/macOS, `tar.gz` for Linux; macOS uses
   `ditto` to preserve bundle metadata and permissions),
4. verifies the archive's top-level entries are exactly the expected two, so a
   packaging regression fails the release instead of shipping a broken layout.

Make targets: `make launcher`, `{windows,linux,darwin}-launcher`,
`{windows,linux,darwin}-desktop-package`, `make desktop-packages` (builds what
the host can build; missing arches are skipped with a message).

### Release CI

- The existing Ubuntu job builds Windows desktop + launchers and packages two
  zips; it uploads only server binaries and desktop archives.
- A new `ubuntu-24.04` job installs `libgtk-4-dev` + `libwebkitgtk-6.0-dev`
  (GTK4/WebKitGTK 6.0 backend used by Wails v3 on Linux), builds and packages
  the Linux amd64 desktop archive. Linux arm64 desktop is not built in CI (needs
  an arm64 toolchain and webkit sysroot); the Makefile skips it gracefully.
- The macOS job builds desktop + launchers, wraps the desktop binaries in
  `rproxy.app`, and packages `launch` + `rproxy.app` per arch with `ditto`.
- The release job waits for all three, flattens their artifacts and writes
  `checksums.txt`.

## Consequences

- Release notes/download table now point at archives; the README explains the
  `launch` entry point on each platform and lists the Linux runtime dependency
  on GTK4/WebKitGTK 6.0.
- Users must extract an archive before running the desktop app. The macOS `.app`
  keeps its unsigned-bundle first-run flow (right-click → Open).
- `make install` is unchanged: installed binaries live on `PATH`, where a
  launcher is unnecessary.

## Testing

- `cmd/rproxy-launcher/resolve_test.go` — fixed/arch/glob fallback resolution,
  `.app` preference, self-exclusion, running-arch preference.
- `cmd/rproxy-launcher/start_unix_test.go` — the Unix launcher actually starts a
  fake desktop binary with the launcher's directory as cwd and forwards args.
- Packaging is verified locally for Windows/Linux (real or stub binaries) and
  the layout check is exercised with a deliberately wrong archive root.
