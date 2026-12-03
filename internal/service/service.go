// Package service registers rproxy as a system service. It supports systemd
// on Linux and nssm on Windows.
package service

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Scope selects between a system-wide service and a per-user service.
type Scope string

const (
	// ScopeSystem is a system-wide service (systemd system manager).
	ScopeSystem Scope = "system"
	// ScopeUser is a per-user service (systemd --user). It is not supported on
	// Windows.
	ScopeUser Scope = "user"
)

// DefaultListenAddr is the default Web UI listen address for registered
// services.
const DefaultListenAddr = "localhost:9528"

// RegisterOptions describes a service registration request. Register only
// manages the service definition (unit file / nssm service); it does not copy
// the binary or create the config file.
type RegisterOptions struct {
	Target
	Binary     string
	Config     string
	ListenAddr string
	Force      bool
	Start      bool
	DryRun     bool
}

// UnregisterOptions describes a service removal request.
type UnregisterOptions struct {
	Target
	DryRun bool
}

// UnregisterResult reports what Unregister did (or would do for a dry run).
type UnregisterResult struct {
	Manager      string
	Name         string
	UnitPath     string
	Stopped      bool
	Disabled     bool
	Removed      bool
	NotInstalled bool
	Commands     []string
	DryRun       bool
}

// Status is the observed state of a service.
type Status struct {
	Manager   string
	Name      string
	UnitPath  string
	Installed bool
	Active    string
	SubState  string
	Enabled   string
	MainPID   string
}

// Manager controls a platform service manager.
type Manager interface {
	Register(opts RegisterOptions) (*RegisterResult, error)
	Unregister(opts UnregisterOptions) (*UnregisterResult, error)
	Status(target Target) (*Status, error)
}

// RegisterResult reports what Register did (or would do for a dry run).
type RegisterResult struct {
	Manager     string
	Name        string
	Binary      string
	Config      string
	UnitPath    string
	UnitContent string
	Changed     bool
	Enabled     bool
	Started     bool
	Commands    []string
	Warnings    []string
	DryRun      bool
}

// Target identifies a service by name and scope.
type Target struct {
	Name  string
	Scope Scope
}

// ManagerOptions configures the platform service manager.
type ManagerOptions struct {
	// NSSMPath is the path to nssm.exe on Windows. Empty means auto-detect.
	NSSMPath string
}

// Runner executes an external command and returns its combined output.
type Runner interface {
	Run(name string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		if output != "" {
			return output, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, output)
		}
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return output, nil
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func validateName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid service name %q: use letters, digits, '.', '_' or '-'", name)
	}
	return nil
}

func validateScope(scope Scope) error {
	switch scope {
	case ScopeSystem, ScopeUser:
		return nil
	default:
		return fmt.Errorf("invalid service scope %q", scope)
	}
}

// DefaultConfigPath returns the conventional config path for the scope on the
// current platform.
func DefaultConfigPath(scope Scope) (string, error) {
	if err := validateScope(scope); err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "linux":
		if scope == ScopeSystem {
			return "/etc/rproxy/config.toml", nil
		}
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("resolve user config dir: %w", err)
		}
		return filepath.Join(dir, "rproxy", "config.toml"), nil
	case "windows":
		if scope == ScopeUser {
			return "", fmt.Errorf("per-user services are not supported on Windows")
		}
		dir := os.Getenv("ProgramData")
		if dir == "" {
			dir = `C:\ProgramData`
		}
		return filepath.Join(dir, "rproxy", "config.toml"), nil
	default:
		return "", fmt.Errorf("service management is not supported on %s", runtime.GOOS)
	}
}

// New returns the platform service manager.
func New(opts ManagerOptions) (Manager, error) {
	return newManager(opts)
}

func formatCommand(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}

func validateListenAddr(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return fmt.Errorf("listen address is required")
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid listen port %q in %q", port, addr)
	}
	return nil
}

// isLoopbackListen reports whether addr only listens on the loopback
// interface. Unknown hostnames are treated as non-loopback.
func isLoopbackListen(addr string) bool {
	if err := validateListenAddr(addr); err != nil {
		return false
	}
	host, _, _ := net.SplitHostPort(addr)
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// writeFileAtomic writes data to path via a temp file in the same directory
// and an atomic rename.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".rproxy-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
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
		// Windows cannot atomically replace an existing file with rename.
		if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		return os.Rename(tmp, path)
	}
	return nil
}

// resolveFile makes path absolute and verifies it exists as a regular file.
func resolveFile(path, kind string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("%s path is required", kind)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s path %q: %w", kind, path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", kind, abs, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s %s is a directory", kind, abs)
	}
	return abs, nil
}
