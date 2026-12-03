//go:build desktop

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"rproxy/internal/config"
	"rproxy/internal/ui"

	"github.com/spf13/cobra"
)

// runGUI opens the native desktop window. It is only compiled into the
// desktop build.
func runGUI(configPath string, explicit bool, listenAddr string) error {
	logFile, err := ui.InitFileLog(version)
	if err != nil {
		return fmt.Errorf("init file log: %w", err)
	}
	defer logFile.Close()

	cfg, effectivePath, err := loadGUIConfig(configPath, explicit)
	if err != nil {
		return err
	}
	if err := ui.NewApp(cfg, version, effectivePath).Run(false, listenAddr); err != nil {
		return fmt.Errorf("run gui: %w", err)
	}
	return nil
}

// runDefault is invoked when the desktop binary is started without a
// subcommand (for example from a .desktop launcher).
func runDefault(cmd *cobra.Command) error {
	return runGUI(defaultConfigFile, false, "")
}

// loadGUIConfig preserves the desktop fallback behavior: use the explicit
// config if given, otherwise try ./config.toml, then config.toml next to the
// executable, and finally an empty config.
func loadGUIConfig(path string, explicit bool) (*config.Config, string, error) {
	cfg, err := config.Parse(path)
	if err == nil {
		return cfg, path, nil
	}
	if explicit {
		return nil, "", fmt.Errorf("parse config: %w", err)
	}
	if exe, exeErr := os.Executable(); exeErr == nil {
		fallback := filepath.Join(filepath.Dir(exe), defaultConfigFile)
		if fallbackCfg, fbErr := config.Parse(fallback); fbErr == nil {
			return fallbackCfg, fallback, nil
		}
	}
	empty, err := config.ParseString("")
	if err != nil {
		return nil, "", fmt.Errorf("parse empty config: %w", err)
	}
	return empty, "", nil
}
