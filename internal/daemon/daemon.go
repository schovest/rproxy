package daemon

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/logger"
	"rproxy/internal/plugin"
	"rproxy/internal/proxy"
)

// RuleInfo holds the runtime state for a single forwarding rule.
type RuleInfo struct {
	Rule      config.Rule
	Listener  any // net.Listener for TCP, *net.UDPConn for UDP
	StartedAt time.Time
	// Order is a monotonically increasing sequence number assigned when the
	// rule is first added. It is preserved across PauseRule/ResumeRule/
	// UpdateRule so that listings remain in a stable, user-meaningful order.
	Order int
	Proxy interface {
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
	saveMu     sync.Mutex
	nextOrder  int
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

// Cfg returns the daemon's current configuration.
func (d *Daemon) Cfg() *config.Config {
	return d.cfg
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
			d.nextOrder++
			d.rules[rule.Name] = &RuleInfo{
				Rule:  rule,
				Order: d.nextOrder,
				Proxy: &noopProxy{},
			}
			d.rulesMu.Unlock()
			logger.Infof(rule.Name, "rule loaded (disabled)")
			continue
		}
		if err := d.addRule(rule, 0); err != nil {
			logger.Warnf(rule.Name, "failed to start rule: %v", err)
		}
	}
	d.rulesMu.RLock()
	active := len(d.rules)
	d.rulesMu.RUnlock()
	logger.SysInfof("daemon started with %d/%d rules active", active, len(d.cfg.Rules))
	return nil
}

// addRule starts a rule and registers it in the rules map. If preserveOrder
// is > 0, that value is used as the rule's Order (caller-managed, e.g. when
// re-creating a rule via UpdateRule/ResumeRule so its position in listings
// stays stable). If preserveOrder is 0, a fresh monotonically increasing
// order is assigned.
func (d *Daemon) addRule(rule config.Rule, preserveOrder int) error {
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

	dialer, dialErr := proxy.ResolveProxyDialer(d.cfg.Proxy, rule.Proxy)
	if dialErr != nil {
		return fmt.Errorf("resolve proxy for rule %q: %w", rule.Name, dialErr)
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
			KeepAlive:  d.cfg.TCP.IsKeepAlive(),
			Dialer:     dialer,
		}
		pxy = tcpProxy
		go func() {
			if err := tcpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				logger.Warnf(rule.Name, "tcp proxy exited: %v", err)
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
				logger.Warnf(rule.Name, "udp proxy exited: %v", err)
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
			KeepAlive: d.cfg.HTTP.IsKeepAlive(),
			Dialer:    dialer,
			Rewrite:   rewriteConfigFor(rule),
		}
		pxy = httpProxy
		go func() {
			if err := httpProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				logger.Warnf(rule.Name, "http proxy exited: %v", err)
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
			KeepAlive: d.cfg.WS.IsKeepAlive(),
			Dialer:    dialer,
			Rewrite:   rewriteConfigFor(rule),
		}
		pxy = wsProxy
		go func() {
			if err := wsProxy.Serve(d.ctx, l); err != nil && err != context.Canceled {
				logger.Warnf(rule.Name, "ws proxy exited: %v", err)
			}
		}()
	}

	order := preserveOrder
	if order <= 0 {
		d.nextOrder++
		order = d.nextOrder
	} else if order > d.nextOrder {
		d.nextOrder = order
	}
	d.rules[rule.Name] = &RuleInfo{
		Rule:      rule,
		Listener:  listener,
		StartedAt: time.Now(),
		Order:     order,
		Proxy:     pxy,
	}
	dest := rule.RemoteAddr
	if dest == "" {
		dest = rule.Upstream
	}
	logger.Infof(rule.Name, "rule added: %s -> %s (%s)", rule.LocalAddr, dest, rule.Protocol)
	return nil
}

// AddRule validates and adds a rule at runtime, then persists the config.
func (d *Daemon) AddRule(rule config.Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := d.addRule(rule, 0); err != nil {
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

	d.rulesMu.Lock()
	info, exists := d.rules[originalName]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", originalName)
	}
	// Options omitted by the caller inherit the previous values (e.g. a CLI
	// update that only changes the upstream URL).
	rule.RewriteReferer = coalesceBool(rule.RewriteReferer, info.Rule.RewriteReferer)
	rule.RewriteOrigin = coalesceBool(rule.RewriteOrigin, info.Rule.RewriteOrigin)
	rule.RewriteLocation = coalesceBool(rule.RewriteLocation, info.Rule.RewriteLocation)
	rule.RewriteCookie = coalesceBool(rule.RewriteCookie, info.Rule.RewriteCookie)
	rule.ForwardWSHeaders = coalesceBool(rule.ForwardWSHeaders, info.Rule.ForwardWSHeaders)

	oldRule := info.Rule
	prevOrder := info.Order
	d.rulesMu.Unlock()

	// Closing a proxy can take as long as the slowest live connection, so it
	// must happen outside rulesMu; otherwise every listing/stats call stalls.
	if info.Listener != nil {
		if err := info.Proxy.Close(); err != nil {
			logger.Warnf(originalName, "close proxy for update: %v", err)
		}
	}
	d.rulesMu.Lock()
	delete(d.rules, originalName)
	d.rulesMu.Unlock()

	// Start the new rule, preserving the original position in listings.
	if err := d.addRule(rule, prevOrder); err != nil {
		// A failed update must not silently drop the rule: restore the old
		// configuration so the rule keeps serving what it served before.
		if rerr := d.addRule(oldRule, prevOrder); rerr != nil {
			logger.SysErrorf("restore rule %q after failed update: %v", originalName, rerr)
		}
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
	delete(d.rules, name)
	d.rulesMu.Unlock()

	// Close outside the lock: draining live connections must not freeze the
	// rest of the control plane.
	if err := info.Proxy.Close(); err != nil {
		logger.Warnf(name, "close proxy: %v", err)
	}
	logger.Infof(name, "rule removed")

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
	d.rulesMu.Unlock()

	if err := info.Proxy.Close(); err != nil {
		logger.Warnf(name, "pause close: %v", err)
	}

	d.rulesMu.Lock()
	// Re-check: the rule may have been removed while it was draining.
	if cur, ok := d.rules[name]; ok && cur == info {
		cur.Proxy = &noopProxy{}
		cur.Listener = nil
		cur.StartedAt = time.Time{}
		cur.Rule.Enabled = boolPtr(false)
	}
	d.rulesMu.Unlock()
	logger.Infof(name, "rule paused")

	d.saveConfig()
	return nil
}

// ResumeRule restarts a previously paused rule. Updates Enabled=true and
// persists the config.
func (d *Daemon) ResumeRule(name string) error {
	d.rulesMu.Lock()
	info, exists := d.rules[name]
	if !exists {
		d.rulesMu.Unlock()
		return fmt.Errorf("rule %q not found", name)
	}
	rule := info.Rule
	prevOrder := info.Order
	rule.Enabled = boolPtr(true)
	delete(d.rules, name)
	d.rulesMu.Unlock()

	if err := d.addRule(rule, prevOrder); err != nil {
		// Keep the paused entry so a failed resume does not lose the rule.
		d.rulesMu.Lock()
		info.Rule.Enabled = boolPtr(false)
		d.rules[name] = info
		d.rulesMu.Unlock()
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

// ListRules returns a snapshot of all active rules, sorted by their
// insertion-order sequence so listings stay stable across pause/resume/edit.
func (d *Daemon) ListRules() []RuleInfo {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	result := make([]RuleInfo, 0, len(d.rules))
	for _, info := range d.rules {
		result = append(result, *info)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Order < result[j].Order
	})
	return result
}

// RuleDTO is a JSON-safe representation of a rule for IPC.
type RuleDTO struct {
	Name             string `json:"name"`
	LocalAddr        string `json:"local_addr"`
	RemoteAddr       string `json:"remote_addr,omitempty"`
	Upstream         string `json:"upstream,omitempty"`
	Protocol         string `json:"protocol"`
	Proxy            string `json:"proxy,omitempty"`
	Enabled          bool   `json:"enabled"`
	Active           bool   `json:"active"`
	ConnCount        int64  `json:"conn_count"`
	BytesIn          int64  `json:"bytes_in"`
	BytesOut         int64  `json:"bytes_out"`
	ConnTotal        int64  `json:"conn_total"`
	RewriteReferer   bool   `json:"rewrite_referer"`
	RewriteOrigin    bool   `json:"rewrite_origin"`
	RewriteLocation  bool   `json:"rewrite_location"`
	RewriteCookie    bool   `json:"rewrite_cookie"`
	ForwardWSHeaders bool   `json:"forward_ws_headers"`
}

// ListRuleDTOs returns a JSON-safe snapshot of all active rules, sorted by
// their insertion-order sequence so listings stay stable across pause/resume/edit.
func (d *Daemon) ListRuleDTOs() []RuleDTO {
	d.rulesMu.RLock()
	defer d.rulesMu.RUnlock()

	type dtoWithOrder struct {
		dto   RuleDTO
		order int
	}
	items := make([]dtoWithOrder, 0, len(d.rules))
	for _, info := range d.rules {
		st := info.Proxy.Stats()
		items = append(items, dtoWithOrder{
			dto: RuleDTO{
				Name:             info.Rule.Name,
				LocalAddr:        info.Rule.LocalAddr,
				RemoteAddr:       info.Rule.RemoteAddr,
				Protocol:         info.Rule.Protocol,
				Proxy:            info.Rule.Proxy,
				Upstream:         info.Rule.Upstream,
				Enabled:          info.Rule.IsEnabled(),
				Active:           info.Listener != nil,
				ConnCount:        st.ConnCount,
				BytesIn:          st.BytesIn,
				BytesOut:         st.BytesOut,
				RewriteReferer:   info.Rule.IsRewriteReferer(),
				RewriteOrigin:    info.Rule.IsRewriteOrigin(),
				RewriteLocation:  info.Rule.IsRewriteLocation(),
				RewriteCookie:    info.Rule.IsRewriteCookie(),
				ForwardWSHeaders: info.Rule.IsForwardWSHeaders(),
				ConnTotal:        st.ConnTotal,
			},
			order: info.Order,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].order < items[j].order
	})
	result := make([]RuleDTO, len(items))
	for i, item := range items {
		result[i] = item.dto
	}
	return result
}

// ExportConfig serializes the current daemon configuration as TOML for humans
// (the UI textarea and the SystemService.ExportConfig API). Credentials are
// omitted on purpose; saveConfig uses exportConfig(true) so that rewriting the
// file never disables authentication.
func (d *Daemon) ExportConfig() (string, error) {
	return d.exportConfig(false)
}

// exportConfig serializes the daemon configuration. When includeSecrets is set
// the auth credentials are written too, which is required for config-file
// persistence.
func (d *Daemon) exportConfig(includeSecrets bool) (string, error) {
	var buf bytes.Buffer
	buf.WriteString("[server]\n")
	buf.WriteString(fmt.Sprintf("control_addr = %q\n", d.cfg.Server.ControlAddr))
	buf.WriteString(fmt.Sprintf("pid_file = %q\n", d.cfg.Server.PidFile))
	if includeSecrets && d.cfg.Server.AuthUsername != "" {
		buf.WriteString(fmt.Sprintf("auth_username = %q\n", d.cfg.Server.AuthUsername))
		buf.WriteString(fmt.Sprintf("auth_password = %q\n", d.cfg.Server.AuthPassword))
	}
	buf.WriteString("\n")

	buf.WriteString("[tcp]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.TCP.IsKeepAlive()))

	buf.WriteString("[http]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.HTTP.IsKeepAlive()))

	buf.WriteString("[ws]\n")
	buf.WriteString(fmt.Sprintf("keepalive = %v\n\n", d.cfg.WS.IsKeepAlive()))
	if d.cfg.Proxy.IsEnabled() {
		buf.WriteString("[proxy]\n")
		buf.WriteString(fmt.Sprintf("type = %q\n", d.cfg.Proxy.Type))
		buf.WriteString(fmt.Sprintf("address = %q\n", d.cfg.Proxy.Address))
		if d.cfg.Proxy.Username != "" {
			buf.WriteString(fmt.Sprintf("username = %q\n", d.cfg.Proxy.Username))
		}
		if d.cfg.Proxy.Password != "" {
			buf.WriteString(fmt.Sprintf("password = %q\n", d.cfg.Proxy.Password))
		}
		buf.WriteString("\n")
	}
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
		if info.Rule.Proxy != "" {
			buf.WriteString(fmt.Sprintf("proxy = %q\n", info.Rule.Proxy))
		}
		if len(info.Rule.Plugins) > 0 {
			quoted := make([]string, len(info.Rule.Plugins))
			for i, name := range info.Rule.Plugins {
				quoted[i] = fmt.Sprintf("%q", name)
			}
			buf.WriteString(fmt.Sprintf("plugins = [%s]\n", strings.Join(quoted, ", ")))
		}
		switch info.Rule.Protocol {
		case "http":
			buf.WriteString(fmt.Sprintf("rewrite_referer = %v\n", info.Rule.IsRewriteReferer()))
			buf.WriteString(fmt.Sprintf("rewrite_origin = %v\n", info.Rule.IsRewriteOrigin()))
			buf.WriteString(fmt.Sprintf("rewrite_location = %v\n", info.Rule.IsRewriteLocation()))
			buf.WriteString(fmt.Sprintf("rewrite_cookie = %v\n", info.Rule.IsRewriteCookie()))
		case "ws":
			buf.WriteString(fmt.Sprintf("rewrite_referer = %v\n", info.Rule.IsRewriteReferer()))
			buf.WriteString(fmt.Sprintf("rewrite_origin = %v\n", info.Rule.IsRewriteOrigin()))
			buf.WriteString(fmt.Sprintf("rewrite_cookie = %v\n", info.Rule.IsRewriteCookie()))
			buf.WriteString(fmt.Sprintf("forward_ws_headers = %v\n", info.Rule.IsForwardWSHeaders()))
		}
		if !info.Rule.IsEnabled() {
			buf.WriteString("enabled = false\n")
		}
		buf.WriteString("\n")
	}
	return buf.String(), nil
}

func rewriteConfigFor(rule config.Rule) proxy.RewriteConfig {
	return proxy.RewriteConfig{
		Referer:   rule.IsRewriteReferer(),
		Origin:    rule.IsRewriteOrigin(),
		Location:  rule.IsRewriteLocation(),
		Cookie:    rule.IsRewriteCookie(),
		WSHeaders: rule.IsForwardWSHeaders(),
	}
}

func coalesceBool(update, old *bool) *bool {
	if update != nil {
		return update
	}
	return old
}

// saveConfig serializes the daemon's current rules to the TOML config file at
// configPath (if set). It uses an atomic write (tmp + rename) to avoid
// truncation on failure.
func (d *Daemon) saveConfig() {
	if d.configPath == "" {
		return
	}
	d.saveMu.Lock()
	defer d.saveMu.Unlock()

	content, err := d.exportConfig(true)
	if err != nil {
		logger.SysErrorf("failed to export config: %v", err)
		return
	}

	if err := writeFileAtomic(d.configPath, []byte(content), 0644); err != nil {
		logger.SysErrorf("failed to save config: %v", err)
	}
}

// writeFileAtomic writes data to path via a unique temp file in the same
// directory and an atomic rename. A fixed temp name would make concurrent
// writers truncate each other's file and fail the rename.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	defer os.Remove(tmpPath)

	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (d *Daemon) SetProxyConfig(proxyCfg config.ProxyConfig) {
	d.rulesMu.Lock()
	d.cfg.Proxy = proxyCfg
	d.rulesMu.Unlock()

	// Rebuild every active rule so the new upstream proxy takes effect now
	// instead of after a daemon restart.
	for _, info := range d.ListRules() {
		if info.Listener == nil {
			continue
		}
		if err := d.UpdateRule(info.Rule.Name, info.Rule); err != nil {
			logger.Warnf(info.Rule.Name, "restart after proxy change: %v", err)
		}
	}
	d.saveConfig()
}

// ImportConfig replaces the current configuration with the provided TOML
// content, restarts all rules, and persists the config.
func (d *Daemon) ImportConfig(tomlContent string) error {
	newCfg, err := config.ParseString(tomlContent)
	if err != nil {
		return err
	}

	// Swap the rule table atomically, then stop the old rules outside the lock.
	d.rulesMu.Lock()
	oldCfg := d.cfg
	oldRules := make([]*RuleInfo, 0, len(d.rules))
	for _, info := range d.rules {
		oldRules = append(oldRules, info)
	}
	d.rules = make(map[string]*RuleInfo)
	d.cfg = newCfg
	d.rulesMu.Unlock()

	closeAll := func(infos []*RuleInfo) {
		for _, info := range infos {
			if err := info.Proxy.Close(); err != nil {
				logger.Warnf(info.Rule.Name, "close for import: %v", err)
			}
		}
	}
	closeAll(oldRules)

	if err := d.Start(); err != nil {
		return err
	}

	// Start only logs per-rule failures; treat any missing rule as a failed
	// import so the previous configuration can be restored instead of wiped.
	d.rulesMu.RLock()
	missing := 0
	for _, rule := range newCfg.Rules {
		if _, ok := d.rules[rule.Name]; !ok {
			missing++
		}
	}
	newInfos := make([]*RuleInfo, 0, len(d.rules))
	for _, info := range d.rules {
		newInfos = append(newInfos, info)
	}
	d.rulesMu.RUnlock()

	if missing > 0 {
		d.rulesMu.Lock()
		d.rules = make(map[string]*RuleInfo)
		d.cfg = oldCfg
		d.rulesMu.Unlock()
		closeAll(newInfos)

		for _, info := range oldRules {
			if !info.Rule.IsEnabled() {
				d.rulesMu.Lock()
				d.rules[info.Rule.Name] = &RuleInfo{
					Rule:  info.Rule,
					Order: info.Order,
					Proxy: &noopProxy{},
				}
				d.rulesMu.Unlock()
				continue
			}
			if err := d.addRule(info.Rule, info.Order); err != nil {
				logger.SysErrorf("restore rule %q after failed import: %v", info.Rule.Name, err)
			}
		}
		return fmt.Errorf("import failed: %d rule(s) could not start; previous configuration restored", missing)
	}

	d.saveConfig()
	return nil
}

// Shutdown gracefully stops all proxies and cancels the daemon context.
func (d *Daemon) Shutdown() {
	logger.SysInfof("daemon shutting down...")
	d.cancel()

	d.rulesMu.Lock()
	infos := make([]*RuleInfo, 0, len(d.rules))
	for _, info := range d.rules {
		infos = append(infos, info)
	}
	d.rulesMu.Unlock()

	for _, info := range infos {
		if err := info.Proxy.Close(); err != nil {
			logger.Warnf(info.Rule.Name, "close: %v", err)
		}
	}
	logger.SysInfof("daemon stopped")
}

// WaitForSignal blocks until SIGINT or SIGTERM is received, then calls
// Shutdown.
func (d *Daemon) WaitForSignal() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.SysInfof("received signal: %v", sig)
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
