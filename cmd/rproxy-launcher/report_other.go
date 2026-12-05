//go:build !windows && !darwin

package main

import (
	"fmt"
	"os"
)

// reportError prints the failure to stderr. On Linux the launcher is normally
// started from a file manager that discards stderr, but there is no reliably
// available GUI toolkit to show a dialog with.
func reportError(title, text string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, text)
}
