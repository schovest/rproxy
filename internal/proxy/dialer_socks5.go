package proxy

import (
	"context"
	"fmt"
	"net"

	"golang.org/x/net/proxy"
)

type socks5Dialer struct {
	dialer proxy.Dialer
}

func newSOCKS5Dialer(address, username, password string) (*socks5Dialer, error) {
	var auth *proxy.Auth
	if username != "" || password != "" {
		auth = &proxy.Auth{
			User:     username,
			Password: password,
		}
	}
	dialer, err := proxy.SOCKS5("tcp", address, auth, proxy.Direct)
	if err != nil {
		return nil, fmt.Errorf("socks5 dialer: %w", err)
	}
	return &socks5Dialer{dialer: dialer}, nil
}

func (d *socks5Dialer) Dial(network, addr string) (net.Conn, error) {
	return d.dialer.Dial(network, addr)
}

func (d *socks5Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if cd, ok := d.dialer.(proxy.ContextDialer); ok {
		return cd.DialContext(ctx, network, addr)
	}
	return d.dialer.Dial(network, addr)
}
