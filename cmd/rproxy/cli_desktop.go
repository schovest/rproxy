//go:build desktop

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"rproxy/internal/config"
	"rproxy/internal/ui"
)

const defaultConfig = "config.toml"

func main() {
	configFile := flag.String("c", defaultConfig, "Config file path")
	listenAddr := flag.String("listen", "", "Also start HTTP server for remote browser access (e.g. 0.0.0.0:9528)")
	flag.Parse()

	// Set up file logging at the earliest possible point so that
	// startup errors are captured even in GUI builds.
	logFile, err := ui.InitFileLog(version)
	if err != nil {
		os.Exit(1)
	}
	defer logFile.Close()

	cfg, err := parseConfig(*configFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	app := ui.NewApp(cfg, version, *configFile)
	if err := app.Run(false, *listenAddr); err != nil {
		fmt.Fprintf(os.Stderr, "run: %v\n", err)
		os.Exit(1)
	}
}

func parseConfig(path string) (*config.Config, error) {
	cfg, err := config.Parse(path)
	if err == nil {
		return cfg, nil
	}
	// If the user explicitly specified a path, don't fall back
	if path != defaultConfig {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	// Fallback: look for config.toml next to the executable
	exe, exeErr := os.Executable()
	if exeErr == nil {
		exePath := filepath.Join(filepath.Dir(exe), "config.toml")
		if fallbackCfg, fbErr := config.Parse(exePath); fbErr == nil {
			return fallbackCfg, nil
		}
	}
	// Last resort: start with empty config (zero rules)
	return config.ParseString("")
}
