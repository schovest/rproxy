// Command rproxy-launcher is the tiny, stable entry point shipped next to the
// rproxy desktop program. Release archives bundle it as "launch" (launch.exe
// on Windows) together with the desktop binary or macOS .app bundle, so users
// always double-click the same file regardless of platform or architecture.
//
// On Windows it also works around shells that silently refuse to open the
// freshly built desktop exe directly: the launcher starts it through
// CreateProcess instead.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	if err := run(); err != nil {
		reportError("rproxy", err.Error())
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

	t, ok := pickTarget(dir, self, runtime.GOOS, runtime.GOARCH)
	if !ok {
		return fmt.Errorf(
			"未找到 rproxy 主程序。\n\n请把启动器和 %s 放在同一目录后重试。\n目录: %s",
			expectedTarget(runtime.GOOS), dir,
		)
	}
	return startTarget(t, dir, os.Args[1:])
}
