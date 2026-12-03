//go:build !desktop

package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// runGUI is unavailable in the server-only build.
func runGUI(configPath string, explicit bool, listenAddr string) error {
	return fmt.Errorf("GUI mode requires the desktop build; rebuild with: go build -tags desktop -o rproxy-desktop ./cmd/rproxy")
}

// runDefault prints help in server mode.
func runDefault(cmd *cobra.Command) error {
	return cmd.Help()
}
