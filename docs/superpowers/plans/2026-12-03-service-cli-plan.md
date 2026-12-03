# rproxy service CLI Implementation Plan

**Design:** `docs/superpowers/specs/2026-12-03-service-cli-design.md`

## Slice 1 — systemd defaults and unit rendering

Tests (`internal/service/systemd_test.go`):

- `TestDefaultConfigPath` — system/user paths (Linux).
- `TestRenderUnitSystem` — exact system unit including `WantedBy`.
- `TestRenderUnitUser` — `WantedBy=default.target`.
- `TestRenderUnitQuotesArguments` — paths with spaces and systemd
  specifier/expansion characters.

Implementation:

- `internal/service/service.go` — `Scope`, `Target`, `Runner`, result types,
  validation helpers, `DefaultConfigPath`, `DefaultListenAddr`.
- `internal/service/systemd.go` — `renderUnit`, `quoteUnitArg`,
  `systemdManager`.

## Slice 2 — systemd register

Tests:

- fresh register writes unit and runs daemon-reload/enable/restart;
- missing config/binary fails;
- existing identical unit is idempotent;
- existing different unit requires `--force`;
- dry-run writes nothing and returns unit/commands;
- `--no-start` enables without starting;
- root requirement error (non-root only);
- user scope uses `systemctl --user` and the user unit path.

Implementation: `systemdManager.Register`, atomic file write.

## Slice 3 — systemd unregister + status

Tests:

- unregister stops/disables/removes unit and reloads;
- idempotent when unit is absent;
- dry-run lists commands and touches nothing;
- status parses `systemctl show` output and reports `not installed`.

Implementation: `Unregister`, `Status`, `systemctl show` parser.

## Slice 4 — nssm backend

Tests:

- register fresh service runs install/set/start commands;
- updating an existing service requires `--force`;
- unregister stops and removes;
- status maps nssm state/start type;
- missing nssm path/binary/config errors.

Implementation: `internal/service/nssm.go` + OS manager selectors.

## Slice 5 — CLI `service` commands

Tests:

- `service register --dry-run` prints the unit and planned commands;
- flag validation (`--user` + Windows is delegated; invalid listen/name errors);
- command aliases exist.

Implementation: `cmd/rproxy/service.go`.

## Slice 6 — run refactor

- Add `daemon.StartControl` + safe PID file writer.
- `cmd/rproxy/main.go`: `run` flags (`--webui`, `--listen`, `--gui`), remove
  `ui` command, unified Cobra `main` for both builds.
- Build-tagged `runGUI` / default-command files.
- `internal/ui/app_server.go` + desktop webOnly branch start IPC/PID control.
- Update Makefile `run-web`.

## Slice 7 — docs

- README: install/service/run usage, Windows nssm.
- CLAUDE.md: directory map, layer dependency, CLI list.
- CHANGELOG: Unreleased entry.

## Verification

```bash
gofmt -l .
go vet ./...
go test -count=1 ./...
GOOS=linux   GOARCH=amd64 go build -tags server -o /dev/null ./cmd/rproxy
GOOS=windows GOARCH=amd64 go build -tags server -o /dev/null ./cmd/rproxy
GOOS=darwin  GOARCH=amd64 go build -tags server -o /dev/null ./cmd/rproxy
GOOS=windows GOARCH=amd64 go build -tags desktop -o /dev/null ./cmd/rproxy
```

Manual (Linux, non-root):

```bash
go build -o build/rproxy ./cmd/rproxy
./build/rproxy service register --user --dry-run -c /tmp/rproxy-config.toml
./build/rproxy service status --user ; echo "exit=$?"
./build/rproxy run --help
```
