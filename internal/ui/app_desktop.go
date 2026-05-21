//go:build desktop

package ui

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"rproxy/internal/daemon"
	"rproxy/internal/logger"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func (a *App) Run(webOnly bool, listenAddr string) error {
	// Start daemon
	a.daemon = daemon.New(a.cfg)
	if err := a.daemon.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	// Always start internal HTTP API server (serves frontend + API + WebSocket)
	internalAddr := "127.0.0.1:9529"
	go a.startAPIServer(internalAddr)
	go a.forwardLogs()
	fmt.Printf("rproxy internal API on %s\n", internalAddr)

	if webOnly {
		// Server-only mode via desktop binary: no window, just HTTP
		externalAddr := listenAddr
		if externalAddr == "" {
			externalAddr = "0.0.0.0:9528"
		}
		go a.startAPIServer(externalAddr)
		fmt.Printf("rproxy UI server started on %s\n", externalAddr)

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		a.daemon.Shutdown()
		a.cancel()
		return nil
	}

	// Desktop mode: open native window pointing to internal HTTP server
	opts := application.Options{
		Name: "rproxy",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(getAssets()),
		},
		OnShutdown: func() {
			a.daemon.Shutdown()
			a.cancel()
		},
	}

	app := application.New(opts)
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "rproxy",
		Width:  1100,
		Height: 750,
		URL:    "http://" + internalAddr + "/",
	})

	// Optionally also start external HTTP server for remote browser access
	if listenAddr != "" {
		go a.startAPIServer(listenAddr)
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		app.Quit()
	}()

	return app.Run()
}

func (a *App) EmitEvent(name string, data interface{}) {
	// In desktop mode, events are pushed via WebSocket
	// (the HTTP server's handleWebSocket subscribes to logger directly)
}

func (a *App) forwardLogs() {
	ch := logger.Subscribe()
	defer logger.Unsubscribe(ch)
	for {
		select {
		case <-a.ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			// Logs forwarded to WebSocket clients via WebServer
		}
	}
}
