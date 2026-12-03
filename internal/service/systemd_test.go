package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfigPathSystem(t *testing.T) {
	got, err := DefaultConfigPath(ScopeSystem)
	if err != nil {
		t.Fatalf("DefaultConfigPath(system): %v", err)
	}
	if want := "/etc/rproxy/config.toml"; got != want {
		t.Fatalf("DefaultConfigPath(system) = %q, want %q", got, want)
	}
}

func TestDefaultConfigPathUser(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	got, err := DefaultConfigPath(ScopeUser)
	if err != nil {
		t.Fatalf("DefaultConfigPath(user): %v", err)
	}
	want := filepath.Join(configHome, "rproxy", "config.toml")
	if got != want {
		t.Fatalf("DefaultConfigPath(user) = %q, want %q", got, want)
	}
}

func TestDefaultConfigPathInvalidScope(t *testing.T) {
	if _, err := DefaultConfigPath(Scope("nope")); err == nil {
		t.Fatal("DefaultConfigPath(invalid) returned nil error")
	}
}

func TestRenderUnitSystem(t *testing.T) {
	got := renderUnit("rproxy", []string{
		"/usr/local/bin/rproxy",
		"run",
		"--webui",
		"--config", "/etc/rproxy/config.toml",
		"--listen", "localhost:9528",
	}, ScopeSystem)

	want := `[Unit]
Description=rproxy reverse proxy (web UI)
Documentation=https://github.com/schovest/rproxy
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/rproxy run --webui --config /etc/rproxy/config.toml --listen localhost:9528
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
`
	if got != want {
		t.Fatalf("renderUnit mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderUnitUser(t *testing.T) {
	got := renderUnit("rproxy", []string{"/home/u/.local/bin/rproxy", "run", "--webui"}, ScopeUser)
	if !strings.Contains(got, "WantedBy=default.target\n") {
		t.Fatalf("user unit missing default.target:\n%s", got)
	}
	if strings.Contains(got, "multi-user.target") {
		t.Fatalf("user unit contains multi-user.target:\n%s", got)
	}
}

func TestRenderUnitQuotesArguments(t *testing.T) {
	got := renderUnit("rproxy", []string{
		"/opt/my proxy/rproxy",
		"run",
		"--config", "/etc/100%/$HOME/config.toml",
	}, ScopeSystem)

	if !strings.Contains(got, `ExecStart="/opt/my proxy/rproxy" run --config /etc/100%%/$$HOME/config.toml`+"\n") {
		t.Fatalf("unit did not quote/escape ExecStart args:\n%s", got)
	}
}

func TestQuoteUnitArg(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/usr/bin/rproxy", "/usr/bin/rproxy"},
		{"/path with space", `"/path with space"`},
		{`/path with "quote"`, `"/path with \"quote\""`},
		{`/path/with\backslash`, `"/path/with\\backslash"`},
		{"", `""`},
		{"/100%", "/100%%"},
	}
	for _, tt := range tests {
		if got := quoteUnitArg(tt.in); got != tt.want {
			t.Errorf("quoteUnitArg(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestUserUnitPath(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	m := &systemdManager{}
	got, err := m.unitPath("rproxy", ScopeUser)
	if err != nil {
		t.Fatalf("unitPath(user): %v", err)
	}
	want := filepath.Join(configHome, "systemd", "user", "rproxy.service")
	if got != want {
		t.Fatalf("unitPath(user) = %q, want %q", got, want)
	}
}

func TestSystemUnitPath(t *testing.T) {
	m := &systemdManager{}
	got, err := m.unitPath("rproxy", ScopeSystem)
	if err != nil {
		t.Fatalf("unitPath(system): %v", err)
	}
	if want := "/etc/systemd/system/rproxy.service"; got != want {
		t.Fatalf("unitPath(system) = %q, want %q", got, want)
	}
}

func TestDefaultConfigPathUsesEnvironment(t *testing.T) {
	// Guard against accidentally hardcoding $HOME while XDG_CONFIG_HOME is set.
	t.Setenv("XDG_CONFIG_HOME", "/custom/xdg")
	got, err := DefaultConfigPath(ScopeUser)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "/custom/xdg") {
		t.Fatalf("DefaultConfigPath(user) = %q, want prefix /custom/xdg", got)
	}
}

// ── Slice 2: systemd register ────────────────────────────

type fakeRunner struct {
	calls []string
	out   map[string]string
	err   map[string]error
}

func (f *fakeRunner) Run(name string, args ...string) (string, error) {
	call := formatCommand(name, args)
	f.calls = append(f.calls, call)
	if f.err != nil {
		if err, ok := f.err[call]; ok {
			return f.out[call], err
		}
	}
	if f.out != nil {
		return f.out[call], nil
	}
	return "", nil
}

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func newSystemdTestManager(t *testing.T) (*systemdManager, *fakeRunner, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "rproxy")
	cfg := filepath.Join(dir, "config.toml")
	writeTestFile(t, bin, "binary", 0755)
	writeTestFile(t, cfg, "[server]\n", 0644)
	return &systemdManager{runner: &fakeRunner{}}, &fakeRunner{}, dir, bin, cfg
}

func TestSystemdRegisterFresh(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	res, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin,
		Config: cfg,
		Start:  true,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	wantUnit := renderUnit("rproxy", []string{
		bin, "run", "--webui", "--config", cfg, "--listen", "localhost:9528",
	}, ScopeSystem)
	data, err := os.ReadFile(filepath.Join(dir, "units", "rproxy.service"))
	if err != nil {
		t.Fatalf("read unit: %v", err)
	}
	if string(data) != wantUnit {
		t.Fatalf("unit mismatch\n--- got ---\n%s\n--- want ---\n%s", data, wantUnit)
	}

	wantCalls := []string{
		"systemctl daemon-reload",
		"systemctl enable rproxy.service",
		"systemctl restart rproxy.service",
	}
	if got := runner.calls; !equalStrings(got, wantCalls) {
		t.Fatalf("systemctl calls = %v, want %v", got, wantCalls)
	}
	if !res.Changed || !res.Enabled || !res.Started {
		t.Fatalf("result flags: changed=%v enabled=%v started=%v", res.Changed, res.Enabled, res.Started)
	}
	if res.Manager != "systemd" {
		t.Fatalf("manager = %q, want systemd", res.Manager)
	}
}

func TestSystemdRegisterMissingConfig(t *testing.T) {
	m, runner, dir, bin, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	_, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin,
		Config: filepath.Join(dir, "missing.toml"),
		Start:  true,
	})
	if err == nil {
		t.Fatal("Register with missing config returned nil error")
	}
}

func TestSystemdRegisterExistingIdenticalUnit(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	opts := RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}
	if _, err := m.Register(opts); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	runner.calls = nil

	res, err := m.Register(opts)
	if err != nil {
		t.Fatalf("second Register: %v", err)
	}
	if res.Changed {
		t.Fatalf("second Register reported changed unit")
	}
	wantCalls := []string{
		"systemctl enable rproxy.service",
		"systemctl restart rproxy.service",
	}
	if !equalStrings(runner.calls, wantCalls) {
		t.Fatalf("second Register calls = %v, want %v (daemon-reload should be skipped)", runner.calls, wantCalls)
	}
}

func TestSystemdRegisterConflictingUnitRequiresForce(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	writeTestFile(t, filepath.Join(m.unitDir, "rproxy.service"), "[Unit]\n# hand-edited\n", 0644)

	opts := RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}
	if _, err := m.Register(opts); err == nil {
		t.Fatal("Register over differing unit returned nil error")
	} else if !strings.Contains(err.Error(), "--force") {
		t.Fatalf("error does not mention --force: %v", err)
	}

	opts.Force = true
	if _, err := m.Register(opts); err != nil {
		t.Fatalf("Register with force: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(m.unitDir, "rproxy.service"))
	if strings.Contains(string(data), "hand-edited") {
		t.Fatal("force did not overwrite unit")
	}
}

func TestSystemdRegisterDryRunWritesNothing(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	res, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true, DryRun: true,
	})
	if err != nil {
		t.Fatalf("Register dry-run: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("dry-run executed commands: %v", runner.calls)
	}
	if _, err := os.Stat(filepath.Join(m.unitDir, "rproxy.service")); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote unit file (err=%v)", err)
	}
	if !strings.Contains(res.UnitContent, "ExecStart=") {
		t.Fatalf("dry-run missing unit content: %q", res.UnitContent)
	}
	wantCmds := []string{
		"systemctl daemon-reload",
		"systemctl enable rproxy.service",
		"systemctl restart rproxy.service",
	}
	if !equalStrings(res.Commands, wantCmds) {
		t.Fatalf("planned commands = %v, want %v", res.Commands, wantCmds)
	}
}

func TestSystemdRegisterNoStart(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	res, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if res.Started {
		t.Fatal("Started = true with Start=false")
	}
	for _, c := range runner.calls {
		if strings.Contains(c, "restart") {
			t.Fatalf("no-start executed restart: %v", runner.calls)
		}
	}
}

func TestSystemdRegisterUserScope(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	res, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeUser},
		Binary: bin, Config: cfg, Start: true,
	})
	if err != nil {
		t.Fatalf("Register user: %v", err)
	}
	wantCalls := []string{
		"systemctl --user daemon-reload",
		"systemctl --user enable rproxy.service",
		"systemctl --user restart rproxy.service",
	}
	if !equalStrings(runner.calls, wantCalls) {
		t.Fatalf("user calls = %v, want %v", runner.calls, wantCalls)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "enable-linger") {
		t.Fatalf("missing linger warning: %q", joined)
	}
}

func TestSystemdRegisterRequiresRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	m.requireRoot = true

	opts := RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}
	if _, err := m.Register(opts); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatalf("Register as non-root error = %v, want root error", err)
	}

	// Dry-run must be allowed without root.
	opts.DryRun = true
	if _, err := m.Register(opts); err != nil {
		t.Fatalf("dry-run as non-root: %v", err)
	}
}

func TestSystemdRegisterInvalidName(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	_, err := m.Register(RegisterOptions{
		Target: Target{Name: "../evil", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	})
	if err == nil {
		t.Fatal("Register with invalid name returned nil error")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ── Slice 3: systemd unregister + status ─────────────────

func TestSystemdUnregister(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	if _, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}); err != nil {
		t.Fatal(err)
	}
	runner.calls = nil

	res, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}})
	if err != nil {
		t.Fatalf("Unregister: %v", err)
	}
	wantCalls := []string{
		"systemctl stop rproxy.service",
		"systemctl disable rproxy.service",
		"systemctl daemon-reload",
	}
	if !equalStrings(runner.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", runner.calls, wantCalls)
	}
	if !res.Removed || !res.Stopped || !res.Disabled {
		t.Fatalf("result flags: removed=%v stopped=%v disabled=%v", res.Removed, res.Stopped, res.Disabled)
	}
	if _, err := os.Stat(filepath.Join(m.unitDir, "rproxy.service")); !os.IsNotExist(err) {
		t.Fatalf("unit still exists (err=%v)", err)
	}
}

func TestSystemdUnregisterNotInstalled(t *testing.T) {
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")

	res, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}})
	if err != nil {
		t.Fatalf("Unregister: %v", err)
	}
	if !res.NotInstalled {
		t.Fatal("NotInstalled = false")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("calls = %v, want none", runner.calls)
	}
}

func TestSystemdUnregisterDryRun(t *testing.T) {
	m, runner, dir, bin, cfg := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	if _, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}); err != nil {
		t.Fatal(err)
	}
	runner.calls = nil

	res, err := m.Unregister(UnregisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem}, DryRun: true,
	})
	if err != nil {
		t.Fatalf("Unregister dry-run: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("dry-run executed: %v", runner.calls)
	}
	if _, err := os.Stat(filepath.Join(m.unitDir, "rproxy.service")); err != nil {
		t.Fatalf("dry-run removed unit: %v", err)
	}
	want := []string{
		"systemctl stop rproxy.service",
		"systemctl disable rproxy.service",
		"rm " + filepath.Join(m.unitDir, "rproxy.service"),
		"systemctl daemon-reload",
	}
	if !equalStrings(res.Commands, want) {
		t.Fatalf("planned commands = %v, want %v", res.Commands, want)
	}
}

func TestSystemdUnregisterIgnoresNotLoaded(t *testing.T) {
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.unitDir = filepath.Join(dir, "units")
	writeTestFile(t, filepath.Join(m.unitDir, "rproxy.service"), "[Unit]\n", 0644)
	runner.err = map[string]error{
		"systemctl stop rproxy.service":    errors.New("Unit rproxy.service not loaded."),
		"systemctl disable rproxy.service": errors.New("Unit rproxy.service not loaded."),
	}
	m.runner = runner

	if _, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}}); err != nil {
		t.Fatalf("Unregister with not-loaded unit: %v", err)
	}
}

func TestSystemdUnregisterRequiresRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	m.requireRoot = true
	writeTestFile(t, filepath.Join(m.unitDir, "rproxy.service"), "[Unit]\n", 0644)

	if _, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}}); err == nil {
		t.Fatal("Unregister as non-root returned nil error")
	}
}

func TestSystemdStatusRunning(t *testing.T) {
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	runner.out = map[string]string{
		"systemctl show --no-pager --property=LoadState,ActiveState,SubState,UnitFileState,MainPID,FragmentPath rproxy.service": `LoadState=loaded
ActiveState=active
SubState=running
UnitFileState=enabled
MainPID=12345
FragmentPath=/etc/systemd/system/rproxy.service`,
	}

	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeSystem})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Installed || st.Active != "active" || st.SubState != "running" {
		t.Fatalf("status = %+v", st)
	}
	if st.Enabled != "enabled" || st.MainPID != "12345" {
		t.Fatalf("status enabled/pid = %q/%q", st.Enabled, st.MainPID)
	}
	if st.UnitPath != "/etc/systemd/system/rproxy.service" {
		t.Fatalf("unit path = %q", st.UnitPath)
	}
}

func TestSystemdStatusNotInstalled(t *testing.T) {
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	show := "systemctl show --no-pager --property=LoadState,ActiveState,SubState,UnitFileState,MainPID,FragmentPath rproxy.service"
	runner.out = map[string]string{show: "LoadState=not-found\nActiveState=inactive\nSubState=dead\nUnitFileState=\nMainPID=0\nFragmentPath="}
	runner.err = map[string]error{show: errors.New("exit status 4")}

	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeSystem})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Installed {
		t.Fatal("Installed = true for not-found unit")
	}
}

func TestSystemdStatusUserScope(t *testing.T) {
	m, runner, dir, _, _ := newSystemdTestManager(t)
	m.runner = runner
	m.unitDir = filepath.Join(dir, "units")
	show := "systemctl --user show --no-pager --property=LoadState,ActiveState,SubState,UnitFileState,MainPID,FragmentPath rproxy.service"
	runner.out = map[string]string{show: "LoadState=loaded\nActiveState=inactive\nSubState=dead\nUnitFileState=disabled\nMainPID=0\nFragmentPath=/home/u/.config/systemd/user/rproxy.service"}

	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeUser})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Installed || st.Active != "inactive" || st.Enabled != "disabled" {
		t.Fatalf("status = %+v", st)
	}
}

func TestSystemdAcceptsServiceNameSuffix(t *testing.T) {
	m := &systemdManager{}
	got, err := m.unitPath("rproxy.service", ScopeSystem)
	if err != nil {
		t.Fatalf("unitPath: %v", err)
	}
	if want := "/etc/systemd/system/rproxy.service"; got != want {
		t.Fatalf("unitPath = %q, want %q", got, want)
	}
}
