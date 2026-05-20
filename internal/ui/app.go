package ui

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
	"rproxy/internal/logger"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	daemon  *daemon.Daemon
	cfg     *config.Config
	version string
	ctx     context.Context
	cancel  context.CancelFunc
	wails   *application.App
}

func NewApp(cfg *config.Config, version string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{cfg: cfg, version: version, ctx: ctx, cancel: cancel}
}

func (a *App) Version() string { return a.version }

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
	a.wails = app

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
	go a.pollStats()
	go a.forwardLogs()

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
			go a.startHTTPServer(listenAddr)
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
	if a.wails != nil {
		a.wails.Event.Emit(name, data)
	}
}

func (a *App) pollStats() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			statsSvc := NewStatsService(a.daemon, a)
			snap := statsSvc.GetStats()
			a.EmitEvent(EventStatsUpdate, snap)
		}
	}
}

func (a *App) forwardLogs() {
	ch := logger.Subscribe()
	for {
		select {
		case <-a.ctx.Done():
			return
		case entry, ok := <-ch:
			if !ok {
				return
			}
			a.EmitEvent(EventLogEntry, entry)
		}
	}
}

func (a *App) startHTTPServer(addr string) {
	sub, err := fs.Sub(getAssets(), "frontend/dist")
	if err != nil {
		log.Printf("HTTP server: %v", err)
		return
	}

	ruleSvc := NewRuleService(a.daemon, a)
	statsSvc := NewStatsService(a.daemon, a)
	logSvc := NewLogService(a)
	sysSvc := NewSystemService(a.daemon, a)

	ws := NewWebServer(ruleSvc, statsSvc, logSvc, sysSvc, a)
	apiHandler := ws.Handler()

	mux := http.NewServeMux()
	mux.Handle("/api/", apiHandler)
	mux.Handle("/ws", apiHandler)
	mux.Handle("/", http.FileServer(http.FS(sub)))

	log.Printf("HTTP server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Printf("HTTP server: %v", err)
	}
}

func getAssets() fs.FS {
	sub, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	return sub
}

func parseHost(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "localhost"
	}
	return host
}

func parsePort(addr string) int {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 9528
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return 9528
	}
	return port
}
