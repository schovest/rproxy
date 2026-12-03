package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"rproxy/internal/service"
)

// fakeServiceManager lets CLI tests exercise output/flag wiring without
// touching the real systemd/nssm state.
type fakeServiceManager struct {
	registerResult   *service.RegisterResult
	unregisterResult *service.UnregisterResult
	statusResult     *service.Status
	err              error

	lastRegister   service.RegisterOptions
	lastUnregister service.UnregisterOptions
	lastTarget     service.Target
}

func (f *fakeServiceManager) Register(opts service.RegisterOptions) (*service.RegisterResult, error) {
	f.lastRegister = opts
	return f.registerResult, f.err
}

func (f *fakeServiceManager) Unregister(opts service.UnregisterOptions) (*service.UnregisterResult, error) {
	f.lastUnregister = opts
	return f.unregisterResult, f.err
}

func (f *fakeServiceManager) Status(target service.Target) (*service.Status, error) {
	f.lastTarget = target
	return f.statusResult, f.err
}

func withFakeServiceManager(t *testing.T, fm *fakeServiceManager) {
	t.Helper()
	old := serviceManagerFactory
	serviceManagerFactory = func(service.ManagerOptions) (service.Manager, error) {
		return fm, nil
	}
	t.Cleanup(func() { serviceManagerFactory = old })
}

func executeServiceCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newServiceCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func writeCLITestConfig(t *testing.T) (config, binary string) {
	t.Helper()
	dir := t.TempDir()
	config = filepath.Join(dir, "config.toml")
	binary = filepath.Join(dir, "rproxy")
	if err := os.WriteFile(config, []byte("[server]\ncontrol_addr = \"127.0.0.1:9527\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	return config, binary
}

func TestServiceRegisterDryRun(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd dry-run only applies on Linux")
	}
	configPath, binary := writeCLITestConfig(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	out, err := executeServiceCommand(t,
		"register", "--user", "--dry-run",
		"--config", configPath, "--bin", binary,
	)
	if err != nil {
		t.Fatalf("register --dry-run: %v\n%s", err, out)
	}
	for _, want := range []string{
		"ExecStart=" + binary + " run --webui",
		"--config " + configPath,
		"systemctl --user daemon-reload",
		"systemctl --user enable rproxy.service",
		"WantedBy=default.target",
		"enable-linger",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestServiceRegisterRejectsInvalidListen(t *testing.T) {
	configPath, binary := writeCLITestConfig(t)
	_, err := executeServiceCommand(t,
		"register", "--dry-run", "--config", configPath, "--bin", binary, "--listen", "not-an-address",
	)
	if err == nil {
		t.Fatal("invalid --listen returned nil error")
	}
}

func TestServiceRegisterRejectsMissingConfig(t *testing.T) {
	_, binary := writeCLITestConfig(t)
	_, err := executeServiceCommand(t,
		"register", "--dry-run", "--config", filepath.Join(t.TempDir(), "missing.toml"), "--bin", binary,
	)
	if err == nil {
		t.Fatal("missing config returned nil error")
	}
}

func TestServiceCommandAliases(t *testing.T) {
	cmd := newServiceCmd()
	for alias, want := range map[string]string{
		"install":   "register",
		"uninstall": "unregister",
	} {
		found, _, err := cmd.Find([]string{alias})
		if err != nil {
			t.Fatalf("Find(%q): %v", alias, err)
		}
		if found.Name() != want {
			t.Fatalf("alias %q resolved to %q, want %q", alias, found.Name(), want)
		}
	}
}

func TestServiceRegisterOutput(t *testing.T) {
	configPath, binary := writeCLITestConfig(t)
	fm := &fakeServiceManager{
		registerResult: &service.RegisterResult{
			Manager:  "systemd",
			Name:     "rproxy",
			Binary:   binary,
			Config:   configPath,
			UnitPath: "/etc/systemd/system/rproxy.service",
			Changed:  true,
			Enabled:  true,
			Started:  true,
			Warnings: []string{"test warning"},
		},
	}
	withFakeServiceManager(t, fm)

	out, err := executeServiceCommand(t, "register", "--config", configPath, "--bin", binary)
	if err != nil {
		t.Fatalf("register: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Registered systemd service rproxy",
		"unit:    /etc/systemd/system/rproxy.service",
		"binary:  " + binary,
		"config:  " + configPath,
		"enabled: yes",
		"started: yes",
		"warning: test warning",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if fm.lastRegister.ListenAddr != service.DefaultListenAddr {
		t.Fatalf("listen = %q, want %q", fm.lastRegister.ListenAddr, service.DefaultListenAddr)
	}
	if !fm.lastRegister.Start {
		t.Fatal("Start = false, want true")
	}
}

func TestServiceRegisterNoStart(t *testing.T) {
	configPath, binary := writeCLITestConfig(t)
	fm := &fakeServiceManager{registerResult: &service.RegisterResult{Manager: "systemd", Name: "rproxy", Enabled: true}}
	withFakeServiceManager(t, fm)

	if _, err := executeServiceCommand(t, "register", "--no-start", "--config", configPath, "--bin", binary); err != nil {
		t.Fatalf("register --no-start: %v", err)
	}
	if fm.lastRegister.Start {
		t.Fatal("Start = true with --no-start")
	}
}

func TestServiceStatusOutput(t *testing.T) {
	fm := &fakeServiceManager{
		statusResult: &service.Status{
			Manager:   "systemd",
			Name:      "rproxy",
			UnitPath:  "/etc/systemd/system/rproxy.service",
			Installed: true,
			Active:    "active",
			SubState:  "running",
			Enabled:   "enabled",
			MainPID:   "4321",
		},
	}
	withFakeServiceManager(t, fm)

	out, err := executeServiceCommand(t, "status")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Manager:  systemd",
		"Service:  rproxy.service",
		"Status:   active (running)",
		"Enabled:  enabled",
		"Main PID: 4321",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestServiceStatusNotInstalled(t *testing.T) {
	fm := &fakeServiceManager{
		statusResult: &service.Status{Manager: "nssm", Name: "rproxy"},
	}
	withFakeServiceManager(t, fm)

	out, err := executeServiceCommand(t, "status")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Status:   not installed") {
		t.Fatalf("output missing not-installed status:\n%s", out)
	}
}

func TestServiceUnregisterDryRunOutput(t *testing.T) {
	fm := &fakeServiceManager{
		unregisterResult: &service.UnregisterResult{
			Manager:  "systemd",
			Name:     "rproxy",
			UnitPath: "/etc/systemd/system/rproxy.service",
			DryRun:   true,
			Commands: []string{
				"systemctl stop rproxy.service",
				"systemctl disable rproxy.service",
				"rm /etc/systemd/system/rproxy.service",
				"systemctl daemon-reload",
			},
		},
	}
	withFakeServiceManager(t, fm)

	out, err := executeServiceCommand(t, "unregister", "--dry-run")
	if err != nil {
		t.Fatalf("unregister --dry-run: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Dry run",
		"systemctl stop rproxy.service",
		"systemctl daemon-reload",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if !fm.lastUnregister.DryRun {
		t.Fatal("DryRun = false")
	}
}
