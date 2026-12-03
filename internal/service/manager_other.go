//go:build !linux && !windows

package service

import (
	"fmt"
	"runtime"
)

// newManager reports that service management is unsupported on this platform.
func newManager(opts ManagerOptions) (Manager, error) {
	return nil, fmt.Errorf("service management is not supported on %s (requires systemd on Linux or nssm on Windows)", runtime.GOOS)
}
