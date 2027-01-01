package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"rproxy/internal/config"
)

// pretendLiveOwner makes writePIDFile treat the given pid as another rproxy.
func pretendLiveOwner(t *testing.T) {
	t.Helper()
	old := pidFileOwnerCheck
	pidFileOwnerCheck = func(int) bool { return true }
	t.Cleanup(func() { pidFileOwnerCheck = old })
}

// A live daemon must not have its pid file overwritten by a second instance.
func TestWritePIDFileRefusesLiveProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("spawns a unix sleep helper")
	}
	pretendLiveOwner(t)
	path := filepath.Join(t.TempDir(), "rproxy.pid")
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d\n127.0.0.1:9527\n", cmd.Process.Pid)), 0644); err != nil {
		t.Fatal(err)
	}

	err := writePIDFile(path, "127.0.0.1:9527")
	if err == nil {
		t.Fatal("writePIDFile overwrote the pid file of a running daemon")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !strings.HasPrefix(string(data), strconv.Itoa(cmd.Process.Pid)+"\n") {
		t.Fatalf("live pid file was modified: %q", data)
	}
}

// A stale pid file (crashed daemon) must not block the next start.
func TestWritePIDFileReplacesStaleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rproxy.pid")
	if err := os.WriteFile(path, []byte("999999\n127.0.0.1:9527\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writePIDFile(path, "127.0.0.1:9528"); err != nil {
		t.Fatalf("stale pid file blocked startup: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%d\n127.0.0.1:9528\n", os.Getpid())
	if string(data) != want {
		t.Fatalf("pid file = %q, want %q", data, want)
	}
}

// Close must not delete a pid file that now belongs to another instance.
func TestControlCloseKeepsForeignPIDFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rproxy.pid")
	if err := os.WriteFile(path, []byte("999999\n127.0.0.1:9527\n"), 0644); err != nil {
		t.Fatal(err)
	}
	c := &Control{pidFile: path}
	c.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Close removed a pid file it does not own: %v", err)
	}
}

// Our own pid file is removed by Close.
func TestControlCloseRemovesOwnPIDFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rproxy.pid")
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d\n127.0.0.1:9527\n", os.Getpid())), 0644); err != nil {
		t.Fatal(err)
	}
	c := &Control{pidFile: path}
	c.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("own pid file still present after Close: %v", err)
	}
}

// A second daemon must fail to start instead of sharing the pid file. The live
// owner is simulated with a foreign process: a pid file naming our own pid is
// treated as a leftover from a reused pid (see TestWritePIDFileReplacesOwnPIDFile).
func TestStartControlRefusesSecondInstance(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("spawns a unix sleep helper")
	}
	pretendLiveOwner(t)

	helper := exec.Command("sleep", "60")
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		helper.Process.Kill()
		helper.Wait()
	}()

	path := filepath.Join(t.TempDir(), "rproxy.pid")
	content := fmt.Sprintf("%d\n127.0.0.1:9527\n", helper.Process.Pid)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	d := New(&config.Config{})
	if _, err := StartControl(d, "127.0.0.1:0", path); !errors.Is(err, errAlreadyRunning) {
		t.Fatalf("StartControl against a live pid file = %v, want errAlreadyRunning", err)
	}
}
