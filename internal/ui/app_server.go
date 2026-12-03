//go:build !desktop

package ui

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"rproxy/internal/daemon"
	"rproxy/internal/logger"
)

func (a *App) Run(webOnly bool, listenAddr string) error {
	// Start daemon
	a.daemon = daemon.New(a.cfg, a.configPath)
	if err := a.daemon.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	// The Web UI mode is still a daemon: expose the IPC control endpoint and
	// pid file so CLI commands work against it.
	ctl, err := daemon.StartControl(a.daemon, a.cfg.Server.ControlAddr, a.cfg.Server.PidFile)
	if err != nil {
		a.daemon.Shutdown()
		return fmt.Errorf("start control: %w", err)
	}
	defer ctl.Close()

	// In server mode (no Wails), just start the HTTP server
	addr := listenAddr
	if addr == "" {
		addr = "localhost:9528"
	}

	// Start API server
	go a.startAPIServer(addr, nil)

	logger.SysInfof("rproxy UI server started on %s", addr)

	// Handle OS signals for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	a.daemon.Shutdown()
	a.cancel()
	return nil
}

func (a *App) EmitEvent(name string, data interface{}) {
	// In server mode, events are pushed via WebSocket in the WebServer handler.
	// No-op here; the WebServer subscribes to logger directly.
}
