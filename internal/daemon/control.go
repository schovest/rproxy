package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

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
			if errors.Is(err, errAlreadyRunning) {
				// A second instance would fight over rules and config: refuse.
				ipc.Close()
				return nil, err
			}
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
	if c.pidFile != "" && readPIDFile(c.pidFile) == os.Getpid() {
		os.Remove(c.pidFile)
	}
}

// errAlreadyRunning reports that another live daemon owns the pid file.
var errAlreadyRunning = errors.New("already running")

// readPIDFile returns the pid recorded in path, or 0 when the file is missing
// or malformed.
func readPIDFile(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	line, _, _ := strings.Cut(string(data), "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		return 0
	}
	return pid
}

// processAlive reports whether pid names a live process. A stale pid file from a
// crashed daemon must not block the next start, so a missing process returns
// false and the file is replaced.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		// Windows reports missing processes here.
		return false
	}
	defer proc.Release()
	if runtime.GOOS == "windows" {
		return true
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// pidFileOwnerCheck is the seam for "does this pid belong to another rproxy?".
// Tests override it to simulate a live daemon without a second binary.
var pidFileOwnerCheck = processLooksLikeRproxy

// processLooksLikeRproxy reports whether pid belongs to another instance of this
// program.
//
// processAlive alone is not enough: PIDs get recycled (in containers every
// sandboxed command starts at pid 2), which made a leftover pid file block every
// later start with "belongs to pid N". On Linux the executable behind a pid can
// be compared with our own: same file (or at least the same binary name) means a
// real daemon, anything else means the file is stale. Compared against the
// executable rather than the command line so paths that merely contain "rproxy"
// (worktrees, log files) cannot produce false positives.
func processLooksLikeRproxy(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS != "linux" {
		// No portable way to inspect another process; stay conservative.
		return true
	}
	target, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		if os.IsNotExist(err) {
			return false // exited between the liveness check and now
		}
		// Permission denied: the process is there but not inspectable. Assume it
		// is ours so we never steal a live daemon's pid file.
		return true
	}
	self, err := os.Readlink("/proc/self/exe")
	if err != nil {
		return true
	}
	target = strings.TrimSuffix(target, " (deleted)")
	self = strings.TrimSuffix(self, " (deleted)")
	if target == self {
		return true
	}
	// An upgrade may have replaced the binary; the name still identifies it.
	return filepath.Base(target) == filepath.Base(self)
}

// writePIDFile atomically writes the PID and control address. The temp-file +
// rename approach avoids following a pre-existing symlink at path. It refuses to
// replace the pid file of a live daemon so two instances cannot fight over the
// same rules and config file.
func writePIDFile(path, controlAddr string) error {
	// A pid file naming our own pid is leftover from a previous process that got
	// the same pid (container namespaces reuse low pids); it cannot be another
	// live daemon.
	if pid := readPIDFile(path); pid != 0 && pid != os.Getpid() && processAlive(pid) && pidFileOwnerCheck(pid) {
		return fmt.Errorf("%w: pid file %s belongs to pid %d", errAlreadyRunning, path, pid)
	}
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
