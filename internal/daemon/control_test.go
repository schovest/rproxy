package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"rproxy/internal/config"
)

func TestWritePIDFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run", "rproxy.pid")
	if err := writePIDFile(path, "127.0.0.1:9527"); err != nil {
		t.Fatalf("writePIDFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	want := fmt.Sprintf("%d\n127.0.0.1:9527\n", os.Getpid())
	if string(data) != want {
		t.Fatalf("pid file = %q, want %q", data, want)
	}
}

func TestWritePIDFileDoesNotFollowSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink semantics differ on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rproxy.pid")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	if err := writePIDFile(path, "127.0.0.1:9527"); err != nil {
		t.Fatalf("writePIDFile: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep" {
		t.Fatalf("symlink target was modified: %q", data)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("pid path is still a symlink")
	}
}

func TestStartControl(t *testing.T) {
	cfg, err := config.ParseString("")
	if err != nil {
		t.Fatal(err)
	}
	d := New(cfg)
	pidPath := filepath.Join(t.TempDir(), "rproxy.pid")

	ctl, err := StartControl(d, "127.0.0.1:0", pidPath)
	if err != nil {
		t.Fatalf("StartControl: %v", err)
	}
	addr := ctl.Addr()
	if addr == "" {
		t.Fatal("control address is empty")
	}

	data, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 || lines[1] != addr {
		t.Fatalf("pid file = %q, want control addr %q", data, addr)
	}
	if err := NewIPCClient(addr).Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}

	d.Shutdown()
	ctl.Close()
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("pid file still exists after Close (err=%v)", err)
	}
}

func TestPIDControlAddr(t *testing.T) {
	if got := pidControlAddr("127.0.0.1:9527", "127.0.0.1:40000"); got != "127.0.0.1:9527" {
		t.Fatalf("configured address = %q, want 127.0.0.1:9527", got)
	}
	if got := pidControlAddr("127.0.0.1:0", "127.0.0.1:40000"); got != "127.0.0.1:40000" {
		t.Fatalf("ephemeral address = %q, want 127.0.0.1:40000", got)
	}
}
