# Upstream Proxy Support Design

## Summary

Add configurable upstream proxy support (SOCKS5 and HTTP CONNECT) to rproxy, allowing all proxy rules to route traffic through a forward proxy server. Global default in `[proxy]` section with per-rule override.

## Motivation

rproxy currently connects directly to upstream servers. When deployed in restricted networks (corporate firewalls, NAT environments), it needs to route traffic through an existing forward proxy to reach external upstream services.

## Configuration

### Global Proxy Config

New `[proxy]` TOML section:

```toml
[proxy]
type     = "socks5"          # socks5 | http
address  = "127.0.0.1:1080" # host:port
username = ""                # optional
password = ""                # optional
```

- `type`: `socks5` (SOCKS5 proxy) or `http` (HTTP CONNECT proxy)
- `address`: proxy server address in `host:port` format, required when proxy is enabled
- `username`/`password`: optional authentication credentials

`ProxyConfig.IsEnabled()` returns `true` when `Address != ""`.

### Per-Rule Override

New `proxy` field on `[[rules]]`:

```toml
[[rules]]
name = "rule-a"
proxy = ""                          # empty = inherit global

[[rules]]
name = "rule-b"
proxy = "direct"                    # bypass proxy, direct connection

[[rules]]
name = "rule-c"
proxy = "socks5://10.0.0.1:1080"   # custom proxy override (URL format)
```

- Empty string: inherit global `[proxy]` config
- `"direct"`: bypass proxy, connect directly
- URL format (`socks5://...` or `http://...`): override with custom proxy; may include userinfo for credentials (`socks5://user:pass@host:port`)

### Config Struct Changes

```go
type ProxyConfig struct {
    Type     string `toml:"type"`
    Address  string `toml:"address"`
    Username string `toml:"username"`
    Password string `toml:"password"`
}

func (p ProxyConfig) IsEnabled() bool {
    return p.Address != ""
}
```

`Config` gains: `Proxy ProxyConfig `toml:"proxy"``

`Rule` gains: `Proxy string `toml:"proxy,omitempty"``

### Validation

- `Rule.Validate()`: if `proxy` is non-empty and not `"direct"`, parse as URL; scheme must be `socks5` or `http`; host:port must be valid
- UDP rules with proxy: `Validate` emits a warning (UDP proxy not supported), proxy field is ignored at runtime

### Backward Compatibility

- Old configs without `[proxy]` section: `ProxyConfig.Address == ""`, `IsEnabled() == false`, behavior identical to previous version
- Old rules without `proxy` field: empty string, `ResolveProxyDialer` returns nil dialer (direct connection)
- `ExportConfig` only emits `[proxy]` section when `IsEnabled()` is true

## Proxy Dialer

### Interface

New file `internal/proxy/dialer.go`:

```go
type ProxyDialer interface {
    Dial(network, addr string) (net.Conn, error)
}
```

### Factory

```go
func NewProxyDialer(cfg config.ProxyConfig) (ProxyDialer, error)
```

- `socks5`: uses `golang.org/x/net/proxy.SOCKS5`
- `http`: custom HTTP CONNECT implementation — connect to proxy, send `CONNECT host:port HTTP/1.1`, read 200 response, return raw net.Conn

### Resolver

```go
func ResolveProxyDialer(global config.ProxyConfig, ruleProxy string) (ProxyDialer, error)
```

- `ruleProxy == ""` and `global.IsEnabled()`: create dialer from global config
- `ruleProxy == ""` and `!global.IsEnabled()`: return nil (direct)
- `ruleProxy == "direct"`: return nil (direct)
- Otherwise: parse URL, create dialer from URL components

### File Layout

- `internal/proxy/dialer.go` — interface, factory, resolver
- `internal/proxy/dialer_socks5.go` — SOCKS5 dialer implementation
- `internal/proxy/dialer_http.go` — HTTP CONNECT dialer implementation

## Protocol Integration

### TCP (`tcp.go`)

- `TCPProxy` gains `Dialer ProxyDialer` field
- `handleConn`: replace `net.Dial("tcp", p.RemoteAddr)` with conditional:
  - `p.Dialer != nil` → `p.Dialer.Dial("tcp", p.RemoteAddr)`
  - `p.Dialer == nil` → `net.Dial("tcp", p.RemoteAddr)` (unchanged)

### UDP (`udp.go`)

- No changes. UDP proxy (SOCKS5 UDP ASSOCIATE) is out of scope due to complexity.
- Config validation warns if `proxy` is set on UDP rules.

### HTTP (`http.go`)

- `HTTPProxy` gains `Dialer ProxyDialer` field
- In `Serve`, when building `http.Transport`: set `DialContext` to use `p.Dialer.Dial` when dialer is non-nil
- CONNECT tunnel handles TLS automatically through Go's `http.Transport`

### WebSocket (`ws.go`)

- `WSProxy` gains `Dialer ProxyDialer` field
- Inject dialer into custom `http.Transport` used by `websocket.Dialer`

### Daemon (`daemon.go`)

- `addRule`: call `ResolveProxyDialer(d.cfg.Proxy, rule.Proxy)`, pass resulting dialer to proxy struct
- `ExportConfig`: emit `[proxy]` section when enabled; emit per-rule `proxy` field when non-empty

## Error Handling & Logging

### Config Validation

- Invalid proxy URL: `"rule %q: invalid proxy URL: %w"`
- Bad scheme: `"rule %q: proxy type must be socks5 or http, got %q"`
- Missing address: `"rule %q: proxy address is required"`

### Runtime

- SOCKS5 handshake failure: `logger.Warnf(name, "proxy dial %s: %v", addr, err)`, connection terminated
- HTTP CONNECT non-200: `logger.Warnf(name, "proxy CONNECT %s: got %d", addr, statusCode)`
- Proxy unreachable: same warn-level, daemon does not crash

## Testing

### Unit Tests (`internal/proxy/`)

- `dialer_test.go`: `ResolveProxyDialer` three branches (empty=global, direct=nil, custom URL); URL parsing validation
- `dialer_socks5_test.go`: local SOCKS5 proxy + real listener, verify traffic flows through proxy
- `dialer_http_test.go`: local HTTP CONNECT proxy (built with `httputil`), verify CONNECT handshake and tunnel

### Integration Tests

- `tcp_test.go`, `http_test.go`, `ws_test.go`: add one test case each with proxy dialer, verify end-to-end traffic through proxy

### Config Tests (`internal/config/`)

- Parse config with `[proxy]` section
- Parse config without `[proxy]` section (backward compat)
- Validate rule `proxy` field: empty, "direct", valid URL, invalid URL

### New Dependency

- `golang.org/x/net` — Go official extended library for SOCKS5 dialer

## CLI Changes

- `add` subcommand: new `--proxy` flag (same values as TOML field)
- `list` / `status` output: add proxy column

## Web UI Changes

- Rule edit form: new Proxy field (dropdown: default / direct / custom + URL input)
- Rule list: proxy status indicator
- System settings page: `[proxy]` global config section

## IPC Changes

- `RuleDTO`: add `Proxy string` field
- New commands: `GetProxyConfig` / `SetProxyConfig` for global proxy config read/write
