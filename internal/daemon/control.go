package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"rproxy/internal/logger"
)

// Control owns the IPC listener and pid file for a running daemon. It is used
// by both the plain daemon and the Web UI mode so that CLI commands can
// discover and control the process.
type Control struct {
	ipc     *IPCServer
	pidFile string
}

// StartControl starts the IPC server on controlAddr and writes the pid file
// (which contains the process PID and the effective control address). A pid
// file write failure is logged but not fatal; the daemon can still serve.
func StartControl(d *Daemon, controlAddr, pidFile string) (*Control, error) {
	ipc := NewIPCServer(d)
	if err := ipc.Listen(controlAddr); err != nil {
		return nil, err
	}
	actual := ipc.Addr()
	if actual == "" {
		actual = controlAddr
	}
	c := &Control{ipc: ipc}
	if pidFile != "" {
		if err := writePIDFile(pidFile, pidControlAddr(controlAddr, actual)); err != nil {
			logger.SysWarnf("write pid file %s: %v", pidFile, err)
		} else {
			c.pidFile = pidFile
		}
	}
	return c, nil
}

// pidControlAddr keeps the configured control address in the pid file; only an
// ephemeral port (:0) is replaced by the actual bound address.
func pidControlAddr(configured, actual string) string {
	if strings.HasSuffix(configured, ":0") {
		return actual
	}
	return configured
}

// Addr returns the effective IPC listen address.
func (c *Control) Addr() string {
	if c == nil || c.ipc == nil {
		return ""
	}
	return c.ipc.Addr()
}

// Close stops the IPC server and removes the pid file.
func (c *Control) Close() {
	if c == nil {
		return
	}
	if c.ipc != nil {
		c.ipc.Close()
	}
	if c.pidFile != "" {
		os.Remove(c.pidFile)
	}
}

// writePIDFile atomically writes the PID and control address. The temp-file +
// rename approach avoids following a pre-existing symlink at path.
func writePIDFile(path, controlAddr string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".rproxy-pid-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	content := fmt.Sprintf("%d\n%s\n", os.Getpid(), controlAddr)
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(0644); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		if runtime.GOOS != "windows" {
			return err
		}
		if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		return os.Rename(tmp, path)
	}
	return nil
}
