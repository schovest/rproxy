package proxy

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"rproxy/internal/config"
)

// ProxyDialer wraps the logic for establishing connections through a proxy.
type ProxyDialer interface {
	Dial(network, addr string) (net.Conn, error)
}

// directDialer is the zero-value dialer that connects directly.
type directDialer struct{}

func (d directDialer) Dial(network, addr string) (net.Conn, error) {
	return net.Dial(network, addr)
}

func (d directDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, network, addr)
}

// NewProxyDialer creates a ProxyDialer from a ProxyConfig.
func NewProxyDialer(cfg config.ProxyConfig) (ProxyDialer, error) {
	if !cfg.IsEnabled() {
		return directDialer{}, nil
	}
	switch cfg.Type {
	case "socks5":
		return newSOCKS5Dialer(cfg.Address, cfg.Username, cfg.Password)
	case "http":
		return newHTTPConnectDialer(cfg.Address, cfg.Username, cfg.Password)
	default:
		return nil, fmt.Errorf("unsupported proxy type: %q", cfg.Type)
	}
}

// ResolveProxyDialer determines the effective ProxyDialer for a rule.
//   - ruleProxy == "" and global.IsEnabled(): use global config
//   - ruleProxy == "" and !global.IsEnabled(): nil (direct)
//   - ruleProxy == "direct": nil (direct)
//   - otherwise: parse ruleProxy as URL and create dialer
//
// Returns nil when the connection should be direct (no proxy).
func ResolveProxyDialer(global config.ProxyConfig, ruleProxy string) (ProxyDialer, error) {
	if ruleProxy == "" {
		if !global.IsEnabled() {
			return nil, nil
		}
		return NewProxyDialer(global)
	}
	if ruleProxy == "direct" {
		return nil, nil
	}
	u, err := url.Parse(ruleProxy)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL: %w", err)
	}
	cfg := config.ProxyConfig{
		Type:    u.Scheme,
		Address: u.Host,
	}
	if u.User != nil {
		cfg.Username = u.User.Username()
		cfg.Password, _ = u.User.Password()
	}
	return NewProxyDialer(cfg)
}

// contextDialer is implemented by dialers that can honor the caller's context.
type contextDialer interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}

// dialContext adapts a ProxyDialer to the net.DialContext signature used by
// http.Transport.DialContext. The dial is bounded by dialTimeout and aborts
// when ctx is cancelled, so a dead upstream cannot pin a handler forever.
func dialContext(d ProxyDialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		if d == nil {
			d = directDialer{}
		}
		if cd, ok := d.(contextDialer); ok {
			return cd.DialContext(ctx, network, addr)
		}
		return d.Dial(network, addr)
	}
}
