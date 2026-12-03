//go:build linux

package service

// newManager returns the systemd service manager on Linux.
func newManager(opts ManagerOptions) (Manager, error) {
	return &systemdManager{runner: execRunner{}, requireRoot: true}, nil
}
