package service

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func newNSSMTestManager(t *testing.T) (*nssmManager, *fakeRunner, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	nssmPath := filepath.Join(dir, "nssm.exe")
	bin := filepath.Join(dir, "rproxy.exe")
	cfg := filepath.Join(dir, "config.toml")
	writeTestFile(t, nssmPath, "nssm", 0755)
	writeTestFile(t, bin, "binary", 0755)
	writeTestFile(t, cfg, "[server]\n", 0644)
	runner := &fakeRunner{}
	return &nssmManager{runner: runner, nssmPath: nssmPath}, runner, bin, cfg, nssmPath
}

func TestNSSMRegisterFresh(t *testing.T) {
	m, runner, bin, cfg, nssm := newNSSMTestManager(t)
	dirname := filepath.Dir(bin)
	runner.err = map[string]error{
		formatCommand(nssm, []string{"status", "rproxy"}): errors.New("Can't open service!"),
	}

	res, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	appParams := "run --webui --config " + cfg + " --listen localhost:9528"
	wantCalls := []string{
		formatCommand(nssm, []string{"status", "rproxy"}),
		formatCommand(nssm, []string{"install", "rproxy", bin}),
		formatCommand(nssm, []string{"set", "rproxy", "Application", bin}),
		formatCommand(nssm, []string{"set", "rproxy", "AppParameters", appParams}),
		formatCommand(nssm, []string{"set", "rproxy", "AppDirectory", dirname}),
		formatCommand(nssm, []string{"set", "rproxy", "Start", "SERVICE_AUTO_START"}),
		formatCommand(nssm, []string{"set", "rproxy", "AppStdout", filepath.Join(dirname, "rproxy.out.log")}),
		formatCommand(nssm, []string{"set", "rproxy", "AppStderr", filepath.Join(dirname, "rproxy.err.log")}),
		formatCommand(nssm, []string{"start", "rproxy"}),
	}
	if !equalStrings(runner.calls, wantCalls) {
		t.Fatalf("calls mismatch\n got: %v\nwant: %v", runner.calls, wantCalls)
	}
	if res.Manager != "nssm" || !res.Enabled || !res.Started {
		t.Fatalf("result = %+v", res)
	}
}

func TestNSSMRegisterExistingRequiresForce(t *testing.T) {
	m, runner, bin, cfg, nssm := newNSSMTestManager(t)
	runner.out = map[string]string{
		formatCommand(nssm, []string{"status", "rproxy"}): "SERVICE_STOPPED",
	}

	opts := RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg, Start: true,
	}
	if _, err := m.Register(opts); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("existing service error = %v, want --force hint", err)
	}

	opts.Force = true
	runner.calls = nil
	if _, err := m.Register(opts); err != nil {
		t.Fatalf("Register force: %v", err)
	}
	for _, call := range runner.calls {
		if strings.Contains(call, " install ") {
			t.Fatalf("force re-ran install: %v", runner.calls)
		}
	}
	if !strings.HasSuffix(runner.calls[len(runner.calls)-1], " restart rproxy") {
		t.Fatalf("last call = %q, want restart", runner.calls[len(runner.calls)-1])
	}
}

func TestNSSMRegisterNoStart(t *testing.T) {
	m, runner, bin, cfg, nssm := newNSSMTestManager(t)
	runner.err = map[string]error{
		formatCommand(nssm, []string{"status", "rproxy"}): errors.New("Can't open service!"),
	}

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
	for _, call := range runner.calls {
		if strings.HasSuffix(call, " start rproxy") || strings.HasSuffix(call, " restart rproxy") {
			t.Fatalf("no-start executed start: %v", runner.calls)
		}
	}
}

func TestNSSMRegisterUserScopeUnsupported(t *testing.T) {
	m, _, bin, cfg, _ := newNSSMTestManager(t)
	_, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeUser},
		Binary: bin, Config: cfg,
	})
	if err == nil {
		t.Fatal("user scope returned nil error")
	}
}

func TestNSSMRegisterMissingConfig(t *testing.T) {
	m, _, bin, _, _ := newNSSMTestManager(t)
	_, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: filepath.Join(t.TempDir(), "missing.toml"),
	})
	if err == nil {
		t.Fatal("missing config returned nil error")
	}
}

func TestNSSMRegisterMissingExecutable(t *testing.T) {
	m, _, bin, cfg, _ := newNSSMTestManager(t)
	m.nssmPath = filepath.Join(t.TempDir(), "missing-nssm.exe")
	_, err := m.Register(RegisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem},
		Binary: bin, Config: cfg,
	})
	if err == nil {
		t.Fatal("missing nssm returned nil error")
	}
}

func TestNSSMUnregister(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.out = map[string]string{
		formatCommand(nssm, []string{"status", "rproxy"}): "SERVICE_RUNNING",
	}

	res, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}})
	if err != nil {
		t.Fatalf("Unregister: %v", err)
	}
	wantCalls := []string{
		formatCommand(nssm, []string{"status", "rproxy"}),
		formatCommand(nssm, []string{"stop", "rproxy"}),
		formatCommand(nssm, []string{"remove", "rproxy", "confirm"}),
	}
	if !equalStrings(runner.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", runner.calls, wantCalls)
	}
	if !res.Removed || !res.Stopped || res.NotInstalled {
		t.Fatalf("result = %+v", res)
	}
}

func TestNSSMUnregisterNotInstalled(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.err = map[string]error{
		formatCommand(nssm, []string{"status", "rproxy"}): errors.New("Can't open service!"),
	}
	res, err := m.Unregister(UnregisterOptions{Target: Target{Name: "rproxy", Scope: ScopeSystem}})
	if err != nil {
		t.Fatalf("Unregister: %v", err)
	}
	if !res.NotInstalled {
		t.Fatal("NotInstalled = false")
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls = %v, want only status probe", runner.calls)
	}
}

func TestNSSMUnregisterDryRun(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.out = map[string]string{
		formatCommand(nssm, []string{"status", "rproxy"}): "SERVICE_RUNNING",
	}
	res, err := m.Unregister(UnregisterOptions{
		Target: Target{Name: "rproxy", Scope: ScopeSystem}, DryRun: true,
	})
	if err != nil {
		t.Fatalf("Unregister dry-run: %v", err)
	}
	want := []string{
		formatCommand(nssm, []string{"stop", "rproxy"}),
		formatCommand(nssm, []string{"remove", "rproxy", "confirm"}),
	}
	if !equalStrings(res.Commands, want) {
		t.Fatalf("commands = %v, want %v", res.Commands, want)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("dry-run executed extra calls: %v", runner.calls)
	}
}

func TestNSSMStatus(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.out = map[string]string{
		formatCommand(nssm, []string{"status", "rproxy"}):       "SERVICE_RUNNING",
		formatCommand(nssm, []string{"get", "rproxy", "Start"}): "SERVICE_AUTO_START",
	}

	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeSystem})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Installed || st.Active != "active" || st.SubState != "running" {
		t.Fatalf("status = %+v", st)
	}
	if st.Enabled != "enabled" {
		t.Fatalf("enabled = %q, want enabled", st.Enabled)
	}
}

func TestNSSMStatusNotInstalled(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.err = map[string]error{
		formatCommand(nssm, []string{"status", "rproxy"}): errors.New("Can't open service!"),
	}
	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeSystem})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Installed {
		t.Fatal("Installed = true")
	}
}

func TestNSSMStatusStopped(t *testing.T) {
	m, runner, _, _, nssm := newNSSMTestManager(t)
	runner.out = map[string]string{
		formatCommand(nssm, []string{"status", "rproxy"}):       "SERVICE_STOPPED",
		formatCommand(nssm, []string{"get", "rproxy", "Start"}): "SERVICE_DEMAND_START",
	}
	st, err := m.Status(Target{Name: "rproxy", Scope: ScopeSystem})
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Active != "inactive" || st.SubState != "dead" || st.Enabled != "manual" {
		t.Fatalf("status = %+v", st)
	}
}
