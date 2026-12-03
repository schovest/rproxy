# Transparent HTTP/WS Reverse Proxy Design

**Date:** 2026-12-03
**Status:** Approved

## Goal

Make the proxied upstream believe it is serving the visitor directly, and make
the visitor believe the service is hosted on the proxy itself. All new
behaviours are per-rule toggles and default to **enabled**:

- Rewrite `Referer` and `Origin` request headers from the public proxy origin
  to the upstream origin.
- Rewrite absolute `Location` response headers that point at the upstream host
  back to the public proxy origin.
- Rewrite `Set-Cookie` `Domain`/`Secure` attributes to fit the public proxy
  origin.
- Forward WebSocket handshake headers (Cookie, Authorization, Referer, Origin,
  custom headers) and apply the same Referer/Origin rewrites.
- Leave `X-Forwarded-For` exactly as the client sent it; never append the
  client IP. The same applies to `Forwarded`, `X-Forwarded-Host`,
  `X-Forwarded-Proto` (pass-through, not injected).

Only headers whose host matches the public proxy origin are rewritten, so
external referrers/CORS origins and external redirects are left alone.

## Rule Configuration

New flat fields on `config.Rule` (`*bool`, nil → true):

```toml
[[rules]]
name = "site"
local_addr = "127.0.0.1:80"
upstream = "https://baidu.com"
protocol = "http"

# 默认全部开启；仅 HTTP 规则生效
rewrite_referer  = true
rewrite_origin   = true
rewrite_location = true
rewrite_cookie   = true
```

```toml
[[rules]]
name = "ws"
local_addr = "127.0.0.1:8080"
upstream = "wss://example.com/ws"
protocol = "ws"

rewrite_referer   = true
rewrite_origin    = true
forward_ws_headers = true
```

- `rewrite_location` only affects HTTP.
- `rewrite_cookie` affects HTTP response cookies and WebSocket handshake
  response cookies.
- `forward_ws_headers` only affects WS and gates the WS request-header
  forwarding and the WS Referer/Origin rewrites.
- TCP/UDP rules ignore all of these fields.

## Public Origin

For each request, the public origin is derived from the inbound request:

- scheme: `https` when the inbound connection is TLS, otherwise `http`
- host: the inbound `Host` header (including any explicit port)

This is captured in the request context so `ModifyResponse` can use it after
the outbound request's Host has been rewritten to the upstream.

## HTTP Request Rewriting

`HTTPProxy` switches from `httputil.ReverseProxy.Director` to `Rewrite` so the
automatic `X-Forwarded-For` append is disabled:

- URL scheme/host and `Host` header → upstream.
- Existing path-prefix join behaviour is preserved.
- `Forwarded`, `X-Forwarded-For`, `X-Forwarded-Host`, and
  `X-Forwarded-Proto` are copied from the inbound request to the outbound
  request verbatim (the Rewrite path strips them by default).
- `Referer`: if `rewrite_referer` and the value is an absolute URL whose
  host/effective port matches the public origin, replace its scheme/host with
  the upstream HTTP origin; keep path/query/fragment.
- `Origin`: if `rewrite_origin` and the value is an absolute origin whose
  host/effective port matches the public origin, replace it with the upstream
  HTTP origin. `Origin: null` is left untouched.
- External hosts (for example a third-party CDN referrer) are never rewritten.

## Response Rewriting

In `ModifyResponse`, using the captured public origin:

- `Location`: every absolute (or protocol-relative) value whose host/effective
  port matches the configured upstream URL is rewritten to the public origin.
  Relative locations and external hosts are untouched.
- `Set-Cookie`: for every cookie with a `Domain` attribute, replace it with the
  public hostname (preserving a leading dot). If the public host is an IP
  address or a single-label host (`localhost`), remove `Domain` so the browser
  accepts it. Remove `Secure` when the public scheme is `http`; keep it for
  `https`.
- Other cookies/attributes are preserved verbatim.
- When the toggles are off, the corresponding values pass through unchanged.

## WebSocket Transparency

`WSProxy` gains the same `RewriteConfig`. When `forward_ws_headers` is enabled:

1. Copy the client's handshake headers to `websocket.DialOptions.HTTPHeader`,
   excluding hop-by-hop headers, WebSocket handshake headers
   (`Sec-WebSocket-Key/Version/Accept/Extensions/Protocol`), and content
   headers.
2. Apply the `Referer`/`Origin` rewrites using the upstream's HTTP origin
   (`ws` → `http`, `wss` → `https`).
3. Forward the client's requested subprotocols to the upstream and echo the
   upstream-selected subprotocol back to the client.
4. Forward upstream handshake `Set-Cookie` headers to the client (with the
   HTTP cookie rewrite when enabled).

The upstream is dialed before the client handshake is accepted so the selected
subprotocol and upstream cookies are known. If the upstream dial fails, the
client receives `502 Bad Gateway`.

`X-Forwarded-For` and related headers are copied only if the client sent them;
no client IP is appended.

## API / UI

- `daemon.RuleDTO` exposes all five booleans.
- `RuleService.AddRule` / `UpdateRule` accept the five booleans after `proxy`.
  Missing arguments default to `true` for compatibility with older clients.
- The rule modal shows a “透明反代” section for HTTP/WS rules with individual
  checkboxes, initialised from the DTO (missing values default to `true`).
- IPC (`IPCMessage`) and CLI `add`/`update` accept the options. On update,
  omitted options inherit the existing rule's values.

## Tests

- `internal/config`: defaults, explicit false, parse.
- `internal/daemon`: DTO values, update inheritance, ExportConfig output.
- `internal/proxy`: pure rewrite helpers (Referer/Origin/Location/Cookie) and
  integration tests against `httptest` upstreams for HTTP headers, XFF
  passthrough, Location/Set-Cookie, WS header forwarding/subprotocol/cookies.
- `internal/ui`: dispatch accepts the new argument positions and defaults
  missing arguments to `true`.

## Out of Scope

- Rewriting HTML/JS/CSS content bodies.
- `Refresh`, `Content-Location`, CSP, or other response headers.
- Rewriting cookie `Path`/`SameSite`/`Secure` beyond the rules above.
- WebSocket message compression negotiation and redirects during the upstream
  handshake.
