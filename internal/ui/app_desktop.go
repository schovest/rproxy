//go:build desktop

package ui

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"

	"rproxy/internal/brand"
	"rproxy/internal/daemon"
	"rproxy/internal/logger"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func userLogDir() (string, error) {
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData == "" {
			home := os.Getenv("USERPROFILE")
			if home == "" {
				return "", fmt.Errorf("cannot find user directory: APPDATA and USERPROFILE both unset")
			}
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "rproxy"), nil
	}
	dir := os.Getenv("XDG_CACHE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot find home directory: %w", err)
		}
		dir = filepath.Join(home, ".cache")
	}
	return filepath.Join(dir, "rproxy"), nil
}

func initFileLog(version string) (*os.File, error) {
	dir, err := userLogDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create log directory %s: %w", dir, err)
	}
	path := filepath.Join(dir, "rproxy.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("open log file %s: %w", path, err)
	}
	// File first: in GUI mode os.Stdout may fail, but file must always be written
	w := io.MultiWriter(f, os.Stdout)
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	logger.Default.SetOutput(w)
	logger.SysInfof("rproxy-desktop %s starting (log: %s)", version, path)
	return f, nil
}

// InitFileLog sets up file-based logging. Caller is responsible for closing the
// returned file (typically via defer). Must be called before any log output is
// needed.
func InitFileLog(version string) (*os.File, error) {
	return initFileLog(version)
}

func (a *App) Run(webOnly bool, listenAddr string) error {
	defer func() {
		if r := recover(); r != nil {
			logger.SysErrorf("PANIC: %v\n%s", r, debug.Stack())
			os.Exit(1)
		}
	}()

	// Start daemon
	a.daemon = daemon.New(a.cfg, a.configPath)
	if err := a.daemon.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	// Always start internal HTTP API server (serves frontend + API + WebSocket)
	internalAddr := "127.0.0.1:9529"
	internalReady := make(chan struct{})
	go a.startAPIServer(internalAddr, internalReady)

	if webOnly {
		// Server-only mode via desktop binary: no window, just HTTP. Like the
		// plain Web UI mode, this is a full daemon with IPC control.
		ctl, err := daemon.StartControl(a.daemon, a.cfg.Server.ControlAddr, a.cfg.Server.PidFile)
		if err != nil {
			a.daemon.Shutdown()
			return fmt.Errorf("start control: %w", err)
		}
		defer ctl.Close()

		externalAddr := listenAddr
		if externalAddr == "" {
			externalAddr = "localhost:9528"
		}
		<-internalReady
		go a.startAPIServer(externalAddr, nil)
		logger.SysInfof("rproxy UI server started on %s", externalAddr)

		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		a.daemon.Shutdown()
		a.cancel()
		return nil
	}

	// Wait for internal HTTP server to be ready before opening the window
	<-internalReady

	// Desktop mode: open native window pointing to internal HTTP server
	opts := application.Options{
		Name:        "rproxy",
		Description: "Multi-protocol reverse proxy",
		Icon:        brand.IconPNG,
		// Keep the WM_CLASS in sync with the installed .desktop entry so
		// desktop environments group the window under the rproxy icon.
		Linux: application.LinuxOptions{ProgramName: "rproxy"},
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
		go a.startAPIServer(listenAddr, nil)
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
