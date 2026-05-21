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
	"rproxy/internal/logger"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct {
	daemon     *daemon.Daemon
	cfg        *config.Config
	version    string
	ctx        context.Context
	cancel     context.CancelFunc
	configPath string
}

func NewApp(cfg *config.Config, version string, configPath ...string) *App {
	cp := ""
	if len(configPath) > 0 {
		cp = configPath[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &App{cfg: cfg, version: version, ctx: ctx, cancel: cancel, configPath: cp}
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
// If ready is non-nil, it is closed once the listener is up.
func (a *App) startAPIServer(addr string, ready chan<- struct{}) {
	ruleSvc := NewRuleService(a.daemon, a)
	statsSvc := NewStatsService(a.daemon, a)
	logSvc := NewLogService(a)
	sysSvc := NewSystemService(a.daemon, a)

	ws := NewWebServer(ruleSvc, statsSvc, logSvc, sysSvc, a)
	apiHandler := ws.Handler()

	frontendFS := getAssets()
	mux := http.NewServeMux()
	mux.Handle("/api/", apiHandler)
	mux.Handle("/ws", apiHandler)
	mux.Handle("/", http.FileServer(http.FS(frontendFS)))

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.SysErrorf("HTTP server %s: %v", addr, err)
		if ready != nil {
			close(ready)
		}
		return
	}

	logger.SysInfof("HTTP server listening on %s", addr)
	if ready != nil {
		close(ready)
	}

	if err := http.Serve(ln, mux); err != nil {
		logger.SysErrorf("HTTP server %s: %v", addr, err)
	}
}
