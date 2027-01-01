package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/BurntSushi/toml"

	"rproxy/internal/logger"
)

type ServerConfig struct {
	ControlAddr string `toml:"control_addr"`
	PidFile     string `toml:"pid_file"`

	// AuthUsername/AuthPassword enable JWT authentication for Web API clients
	// that connect from a non-loopback address. Loopback clients are always
	// trusted. Both fields must be set together; leaving them empty disables
	// authentication.
	AuthUsername string `toml:"auth_username,omitempty"`
	AuthPassword string `toml:"auth_password,omitempty"`
}

// AuthEnabled reports whether credentials are configured.
func (s *ServerConfig) AuthEnabled() bool {
	return s.AuthUsername != "" && s.AuthPassword != ""
}

// validateAuth rejects half-configured credentials.
func (s *ServerConfig) validateAuth() error {
	if (s.AuthUsername == "") != (s.AuthPassword == "") {
		return fmt.Errorf("[server] auth_username and auth_password must be set together")
	}
	return nil
}

type Rule struct {
	Name       string   `toml:"name"`
	LocalAddr  string   `toml:"local_addr"`
	RemoteAddr string   `toml:"remote_addr"`
	Upstream   string   `toml:"upstream"`
	Protocol   string   `toml:"protocol"`
	Mode       string   `toml:"mode"`
	Proxy      string   `toml:"proxy,omitempty"`
	Plugins    []string `toml:"plugins"`
	Enabled    *bool    `toml:"enabled,omitempty"`

	// Transparent reverse-proxy options (HTTP/WS only). Nil means enabled,
	// which preserves the "behave like a directly deployed service" default.
	RewriteReferer   *bool `toml:"rewrite_referer,omitempty"`
	RewriteOrigin    *bool `toml:"rewrite_origin,omitempty"`
	RewriteLocation  *bool `toml:"rewrite_location,omitempty"`
	RewriteCookie    *bool `toml:"rewrite_cookie,omitempty"`
	ForwardWSHeaders *bool `toml:"forward_ws_headers,omitempty"`
}

// IsEnabled returns true if the rule is enabled. nil (absent in TOML) is
// treated as enabled for backward compatibility.
func (r *Rule) IsEnabled() bool {
	return r.Enabled == nil || *r.Enabled
}

// IsRewriteReferer reports whether the Referer header should be rewritten to
// the upstream origin. Absent means enabled.
func (r *Rule) IsRewriteReferer() bool {
	return r.RewriteReferer == nil || *r.RewriteReferer
}

// IsRewriteOrigin reports whether the Origin header should be rewritten to the
// upstream origin. Absent means enabled.
func (r *Rule) IsRewriteOrigin() bool {
	return r.RewriteOrigin == nil || *r.RewriteOrigin
}

// IsRewriteLocation reports whether upstream Location headers should be
// rewritten to the public proxy origin. Absent means enabled.
func (r *Rule) IsRewriteLocation() bool {
	return r.RewriteLocation == nil || *r.RewriteLocation
}

// IsRewriteCookie reports whether Set-Cookie Domain/Secure attributes should
// be rewritten for the public proxy origin. Absent means enabled.
func (r *Rule) IsRewriteCookie() bool {
	return r.RewriteCookie == nil || *r.RewriteCookie
}

// IsForwardWSHeaders reports whether client WebSocket handshake headers should
// be forwarded to the upstream. Absent means enabled.
func (r *Rule) IsForwardWSHeaders() bool {
	return r.ForwardWSHeaders == nil || *r.ForwardWSHeaders
}

type TCPConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c TCPConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}

type HTTPConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c HTTPConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}

type WSConfig struct {
	KeepAlive *bool `toml:"keepalive,omitempty"`
}

func (c WSConfig) IsKeepAlive() bool {
	return c.KeepAlive == nil || *c.KeepAlive
}

type ProxyConfig struct {
	Type     string `toml:"type"`
	Address  string `toml:"address"`
	Username string `toml:"username"`
	Password string `toml:"password"`
}

func (p ProxyConfig) IsEnabled() bool {
	return p.Address != ""
}

type Config struct {
	Server ServerConfig `toml:"server"`
	TCP    TCPConfig    `toml:"tcp"`
	HTTP   HTTPConfig   `toml:"http"`
	WS     WSConfig     `toml:"ws"`
	Proxy  ProxyConfig  `toml:"proxy"`
	Rules  []Rule       `toml:"rules"`
}

func boolPtr(v bool) *bool {
	return &v
}

func Parse(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server.ControlAddr == "" {
		cfg.Server.ControlAddr = "127.0.0.1:9527"
	}
	if cfg.Server.PidFile == "" {
		cfg.Server.PidFile = os.TempDir() + "/rproxy.pid"
	}
	if err := cfg.Server.validateAuth(); err != nil {
		return nil, err
	}
	if cfg.TCP.KeepAlive == nil {
		cfg.TCP.KeepAlive = boolPtr(true)
	}
	if cfg.HTTP.KeepAlive == nil {
		cfg.HTTP.KeepAlive = boolPtr(true)
	}
	if cfg.WS.KeepAlive == nil {
		cfg.WS.KeepAlive = boolPtr(true)
	}
	for i := range cfg.Rules {
		if cfg.Rules[i].Enabled == nil {
			cfg.Rules[i].Enabled = boolPtr(true)
		}
	}
	for i := range cfg.Rules {
		cfg.Rules[i].DetectMode()
		if err := cfg.Rules[i].Validate(); err != nil {
			return nil, fmt.Errorf("rule %q: %w", cfg.Rules[i].Name, err)
		}
	}
	return &cfg, nil
}

// ParseString parses a TOML configuration from a string, applying the same
// defaults and validation as Parse.
func ParseString(content string) (*Config, error) {
	var cfg Config
	if err := toml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server.ControlAddr == "" {
		cfg.Server.ControlAddr = "127.0.0.1:9527"
	}
	if cfg.Server.PidFile == "" {
		cfg.Server.PidFile = os.TempDir() + "/rproxy.pid"
	}
	if err := cfg.Server.validateAuth(); err != nil {
		return nil, err
	}
	if cfg.TCP.KeepAlive == nil {
		cfg.TCP.KeepAlive = boolPtr(true)
	}
	if cfg.HTTP.KeepAlive == nil {
		cfg.HTTP.KeepAlive = boolPtr(true)
	}
	if cfg.WS.KeepAlive == nil {
		cfg.WS.KeepAlive = boolPtr(true)
	}
	for i := range cfg.Rules {
		if cfg.Rules[i].Enabled == nil {
			cfg.Rules[i].Enabled = boolPtr(true)
		}
	}
	for i := range cfg.Rules {
		cfg.Rules[i].DetectMode()
		if err := cfg.Rules[i].Validate(); err != nil {
			return nil, fmt.Errorf("rule %q: %w", cfg.Rules[i].Name, err)
		}
	}
	return &cfg, nil
}

func (r *Rule) DetectMode() {
	if r.Mode != "" {
		logger.SysWarnf("mode is deprecated and will be ignored")
	}
}

func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(r.LocalAddr) == "" {
		return fmt.Errorf("local_addr is required")
	}
	switch r.Protocol {
	case "tcp", "udp":
		if strings.TrimSpace(r.RemoteAddr) == "" {
			return fmt.Errorf("remote_addr is required for protocol %q", r.Protocol)
		}
		if strings.TrimSpace(r.Upstream) != "" {
			return fmt.Errorf("upstream must not be set for protocol %q", r.Protocol)
		}
	case "http":
		if strings.TrimSpace(r.Upstream) == "" {
			return fmt.Errorf("upstream is required for protocol %q", r.Protocol)
		}
		u, err := url.Parse(r.Upstream)
		if err != nil {
			return fmt.Errorf("invalid upstream URL: %w", err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("upstream scheme must be http or https for protocol %q, got %q", r.Protocol, u.Scheme)
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return fmt.Errorf("remote_addr must not be set for protocol %q", r.Protocol)
		}
	case "ws":
		if strings.TrimSpace(r.Upstream) == "" {
			return fmt.Errorf("upstream is required for protocol %q", r.Protocol)
		}
		u, err := url.Parse(r.Upstream)
		if err != nil {
			return fmt.Errorf("invalid upstream URL: %w", err)
		}
		if u.Scheme != "ws" && u.Scheme != "wss" {
			return fmt.Errorf("upstream scheme must be ws or wss for protocol %q, got %q", r.Protocol, u.Scheme)
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return fmt.Errorf("remote_addr must not be set for protocol %q", r.Protocol)
		}
	default:
		return fmt.Errorf("protocol must be one of tcp, udp, http, ws, got %q", r.Protocol)
	}
	if r.Proxy != "" && r.Proxy != "direct" {
		u, err := url.Parse(r.Proxy)
		if err != nil {
			return fmt.Errorf("invalid proxy URL: %w", err)
		}
		if u.Scheme != "socks5" && u.Scheme != "http" {
			return fmt.Errorf("proxy type must be socks5 or http, got %q", u.Scheme)
		}
		if u.Host == "" {
			return fmt.Errorf("proxy address is required")
		}
	}
	return nil
}
