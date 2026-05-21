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

	// In server mode (no Wails), just start the HTTP server
	addr := listenAddr
	if addr == "" {
		addr = "localhost:9528"
	}

	// Start background log forwarding for WebSocket clients
	go a.forwardLogs()

	// Start API server
	go a.startAPIServer(addr, nil)

	fmt.Printf("rproxy UI server started on %s\n", addr)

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

func (a *App) forwardLogs() {
	ch := logger.Subscribe()
	for {
		select {
		case <-a.ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			// In server mode, logs are forwarded to WebSocket clients
			// via the WebServer's handleWebSocket which subscribes to logger directly.
		}
	}
}
