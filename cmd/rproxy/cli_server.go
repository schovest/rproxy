//go:build !desktop

package main

import (
	"fmt"

	"rproxy/internal/config"
	"rproxy/internal/ui"

	"github.com/spf13/cobra"
)

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start rproxy with web UI",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}

		webOnly, _ := cmd.Flags().GetBool("web-only")
		listenAddr, _ := cmd.Flags().GetString("listen")

		app := ui.NewApp(cfg, version)
		return app.Run(webOnly, listenAddr)
	},
}

func init() {
	rootCmd.AddCommand(uiCmd)

	uiCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	uiCmd.Flags().Bool("web-only", false, "Run as web server only (no desktop window)")
	uiCmd.Flags().String("listen", "", "HTTP server address for browser access (e.g. 0.0.0.0:9528)")
}
