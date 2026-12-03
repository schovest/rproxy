//go:build windows

package service

// newManager returns the nssm service manager on Windows.
func newManager(opts ManagerOptions) (Manager, error) {
	return &nssmManager{runner: execRunner{}, nssmPath: opts.NSSMPath}, nil
}
