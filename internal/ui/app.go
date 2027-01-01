package ui

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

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

	mu      sync.Mutex
	hub     *EventHub
	apiAddr string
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

// isLoopbackHost reports whether an address host only accepts loopback
// clients ("" means all interfaces, which is not loopback).
func isLoopbackHost(host string) bool {
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return strings.EqualFold(host, "localhost")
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
	if auth, err := NewAuthenticator(a.cfg.Server.AuthUsername, a.cfg.Server.AuthPassword); err != nil {
		logger.SysErrorf("API authentication disabled: %v", err)
	} else {
		ws.SetAuth(auth)
		switch {
		case auth.Enabled():
			logger.SysInfof("API authentication enabled for non-loopback clients (user %q)", auth.Username())
		case !isLoopbackHost(parseHost(addr)):
			logger.SysWarnf("HTTP API on %s is reachable from the network without authentication; set [server] auth_username/auth_password", addr)
		}
	}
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

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	a.mu.Lock()
	a.hub = ws.hub
	a.apiAddr = ln.Addr().String()
	a.mu.Unlock()

	// Shut the server down when the app context is cancelled.
	go func() {
		<-a.ctx.Done()
		srv.Close()
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		logger.SysErrorf("HTTP server %s: %v", addr, err)
	}
}

// EmitEvent pushes an event to every connected WebSocket client. It is a no-op
// when no HTTP server has been started.
func (a *App) EmitEvent(name string, data interface{}) {
	a.mu.Lock()
	hub := a.hub
	a.mu.Unlock()
	if hub != nil {
		hub.Broadcast(name, data)
	}
}

// APIAddr returns the address the HTTP API server bound to, empty before start.
func (a *App) APIAddr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.apiAddr
}
