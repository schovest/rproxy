package daemon

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

	"rproxy/internal/config"
	"rproxy/internal/plugin"
	"rproxy/internal/proxy"
)

// RuleInfo holds the runtime state for a single forwarding rule.
type RuleInfo struct {
	Rule     config.Rule
	Listener any // net.Listener for TCP, *net.UDPConn for UDP
	StartedAt time.Time
	Proxy    interface {
		Close() error
		ConnCount() int64
		Stats() proxy.ProxyStatsSnapshot
	}
}

// noopProxy is a placeholder proxy used for rules that are loaded but
// disabled/paused. It satisfies the Proxy interface to prevent nil-pointer
// panics in ListRules/ListRuleDTOs.
type noopProxy struct{}

func (n *noopProxy) Close() error                    { return nil }
func (n *noopProxy) ConnCount() int64                { return 0 }
func (n *noopProxy) Stats() proxy.ProxyStatsSnapshot { return proxy.ProxyStatsSnapshot{} }

// boolPtr returns a pointer to a bool value.
func boolPtr(v bool) *bool {
	return &v
}

// Daemon is the core runtime that manages rules, their lifecycle, and the
// plugin registry.
type Daemon struct {
	cfg        *config.Config
	rules      map[string]*RuleInfo
	rulesMu    sync.RWMutex
	ctx        context.Context
	cancel     context.CancelFunc
	pluginReg  map[string]plugin.Plugin
	startedAt  time.Time
	configPath string
}

// New creates a new Daemon from a parsed Config. An optional config path can
// be provided to enable auto-saving of rule changes back to the TOML file.
func New(cfg *config.Config, configPath ...string) *Daemon {
	cp := ""
	if len(configPath) > 0 {
		cp = configPath[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Daemon{
		cfg:        cfg,
		rules:      make(map[string]*RuleInfo),
		ctx:        ctx,
		cancel:     cancel,
		pluginReg:  make(map[string]plugin.Plugin),
		startedAt:  time.Now(),
		configPath: cp,
	}
}

// Context returns the daemon's context, which is cancelled on Shutdown.
func (d *Daemon) Context() context.Context {
	return d.ctx
}

// Start launches all rules from the daemon's configuration. Rules with
// enabled=false are loaded into the rules map with a noopProxy so they appear
// in listings but do not bind to the network. Errors for individual rules are
// logged as warnings; the daemon continues with the rules that started
// successfully.
func (d *Daemon) Start() error {
	for i := range d.cfg.Rules {
		rule := d.cfg.Rules[i]
		if !rule.IsEnabled() {
			d.rulesMu.Lock()
			d.rules[rule.Name] = &RuleInfo{
				Rule:  rule,
				Proxy: &noopProxy{},
			}
			d.rulesMu.Unlock()
			log.Printf("[%s] rule loaded (disabled)", rule.Name)
			continue
		}
		if err := d.addRule(rule); err != nil {
			log.Printf("WARN: failed to start rule %q: %v", rule.Name, err)
		}
	}
	log.Printf("daemon started with %d/%d rules active", len(d.rules), len(d.cfg.Rules))
	return nil
}

func (d *Daemon) addRule(rule config.Rule) error {
	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	if _, exists := d.rules[rule.Name]; exists {
		return fmt.Errorf("rule %q already exists", rule.Name)
	}

	var listener any
	var pxy interface {
		Close() error
		ConnCount() int64
		Stats() proxy.ProxyStatsSnapshot
	}

	switch rule.Protocol {
	case "tcp":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		tcpProxy := &proxy.TCPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
		}
		pxy = tcpProxy
		go func() {
			if err := tcpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] tcp proxy exited: %v", rule.Name, err)
			}
		}()

	case "udp":
		addr, err := net.ResolveUDPAddr("udp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", rule.LocalAddr, err)
		}
		l, err := net.ListenUDP("udp", addr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		udpProxy := &proxy.UDPProxy{
			Name:       rule.Name,
			LocalAddr:  rule.LocalAddr,
			RemoteAddr: rule.RemoteAddr,
			Plugins:    d.buildPluginChain(rule),
		}
		pxy = udpProxy
		go func() {
			if err := udpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] udp proxy exited: %v", rule.Name, err)
			}
		}()

	case "http":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		httpProxy := &proxy.HTTPProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
		}
		pxy = httpProxy
		go func() {
			if err := httpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] http proxy exited: %v", rule.Name, err)
			}
		}()

	case "ws":
		l, err := net.Listen("tcp", rule.LocalAddr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", rule.LocalAddr, err)
		}
		listener = l
		wsProxy := &proxy.WSProxy{
			Name:      rule.Name,
			LocalAddr: rule.LocalAddr,
			Upstream:  rule.Upstream,
			Plugins:   d.buildPluginChain(rule),
		}
		pxy = wsProxy
		go func() {
			if err := wsProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				log.Printf("[%s] ws proxy exited: %v", rule.Name, err)
			}
		}()
	}

	d.rules[rule.Name] = &RuleInfo{
		Rule:      rule,
		Listener:  listener,
		StartedAt: time.Now(),
		Proxy:     pxy,
	}
	dest := rule.RemoteAddr
	if dest == "" {
		dest = rule.Upstream
	}
	log.Printf("[%s] rule added: %s -> %s (%s)", rule.Name, rule.LocalAddr, dest, rule.Protocol)
	return nil
}

// AddRule validates and adds a rule at runtime, then persists the config.
func (d *Daemon) AddRule(rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := d.addRule(rule); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}

// UpdateRule replaces an existing rule with a new configuration.
func (d *Daemon) UpdateRule(originalName string, rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}

	// Stop the old rule
	d.rulesMu.Lock()
	info, exists := d.rules[originalName]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", originalName)
	}
	if info.Listener != nil {
		if err := info.Proxy.Close(); err != nil {
			log.Printf("[%s] close proxy for update: %v", originalName, err)
		}
	}
	delete(d.rules, originalName)
	d.rulesMu.Unlock()

	// Start the new rule
	if err := d.addRule(rule); err != nil {
		return err
	}

	d.saveConfig()
	return nil
}

// RemoveRule stops and removes a rule by name, then persists the config.
func (d *Daemon) RemoveRule(name string) error {
	d.rulesMu.Lock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", name)
	}
	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] close proxy: %v", name, err)
	}
	delete(d.rules, name)
	log.Printf("[%s] rule removed", name)
	d.rulesMu.Unlock()

	d.saveConfig()
	return nil
}

// PauseRule stops a rule's listener and proxy but keeps it in the rules map
// so it can be resumed later. Updates Enabled=false and persists the config.
func (d *Daemon) PauseRule(name string) error {
	d.rulesMu.Lock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", name)
	}
	if err := info.Proxy.Close(); err != nil {
		log.Printf("[%s] pause close: %v", name, err)
	}
	info.Listener = nil
	info.StartedAt = time.Time{}
	info.Rule.Enabled = boolPtr(false)
	log.Printf("[%s] rule paused", name)
	d.rulesMu.Unlock()

	d.saveConfig()
	return nil
}

// ResumeRule restarts a previously paused rule. Updates Enabled=true and
// persists the config.
func (d *Daemon) ResumeRule(name string) error {
	d.rulesMu.RLock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.RUnlock()
		return fmt.Errorf("rule %q not found", name)
	}
	rule := info.Rule
	rule.Enabled = boolPtr(true)
	d.rulesMu.RUnlock()

	d.rulesMu.Lock()
	delete(d.rules, name)
	d.rulesMu.Unlock()

	if err := d.addRule(rule); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}

// GetStats returns proxy statistics for all rules.
func (d *Daemon) GetStats() map[string]proxy.ProxyStatsSnapshot {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	result := make(map[string]proxy.ProxyStatsSnapshot, len(d.rules))
	for name, info := range d.rules {
		result[name] = info.Proxy.Stats()
	}
	return result
}

// Uptime returns the duration since the daemon was created.
func (d *Daemon) Uptime() time.Duration {
	return time.Since(d.startedAt)
}

// ListRules returns a snapshot of all active rules.
func (d *Daemon) ListRules() []RuleInfo {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	var result []RuleInfo
	for _, info := range d.rules {
		result = append(result, *info)
	}
	return result
}

// RuleDTO is a JSON-safe representation of a rule for IPC.
type RuleDTO struct {
	Name       string `json:"name"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol"`
	Enabled    bool   `json:"enabled"`
	Active     bool   `json:"active"`
	ConnCount  int64  `json:"conn_count"`
	BytesIn    int64  `json:"bytes_in"`
	BytesOut   int64  `json:"bytes_out"`
	ConnTotal  int64  `json:"conn_total"`
}

// ListRuleDTOs returns a JSON-safe snapshot of all active rules.
func (d *Daemon) ListRuleDTOs() []RuleDTO {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	var result []RuleDTO
	for _, info := range d.rules {
		st := info.Proxy.Stats()
		result = append(result, RuleDTO{
			Name:       info.Rule.Name,
			LocalAddr:  info.Rule.LocalAddr,
			RemoteAddr: info.Rule.RemoteAddr,
			Protocol:   info.Rule.Protocol,
			Upstream:   info.Rule.Upstream,
			Enabled:    info.Rule.IsEnabled(),
			Active:     info.Listener != nil,
			ConnCount:  st.ConnCount,
			BytesIn:    st.BytesIn,
			BytesOut:   st.BytesOut,
			ConnTotal:  st.ConnTotal,
		})
	}
	return result
}

// ExportConfig serializes the current daemon configuration as TOML.
func (d *Daemon) ExportConfig() (string, error) {
	var buf bytes.Buffer
	buf.WriteString("[server]\n")
	buf.WriteString(fmt.Sprintf("control_addr = %q\n", d.cfg.Server.ControlAddr))
	buf.WriteString(fmt.Sprintf("pid_file = %q\n\n", d.cfg.Server.PidFile))

	for _, info := range d.ListRules() {
		buf.WriteString("[[rules]]\n")
		buf.WriteString(fmt.Sprintf("name = %q\n", info.Rule.Name))
		buf.WriteString(fmt.Sprintf("local_addr = %q\n", info.Rule.LocalAddr))
		if info.Rule.RemoteAddr != "" {
			buf.WriteString(fmt.Sprintf("remote_addr = %q\n", info.Rule.RemoteAddr))
		}
		if info.Rule.Upstream != "" {
			buf.WriteString(fmt.Sprintf("upstream = %q\n", info.Rule.Upstream))
		}
		buf.WriteString(fmt.Sprintf("protocol = %q\n", info.Rule.Protocol))
		if !info.Rule.IsEnabled() {
			buf.WriteString("enabled = false\n")
		}
		buf.WriteString("\n")
	}
	return buf.String(), nil
}

// saveConfig serializes the daemon's current rules to the TOML config file at
// configPath (if set). It uses an atomic write (tmp + rename) to avoid
// truncation on failure.
func (d *Daemon) saveConfig() {
	if d.configPath == "" {
		return
	}

	d.rulesMu.RLock()
	rules := make([]config.Rule, 0, len(d.rules))
	for _, info := range d.rules {
		r := info.Rule
		// Normalize enabled: omit when true (default in TOML) so the
		// saved file stays clean for the common case.
		if r.Enabled != nil && *r.Enabled == true {
			r.Enabled = nil
		}
		rules = append(rules, r)
	}
	serverCfg := d.cfg.Server
	d.rulesMu.RUnlock()

	cfg := &config.Config{
		Server: serverCfg,
		Rules:  rules,
	}

	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		log.Printf("ERROR: failed to encode config: %v", err)
		return
	}

	tmpPath := d.configPath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0644); err != nil {
		log.Printf("ERROR: failed to write config tmp: %v", err)
		return
	}
	if err := os.Rename(tmpPath, d.configPath); err != nil {
		log.Printf("ERROR: failed to rename config: %v", err)
		return
	}
}

// ImportConfig replaces the current configuration with the provided TOML
// content, restarts all rules, and persists the config.
func (d *Daemon) ImportConfig(tomlContent string) error {
	cfg, err := config.ParseString(tomlContent)
	if err != nil {
		return err
	}
	for _, info := range d.ListRules() {
		d.RemoveRule(info.Rule.Name)
	}
	d.cfg = cfg
	if err := d.Start(); err != nil {
		return err
	}
	d.saveConfig()
	return nil
}

// Shutdown gracefully stops all proxies and cancels the daemon context.
func (d *Daemon) Shutdown() {
	log.Println("daemon shutting down...")
	d.cancel()

	d.rulesMu.Lock()
	defer d.rulesMu.Unlock()

	for name, info := range d.rules {
		if err := info.Proxy.Close(); err != nil {
			log.Printf("[%s] close: %v", name, err)
		}
	}
	log.Println("daemon stopped")
}

// WaitForSignal blocks until SIGINT or SIGTERM is received, then calls
// Shutdown.
func (d *Daemon) WaitForSignal() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("received signal: %v", sig)
	d.Shutdown()
}

// RegisterPlugin adds a plugin to the daemon's registry so it can be
// referenced by name in rules.
func (d *Daemon) RegisterPlugin(p plugin.Plugin) {
	d.pluginReg[p.Name()] = p
}

// buildPluginChain constructs a plugin.Chain from the rule's plugin name
// list, looking up each name in the daemon's plugin registry.
func (d *Daemon) buildPluginChain(rule config.Rule) *plugin.Chain {
	var plugins []plugin.Plugin
	for _, name := range rule.Plugins {
		if p, ok := d.pluginReg[name]; ok {
			plugins = append(plugins, p)
		}
	}
	return plugin.NewChain(plugins...)
}
