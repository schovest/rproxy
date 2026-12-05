//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// startTarget starts the sibling desktop exe through CreateProcess. This is
// the launch path that works on shells where opening the desktop exe directly
// is silently blocked.
func startTarget(t target, dir string, args []string) error {
	cmd := exec.Command(t.path, args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 %s 失败:\n%w", filepath.Base(t.path), err)
	}
	return nil
}

// reportError shows a native message box: launch.exe is built as a GUI binary,
// so stderr is not visible when the user double-clicks it.
func reportError(title, text string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	proc.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
