//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
)

// startTarget launches the desktop program next to the launcher.
//
// macOS release archives ship rproxy.app, so open(1) is used to start the
// bundle properly (Dock icon, activation, document handling). On other Unix
// systems the launcher spawns the sibling binary in its own session so it
// survives the launcher exiting.
func startTarget(t target, dir string, args []string) error {
	if t.bundle {
		openArgs := []string{"-a", t.path}
		if len(args) > 0 {
			openArgs = append(append(openArgs, "--args"), args...)
		}
		cmd := exec.Command("open", openArgs...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			if msg := string(out); msg != "" {
				return fmt.Errorf("无法打开 %s:\n%s%w", filepath.Base(t.path), msg, err)
			}
			return fmt.Errorf("无法打开 %s: %w", filepath.Base(t.path), err)
		}
		return nil
	}

	cmd := exec.Command(t.path, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 %s 失败:\n%w", filepath.Base(t.path), err)
	}
	return nil
}
