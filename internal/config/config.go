package config

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

type ServerConfig struct {
	ControlAddr string `toml:"control_addr"`
	PidFile     string `toml:"pid_file"`
}

type Rule struct {
	Name       string   `toml:"name"`
	LocalAddr  string   `toml:"local_addr"`
	RemoteAddr string   `toml:"remote_addr"`
	Protocol   string   `toml:"protocol"`
	Mode       string   `toml:"mode"`
	Plugins    []string `toml:"plugins"`
}

type Config struct {
	Server ServerConfig `toml:"server"`
	Rules  []Rule       `toml:"rules"`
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
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		r.Mode = "ip"
		return
	}
	if net.ParseIP(host) != nil {
		r.Mode = "ip"
	} else {
		r.Mode = "domain"
	}
}

func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(r.LocalAddr) == "" {
		return fmt.Errorf("local_addr is required")
	}
	if strings.TrimSpace(r.RemoteAddr) == "" {
		return fmt.Errorf("remote_addr is required")
	}
	switch r.Protocol {
	case "tcp", "udp":
	default:
		return fmt.Errorf("protocol must be tcp or udp, got %q", r.Protocol)
	}
	switch r.Mode {
	case "", "ip", "domain":
	default:
		return fmt.Errorf("mode must be ip or domain, got %q", r.Mode)
	}
	return nil
}

func (r *Rule) Host() string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
