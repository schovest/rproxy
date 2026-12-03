package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// nssmManager implements Manager for Windows using nssm.exe as the service
// wrapper.
type nssmManager struct {
	runner   Runner
	nssmPath string
}

func (m *nssmManager) executable() (string, error) {
	if m.nssmPath != "" {
		abs, err := filepath.Abs(m.nssmPath)
		if err != nil {
			return "", fmt.Errorf("resolve nssm path %q: %w", m.nssmPath, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("nssm executable %s: %w", abs, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("nssm path %s is a directory", abs)
		}
		return abs, nil
	}
	for _, name := range []string{"nssm.exe", "nssm"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "nssm.exe")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("nssm not found: install nssm and add it to PATH, place nssm.exe next to rproxy.exe, or pass --nssm PATH")
}

func (m *nssmManager) run(nssm string, args ...string) (string, error) {
	return m.runner.Run(nssm, args...)
}

func (m *nssmManager) serviceExists(nssm, name string) bool {
	_, err := m.run(nssm, "status", name)
	return err == nil
}

// Register installs or updates the nssm service and optionally starts it.
func (m *nssmManager) Register(opts RegisterOptions) (*RegisterResult, error) {
	if err := validateName(opts.Name); err != nil {
		return nil, err
	}
	if opts.Scope == ScopeUser {
		return nil, fmt.Errorf("per-user services are not supported on Windows; run this command as Administrator")
	}
	nssm, err := m.executable()
	if err != nil {
		return nil, err
	}
	binary, err := resolveFile(opts.Binary, "binary")
	if err != nil {
		return nil, err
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

	exists := m.serviceExists(nssm, opts.Name)
	if exists && !opts.Force {
		return nil, fmt.Errorf("service %q already exists; re-run with --force to update it", opts.Name)
	}

	appParams := joinWindowsArgs([]string{
		"run", "--webui",
		"--config", config,
		"--listen", listen,
	})
	appDir := filepath.Dir(binary)
	logDir := filepath.Dir(config)

	calls := make([][]string, 0, 9)
	if !exists {
		calls = append(calls, []string{"install", opts.Name, binary})
	}
	calls = append(calls,
		[]string{"set", opts.Name, "Application", binary},
		[]string{"set", opts.Name, "AppParameters", appParams},
		[]string{"set", opts.Name, "AppDirectory", appDir},
		[]string{"set", opts.Name, "Start", "SERVICE_AUTO_START"},
		[]string{"set", opts.Name, "AppStdout", filepath.Join(logDir, "rproxy.out.log")},
		[]string{"set", opts.Name, "AppStderr", filepath.Join(logDir, "rproxy.err.log")},
	)
	if opts.Start {
		if exists {
			calls = append(calls, []string{"restart", opts.Name})
		} else {
			calls = append(calls, []string{"start", opts.Name})
		}
	}

	res := &RegisterResult{
		Manager:  "nssm",
		Name:     opts.Name,
		Binary:   binary,
		Config:   config,
		Changed:  !exists,
		Enabled:  true,
		DryRun:   opts.DryRun,
		Commands: make([]string, 0, len(calls)),
	}
	if !isLoopbackListen(listen) {
		res.Warnings = append(res.Warnings,
			"the Web UI has no authentication; binding to a non-loopback address is only recommended behind a firewall or reverse proxy")
	}
	for _, args := range calls {
		res.Commands = append(res.Commands, formatCommand(nssm, args))
	}
	if opts.DryRun {
		return res, nil
	}

	for _, args := range calls {
		if _, err := m.run(nssm, args...); err != nil {
			return nil, fmt.Errorf("nssm %s: %w", strings.Join(args, " "), err)
		}
	}
	res.Started = opts.Start
	return res, nil
}

// Unregister stops and removes the nssm service.
func (m *nssmManager) Unregister(opts UnregisterOptions) (*UnregisterResult, error) {
	if err := validateName(opts.Name); err != nil {
		return nil, err
	}
	if opts.Scope == ScopeUser {
		return nil, fmt.Errorf("per-user services are not supported on Windows")
	}
	nssm, err := m.executable()
	if err != nil {
		return nil, err
	}
	res := &UnregisterResult{
		Manager: "nssm",
		Name:    opts.Name,
		DryRun:  opts.DryRun,
	}
	if !m.serviceExists(nssm, opts.Name) {
		res.NotInstalled = true
		return res, nil
	}
	stopCmd := formatCommand(nssm, []string{"stop", opts.Name})
	removeCmd := formatCommand(nssm, []string{"remove", opts.Name, "confirm"})
	if opts.DryRun {
		res.Commands = []string{stopCmd, removeCmd}
		return res, nil
	}

	res.Commands = append(res.Commands, stopCmd)
	if _, err := m.run(nssm, "stop", opts.Name); err != nil {
		// A service that is already stopped may report an error; removal is
		// the authoritative step, so keep going.
		res.Commands = res.Commands[:len(res.Commands)-1]
	} else {
		res.Stopped = true
	}

	res.Commands = append(res.Commands, removeCmd)
	if _, err := m.run(nssm, "remove", opts.Name, "confirm"); err != nil {
		return nil, fmt.Errorf("nssm remove %s: %w", opts.Name, err)
	}
	res.Removed = true
	res.Disabled = true
	return res, nil
}

// Status reports the nssm service state.
func (m *nssmManager) Status(target Target) (*Status, error) {
	if err := validateName(target.Name); err != nil {
		return nil, err
	}
	if target.Scope == ScopeUser {
		return nil, fmt.Errorf("per-user services are not supported on Windows")
	}
	nssm, err := m.executable()
	if err != nil {
		return nil, err
	}
	st := &Status{Manager: "nssm", Name: target.Name}
	out, err := m.run(nssm, "status", target.Name)
	if err != nil {
		return st, nil
	}
	st.Installed = true
	st.Active, st.SubState = parseNSSMStatus(out)
	if start, err := m.run(nssm, "get", target.Name, "Start"); err == nil {
		st.Enabled = mapNSSMStart(strings.TrimSpace(start))
	}
	return st, nil
}

func parseNSSMStatus(out string) (active, subState string) {
	switch strings.ToUpper(strings.TrimSpace(out)) {
	case "SERVICE_RUNNING":
		return "active", "running"
	case "SERVICE_STOPPED":
		return "inactive", "dead"
	case "SERVICE_PAUSED":
		return "active", "paused"
	case "SERVICE_START_PENDING":
		return "activating", "start"
	case "SERVICE_STOP_PENDING":
		return "deactivating", "stop"
	case "SERVICE_CONTINUE_PENDING":
		return "activating", "continue"
	case "SERVICE_PAUSE_PENDING":
		return "deactivating", "pause"
	default:
		return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(out), "SERVICE_")), ""
	}
}

func mapNSSMStart(value string) string {
	switch strings.ToUpper(value) {
	case "SERVICE_AUTO_START":
		return "enabled"
	case "SERVICE_DELAYED_AUTO_START":
		return "enabled (delayed)"
	case "SERVICE_DEMAND_START":
		return "manual"
	case "SERVICE_DISABLED":
		return "disabled"
	default:
		return strings.ToLower(strings.TrimPrefix(value, "SERVICE_"))
	}
}

func quoteWindowsArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '"' {
			b.WriteString(`\"`)
			continue
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func joinWindowsArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = quoteWindowsArg(arg)
	}
	return strings.Join(quoted, " ")
}
