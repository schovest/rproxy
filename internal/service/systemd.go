package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// systemdManager implements Manager for Linux/systemd.
type systemdManager struct {
	runner      Runner
	unitDir     string // test override; empty means the platform default
	requireRoot bool
}

func trimServiceSuffix(name string) string {
	return strings.TrimSuffix(name, ".service")
}

func (m *systemdManager) unitPath(name string, scope Scope) (string, error) {
	if err := validateName(name); err != nil {
		return "", err
	}
	name = trimServiceSuffix(name)
	if err := validateName(name); err != nil {
		return "", err
	}
	file := name + ".service"
	if m.unitDir != "" {
		return filepath.Join(m.unitDir, file), nil
	}
	if scope == ScopeSystem {
		return filepath.Join("/etc/systemd/system", file), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "systemd", "user", file), nil
}

func renderUnit(name string, execStart []string, scope Scope) string {
	wantedBy := "multi-user.target"
	if scope == ScopeUser {
		wantedBy = "default.target"
	}
	quoted := make([]string, len(execStart))
	for i, arg := range execStart {
		quoted[i] = quoteUnitArg(arg)
	}

	var b strings.Builder
	b.WriteString("[Unit]\n")
	fmt.Fprintf(&b, "Description=%s reverse proxy (web UI)\n", name)
	b.WriteString("Documentation=https://github.com/schovest/rproxy\n")
	b.WriteString("After=network-online.target\n")
	b.WriteString("Wants=network-online.target\n")
	b.WriteString("\n[Service]\n")
	b.WriteString("Type=simple\n")
	fmt.Fprintf(&b, "ExecStart=%s\n", strings.Join(quoted, " "))
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartSec=3\n")
	b.WriteString("LimitNOFILE=65535\n")
	b.WriteString("\n[Install]\n")
	fmt.Fprintf(&b, "WantedBy=%s\n", wantedBy)
	return b.String()
}

// quoteUnitArg quotes a single ExecStart argument for a systemd unit file.
// Specifiers/expansion characters are escaped so that paths are taken
// literally.
func quoteUnitArg(s string) string {
	escaped := strings.NewReplacer("%", "%%", "$", "$$").Replace(s)
	if escaped == "" {
		return `""`
	}
	if !strings.ContainsAny(escaped, " \t\n\"'\\") {
		return escaped
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range escaped {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Register creates (or updates) the systemd unit, enables it, and optionally
// starts it.
func (m *systemdManager) Register(opts RegisterOptions) (*RegisterResult, error) {
	if err := validateName(opts.Name); err != nil {
		return nil, err
	}
	name := trimServiceSuffix(opts.Name)
	if err := validateName(name); err != nil {
		return nil, err
	}
	if err := validateScope(opts.Scope); err != nil {
		return nil, err
	}
	binary, err := resolveFile(opts.Binary, "binary")
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(binary)
	if err != nil {
		return nil, fmt.Errorf("binary %s: %w", binary, err)
	}
	if info.Mode().Perm()&0111 == 0 {
		return nil, fmt.Errorf("binary %s is not executable", binary)
	}
	config, err := resolveFile(opts.Config, "config")
	if err != nil {
		return nil, err
	}
	listen := opts.ListenAddr
	if listen == "" {
		listen = DefaultListenAddr
	}
	if err := validateListenAddr(listen); err != nil {
		return nil, err
	}

	unitPath, err := m.unitPath(name, opts.Scope)
	if err != nil {
		return nil, err
	}
	unitName := name + ".service"
	execStart := []string{
		binary, "run", "--webui",
		"--config", config,
		"--listen", listen,
	}
	unitContent := renderUnit(name, execStart, opts.Scope)

	existing, readErr := os.ReadFile(unitPath)
	exists := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, fmt.Errorf("read unit %s: %w", unitPath, readErr)
	}
	changed := !exists || string(existing) != unitContent
	if exists && changed && !opts.Force {
		return nil, fmt.Errorf("service unit %s already exists with different settings; re-run with --force to overwrite", unitPath)
	}

	res := &RegisterResult{
		Manager:     "systemd",
		Name:        name,
		Binary:      binary,
		Config:      config,
		UnitPath:    unitPath,
		UnitContent: unitContent,
		Changed:     changed,
		DryRun:      opts.DryRun,
	}
	if opts.Scope == ScopeUser {
		res.Warnings = append(res.Warnings,
			"per-user services stop on logout unless lingering is enabled: run 'loginctl enable-linger $USER'")
	}
	if !isLoopbackListen(listen) {
		res.Warnings = append(res.Warnings,
			"the Web UI has no authentication; binding to a non-loopback address is only recommended behind a firewall or reverse proxy")
	}

	plan := func() {
		if changed {
			res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "daemon-reload")))
		}
		res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "enable", unitName)))
		if opts.Start {
			res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "restart", unitName)))
		}
	}

	if opts.DryRun {
		plan()
		return res, nil
	}

	if m.requireRoot {
		switch opts.Scope {
		case ScopeSystem:
			if os.Geteuid() != 0 {
				return nil, fmt.Errorf("registering a system service requires root; re-run with sudo or use --user")
			}
		case ScopeUser:
			if os.Geteuid() == 0 {
				return nil, fmt.Errorf("do not run --user as root; run this command as the user that should own the service")
			}
		}
	}

	if changed {
		if err := writeFileAtomic(unitPath, []byte(unitContent), 0644); err != nil {
			return nil, fmt.Errorf("write unit %s: %w", unitPath, err)
		}
		if _, err := m.runSystemctl(opts.Scope, "daemon-reload"); err != nil {
			return nil, fmt.Errorf("systemd daemon-reload: %w", err)
		}
		res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "daemon-reload")))
	}

	if _, err := m.runSystemctl(opts.Scope, "enable", unitName); err != nil {
		return nil, fmt.Errorf("enable service %s: %w", unitName, err)
	}
	res.Enabled = true
	res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "enable", unitName)))

	if opts.Start {
		if _, err := m.runSystemctl(opts.Scope, "restart", unitName); err != nil {
			return nil, fmt.Errorf("service registered but failed to start: %w\ninspect logs with: %s", err, journalHint(opts.Scope, unitName))
		}
		res.Started = true
		res.Commands = append(res.Commands, formatCommand("systemctl", m.systemctlArgs(opts.Scope, "restart", unitName)))
	}
	return res, nil
}

func (m *systemdManager) systemctlArgs(scope Scope, args ...string) []string {
	if scope == ScopeUser {
		out := make([]string, 0, len(args)+1)
		out = append(out, "--user")
		return append(out, args...)
	}
	return args
}

func (m *systemdManager) runSystemctl(scope Scope, args ...string) (string, error) {
	return m.runner.Run("systemctl", m.systemctlArgs(scope, args...)...)
}

func journalHint(scope Scope, unitName string) string {
	if scope == ScopeUser {
		return fmt.Sprintf("journalctl --user -u %s -e", unitName)
	}
	return fmt.Sprintf("journalctl -u %s -e", unitName)
}

const systemdShowProperties = "LoadState,ActiveState,SubState,UnitFileState,MainPID,FragmentPath"

// Unregister stops and disables the unit, removes the unit file, and reloads
// systemd. It is a no-op when the unit file is not installed.
func (m *systemdManager) Unregister(opts UnregisterOptions) (*UnregisterResult, error) {
	if err := validateName(opts.Name); err != nil {
		return nil, err
	}
	name := trimServiceSuffix(opts.Name)
	if err := validateName(name); err != nil {
		return nil, err
	}
	if err := validateScope(opts.Scope); err != nil {
		return nil, err
	}
	unitPath, err := m.unitPath(name, opts.Scope)
	if err != nil {
		return nil, err
	}
	unitName := name + ".service"

	_, statErr := os.Stat(unitPath)
	if statErr != nil && !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("stat unit %s: %w", unitPath, statErr)
	}
	installed := statErr == nil

	res := &UnregisterResult{
		Manager:      "systemd",
		Name:         name,
		UnitPath:     unitPath,
		NotInstalled: !installed,
		DryRun:       opts.DryRun,
	}
	if !installed {
		return res, nil
	}

	stopCmd := formatCommand("systemctl", m.systemctlArgs(opts.Scope, "stop", unitName))
	disableCmd := formatCommand("systemctl", m.systemctlArgs(opts.Scope, "disable", unitName))
	reloadCmd := formatCommand("systemctl", m.systemctlArgs(opts.Scope, "daemon-reload"))
	if opts.DryRun {
		res.Commands = []string{stopCmd, disableCmd, "rm " + unitPath, reloadCmd}
		return res, nil
	}
	if m.requireRoot {
		switch opts.Scope {
		case ScopeSystem:
			if os.Geteuid() != 0 {
				return nil, fmt.Errorf("unregistering a system service requires root; re-run with sudo or use --user")
			}
		case ScopeUser:
			if os.Geteuid() == 0 {
				return nil, fmt.Errorf("do not run --user as root; run this command as the user that owns the service")
			}
		}
	}

	res.Commands = append(res.Commands, stopCmd)
	if _, err := m.runSystemctl(opts.Scope, "stop", unitName); err != nil {
		if !isNotLoadedError(err) {
			return nil, fmt.Errorf("stop service %s: %w", unitName, err)
		}
	} else {
		res.Stopped = true
	}

	res.Commands = append(res.Commands, disableCmd)
	if _, err := m.runSystemctl(opts.Scope, "disable", unitName); err != nil {
		if !isNotLoadedError(err) {
			return nil, fmt.Errorf("disable service %s: %w", unitName, err)
		}
	} else {
		res.Disabled = true
	}

	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("remove unit %s: %w", unitPath, err)
	}
	res.Removed = true
	res.Commands = append(res.Commands, "rm "+unitPath)

	res.Commands = append(res.Commands, reloadCmd)
	if _, err := m.runSystemctl(opts.Scope, "daemon-reload"); err != nil {
		return nil, fmt.Errorf("systemd daemon-reload: %w", err)
	}
	return res, nil
}

// Status reports the systemd state of the service.
func (m *systemdManager) Status(target Target) (*Status, error) {
	if err := validateName(target.Name); err != nil {
		return nil, err
	}
	name := trimServiceSuffix(target.Name)
	if err := validateName(name); err != nil {
		return nil, err
	}
	if err := validateScope(target.Scope); err != nil {
		return nil, err
	}
	unitName := name + ".service"
	out, err := m.runSystemctl(target.Scope, "show", "--no-pager",
		"--property="+systemdShowProperties, unitName)
	props := parseProperties(out)

	st := &Status{
		Manager:  "systemd",
		Name:     name,
		UnitPath: props["FragmentPath"],
		Active:   props["ActiveState"],
		SubState: props["SubState"],
		Enabled:  props["UnitFileState"],
		MainPID:  props["MainPID"],
	}
	if err != nil {
		if props["LoadState"] == "not-found" {
			return st, nil
		}
		return nil, fmt.Errorf("systemctl show %s: %w", unitName, err)
	}
	st.Installed = props["LoadState"] != "" && props["LoadState"] != "not-found"
	return st, nil
}

func parseProperties(out string) map[string]string {
	props := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || key == "" {
			continue
		}
		props[key] = value
	}
	return props
}

func isNotLoadedError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{"not loaded", "not found", "no such file", "does not exist", "not installed"} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
