package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A recycled PID must not block startup: the pid file is only meaningful if the
// process behind it actually is rproxy. On Linux that is verified through
// /proc/<pid>/cmdline.
func TestProcessLooksLikeRproxyRejectsUnrelatedProcess(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot spawn sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()

	if processLooksLikeRproxy(cmd.Process.Pid) {
		t.Fatalf("processLooksLikeRproxy(%d) = true for a sleep process", cmd.Process.Pid)
	}
}

func TestProcessLooksLikeRproxyRejectsDeadPID(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot spawn sleep: %v", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()

	if processLooksLikeRproxy(pid) {
		t.Fatalf("processLooksLikeRproxy(%d) = true for a dead process", pid)
	}
}

// A pid file left behind by a killed daemon must not prevent the next start.
func TestWritePIDFileReplacesPIDFileOfUnrelatedProcess(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot spawn sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()

	path := filepath.Join(t.TempDir(), "rproxy.pid")
	content := fmt.Sprintf("%d\n127.0.0.1:9527\n", cmd.Process.Pid)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writePIDFile(path, "127.0.0.1:9528"); err != nil {
		t.Fatalf("writePIDFile() = %v, want nil for a recycled pid", err)
	}
	if got := readPIDFile(path); got != os.Getpid() {
		t.Fatalf("pid file holds %d, want our own pid %d", got, os.Getpid())
	}
}
