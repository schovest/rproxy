# Transparent HTTP/WS Reverse Proxy Implementation Plan

**Design:** `docs/superpowers/specs/2026-12-03-http-transparent-proxy-design.md`

## Slice 1 — Config model

Tests:

- default values are `true` for all five options;
- explicit `false` in TOML is preserved;
- unknown/missing fields parse.

Implementation:

- `config.Rule` fields + `Is*()` helpers.
- `config.example.toml` comments.

## Slice 2 — Daemon / DTO / IPC

Tests:

- `RuleDTO` exposes the options and defaults;
- `UpdateRule` inherits omitted options from the old rule;
- `ExportConfig` writes the relevant options for HTTP/WS rules;
- IPC client/server round-trips pointer values.

Implementation:

- `RuleDTO` fields.
- `addRule` passes `proxy.RewriteConfig` to HTTP/WS proxies.
- `UpdateRule` merge.
- `ExportConfig`.
- `IPCMessage` fields; CLI add/update flags.

## Slice 3 — Proxy rewrite helpers

Tests:

- `rewriteRefererValue`, `rewriteOriginValue`;
- `rewriteLocationValue`;
- `rewriteSetCookieValue`;
- host/port matching (default ports, external hosts, IP/localhost domains).

Implementation:

- `internal/proxy/rewrite.go` with the helpers and `RewriteConfig`.
- Public-origin context capture.

## Slice 4 — HTTP proxy integration

Tests:

- Referer/Origin rewrite to upstream HTTP origin;
- external Referer/Origin untouched;
- X-Forwarded-For passed through verbatim, never appended;
- Forwarded / X-Forwarded-Host / X-Forwarded-Proto pass-through;
- Location rewritten to public origin, external/relative untouched;
- Set-Cookie Domain/Secure rewritten;
- toggles disabled = pass-through.

Implementation:

- Switch `HTTPProxy` to `httputil.ReverseProxy.Rewrite`.
- Request header copies/rewrites.
- `ModifyResponse` Location/Set-Cookie rewriting.

## Slice 5 — WebSocket proxy

Tests:

- handshake Cookie/Authorization/custom headers reach the upstream;
- Referer/Origin rewritten to the upstream HTTP origin;
- requested/selected subprotocol is relayed;
- upstream Set-Cookie is forwarded and rewritten;
- `forward_ws_headers=false` = legacy behaviour.

Implementation:

- `WSProxy.Rewrite`.
- Header copy/exclusion helpers.
- Dial-before-accept flow; 502 on upstream failure.

## Slice 6 — UI bindings / dispatch

Tests:

- `RuleService.AddRule`/`UpdateRule` argument order;
- missing new args default to `true`.

Implementation:

- `RuleService` signatures + pointer construction.
- `dispatchRuleService` length checks + `boolArg`.
- HTTP API docs comments.

## Slice 7 — Frontend

- `RuleDTO` type and `RewriteOptions` payload.
- `api.rules.add/update` and `rulesStore.add/edit` extra argument.
- `RuleModal.svelte` “透明反代” checkbox section for HTTP/WS.
- Build assets (`npm run build`, copy to `internal/ui/frontend/dist`).

## Slice 8 — Docs

- README transparent proxy section and config table.
- CLAUDE.md schema/feature checklist.
- CHANGELOG entry.

## Verification

```bash
gofmt -l cmd internal
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./internal/proxy/ ./internal/config/ ./internal/daemon/ ./internal/ui/ ./cmd/rproxy/
GOOS=windows GOARCH=amd64 go build -tags server -o /dev/null ./cmd/rproxy
GOOS=windows GOARCH=amd64 go build -tags desktop -o /dev/null ./cmd/rproxy
(cd frontend && npm run build)
```

Manual:

- run a local upstream that records headers and emits Location/Set-Cookie;
- start rproxy with a temp config and curl through it;
- verify Referer/Origin/XFF/Location/Set-Cookie;
- open the Web UI rule modal and verify the switches round-trip.
