//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// reportError shows a native alert when the launcher was started from Finder,
// and falls back to stderr when osascript is unavailable.
func reportError(title, text string) {
	script := fmt.Sprintf("display alert %q message %q as critical", title, text)
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", title, text)
	}
}
