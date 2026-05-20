package ui

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	daemon  *daemon.Daemon
	cfg     *config.Config
	version string
	ctx     context.Context
	cancel  context.CancelFunc
}

func NewApp(cfg *config.Config, version string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{cfg: cfg, version: version, ctx: ctx, cancel: cancel}
}

func (a *App) Version() string { return a.version }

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

// startAPIServer starts an HTTP server serving both the API and static assets.
func (a *App) startAPIServer(addr string) {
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
