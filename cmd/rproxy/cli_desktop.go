//go:build desktop

package main

import (
	"fmt"

	"rproxy/internal/config"
	"rproxy/internal/ui"

	"github.com/spf13/cobra"
)

var desktopListenAddr string

func init() {
	rootCmd.Use = "rproxy-desktop"
	rootCmd.Short = "rproxy desktop — reverse proxy with native UI"
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}
		app := ui.NewApp(cfg, version)
		return app.Run(false, desktopListenAddr)
	}
	rootCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	rootCmd.Flags().StringVar(&desktopListenAddr, "listen", "", "Also start HTTP server for remote browser access (e.g. 0.0.0.0:9528)")
}
