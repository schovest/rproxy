//go:build !desktop

package main

import (
	"fmt"

	"rproxy/internal/config"
	"rproxy/internal/ui"

	"github.com/spf13/cobra"
)

var uiListenAddr string

var uiCmd = &cobra.Command{
	Use:   "ui",
	Short: "Start rproxy with web UI",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Parse(configPath)
		if err != nil {
			return fmt.Errorf("parse config: %w", err)
		}

		app := ui.NewApp(cfg, version, configPath)
		return app.Run(true, uiListenAddr)
	},
}

func init() {
	rootCmd.AddCommand(uiCmd)

	uiCmd.Flags().StringVarP(&configPath, "config", "c", "config.toml", "Config file path")
	uiCmd.Flags().StringVar(&uiListenAddr, "listen", "", "HTTP server address (default localhost:9528)")
}
