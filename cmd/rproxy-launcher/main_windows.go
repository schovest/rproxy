//go:build windows

// Command rproxy-launcher starts the rproxy desktop binary from the same
// directory. It exists because some Windows shells refuse to open the real
// executable directly while a plain CreateProcess launch works.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// target is set for the matching architecture at build time:
//
//	-X main.target=rproxy-desktop-windows-amd64.exe
var target = "rproxy-desktop-windows-amd64.exe"

var fallbacks = []string{
	"rproxy-desktop-windows-arm64.exe",
	"rproxy-desktop.exe",
	"rproxy-app.exe",
}

func main() {
	if err := run(); err != nil {
		messageBox("rproxy", err.Error())
		os.Exit(1)
	}
}

func run() error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法定位启动器: %w", err)
	}
	self, err = filepath.Abs(self)
	if err != nil {
		return fmt.Errorf("无法定位启动器: %w", err)
	}
	dir := filepath.Dir(self)

	targetPath := pickTarget(dir, self)
	if targetPath == "" {
		return fmt.Errorf("未找到 rproxy 主程序。\n\n请把启动器和 %s 放在同一目录。\n目录: %s", target, dir)
	}

	cmd := exec.Command(targetPath, os.Args[1:]...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 %s 失败:\n%w", filepath.Base(targetPath), err)
	}
	return nil
}

func pickTarget(dir, self string) string {
	names := append([]string{target}, fallbacks...)
	for _, name := range names {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "rproxy-desktop*.exe"))
	for _, m := range matches {
		if !strings.EqualFold(filepath.Clean(m), filepath.Clean(self)) {
			return m
		}
	}
	return ""
}

func messageBox(title, text string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	proc.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
