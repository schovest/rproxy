//go:build desktop

package ui

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func (a *App) Run(webOnly bool, listenAddr string) error {
	// Start daemon
	a.daemon = daemon.New(a.cfg)
	if err := a.daemon.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	// Build Wails application options
	opts := application.Options{
		Name: "rproxy",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(getAssets()),
		},
	}

	if webOnly {
		opts.Server = application.ServerOptions{
			Host: parseHost(listenAddr),
			Port: parsePort(listenAddr),
		}
	}

	// Create Wails application
	app := application.New(opts)

	// Register services using Wails v3 NewService API
	ruleSvc := NewRuleService(a.daemon, a)
	statsSvc := NewStatsService(a.daemon, a)
	logSvc := NewLogService(a)
	sysSvc := NewSystemService(a.daemon, a)

	app.RegisterService(application.NewService(ruleSvc))
	app.RegisterService(application.NewService(statsSvc))
	app.RegisterService(application.NewService(logSvc))
	app.RegisterService(application.NewService(sysSvc))

	// Start background goroutines
	go a.pollStats(app)
	go a.forwardLogs(app)

	if !webOnly {
		// Desktop mode — create window
		app.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:  "rproxy",
			Width:  1100,
			Height: 750,
			URL:    "/",
		})

		// Optionally also start HTTP server for remote access
		if listenAddr != "" {
			go a.startAPIServer(listenAddr)
		}
	}

	// Handle OS signals for graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		a.daemon.Shutdown()
		a.cancel()
		app.Quit()
	}()

	return app.Run()
}

func (a *App) EmitEvent(name string, data interface{}) {
	// In desktop mode, emit via Wails event system
	// This is called from bindings, which also run in desktop mode
}

func (a *App) pollStats(app *application.App) {
	// Wails desktop stats polling — uses Wails event system
}

func (a *App) forwardLogs(app *application.App) {
	// Wails desktop log forwarding — uses Wails event system
}
