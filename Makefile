# rproxy Makefile
BINARY   := rproxy
MAIN     := ./cmd/rproxy
BUILD_DIR := build
ICON_DIR  := assets/logo

# Cross-platform launcher sources (bundled into desktop archives as `launch`)
LAUNCHER_SOURCES := $(wildcard cmd/rproxy-launcher/*.go)

# Auto-detect host OS / Arch for default build
HOST_OS   := $(shell go env GOOS)
HOST_ARCH := $(shell go env GOARCH)

# Build-time metadata
VERSION    ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)

# Dotted numeric version for Windows VERSIONINFO and the macOS Info.plist
APP_VERSION := $(shell printf '%s' '$(VERSION)' | sed -E 's/^v//' | grep -Eo '^[0-9]+\.[0-9]+\.[0-9]+' || echo 0.0.0)

# Install prefix
PREFIX   ?= /usr/local

.PHONY: all build build-server build-desktop install uninstall \
        allarch \
        linux linux-server linux-amd64-server linux-arm64-server \
        linux-desktop linux-amd64-desktop linux-arm64-desktop \
        windows windows-server windows-amd64-server windows-arm64-server \
        windows-desktop windows-amd64-desktop windows-arm64-desktop \
        launcher windows-launcher windows-amd64-launcher windows-arm64-launcher \
        linux-launcher linux-amd64-launcher linux-arm64-launcher \
        darwin-launcher darwin-amd64-launcher darwin-arm64-launcher \
        windows-desktop-debug windows-amd64-desktop-debug windows-arm64-desktop-debug \
        darwin darwin-server darwin-amd64-server darwin-arm64-server \
        darwin-app darwin-amd64-app darwin-arm64-app \
        desktop-packages windows-desktop-package linux-desktop-package darwin-desktop-package \
        icons winres \
        test test-race vet clean help run-web build-frontend

# Default: build both server + desktop
all: build

## Build server and desktop binaries for current OS/Arch
build: build-server build-desktop

## Build server binary (web UI, no Wails dependency)
build-server: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=$(HOST_OS) GOARCH=$(HOST_ARCH) go build -tags "server" -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) $(MAIN)

## Build desktop binary with Wails native window (requires webkitgtk)
build-desktop: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=$(HOST_OS) GOARCH=$(HOST_ARCH) go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/rproxy-desktop $(MAIN)

## Install binaries, hicolor icons and the .desktop entry under PREFIX
install: build
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 755 $(BUILD_DIR)/$(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)
	install -m 755 $(BUILD_DIR)/rproxy-desktop $(DESTDIR)$(PREFIX)/bin/rproxy-desktop
	@for size in 16 24 32 48 64 128 256 512; do \
		install -d $(DESTDIR)$(PREFIX)/share/icons/hicolor/$${size}x$${size}/apps; \
		install -m 644 $(ICON_DIR)/rproxy-$$size.png \
			$(DESTDIR)$(PREFIX)/share/icons/hicolor/$${size}x$${size}/apps/rproxy.png; \
	done
	install -d $(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps
	install -m 644 $(ICON_DIR)/rproxy.svg $(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/rproxy.svg
	install -d $(DESTDIR)$(PREFIX)/share/applications
	echo '[Desktop Entry]'                                                  > $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Type=Application'                                                >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Name=rproxy'                                                     >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Comment=Reverse proxy with native UI'                            >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Exec=$(PREFIX)/bin/rproxy-desktop'                               >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Icon=rproxy'                                                     >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'StartupWMClass=rproxy'                                           >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Categories=Network;System;'                                      >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Keywords=rproxy;proxy;reverse proxy;'                            >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	echo 'Terminal=false'                                                  >> $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop

## Uninstall binaries, icons and the .desktop entry
uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)
	rm -f $(DESTDIR)$(PREFIX)/bin/rproxy-desktop
	rm -f $(DESTDIR)$(PREFIX)/share/applications/rproxy.desktop
	rm -f $(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/rproxy.svg
	@for size in 16 24 32 48 64 128 256 512; do \
		rm -f $(DESTDIR)$(PREFIX)/share/icons/hicolor/$${size}x$${size}/apps/rproxy.png; \
	done

## Cross-compile all binaries for all platforms (server + desktop)
allarch: linux windows darwin

# ── Server targets (pure Go, cross-compile anywhere) ──

## Linux targets (server + desktop)
linux: linux-server linux-desktop
linux-server: linux-amd64-server linux-arm64-server
linux-amd64-server: $(BUILD_DIR)/$(BINARY)-linux-amd64
linux-arm64-server: $(BUILD_DIR)/$(BINARY)-linux-arm64

## Windows targets (server + desktop)
windows: windows-server windows-desktop windows-launcher
windows-server: windows-amd64-server windows-arm64-server
windows-amd64-server: $(BUILD_DIR)/$(BINARY)-windows-amd64.exe
windows-arm64-server: $(BUILD_DIR)/$(BINARY)-windows-arm64.exe

## macOS targets (server + desktop)
darwin: darwin-server darwin-desktop
darwin-server: darwin-amd64-server darwin-arm64-server
darwin-amd64-server: $(BUILD_DIR)/$(BINARY)-darwin-amd64
darwin-arm64-server: $(BUILD_DIR)/$(BINARY)-darwin-arm64

darwin-desktop: darwin-amd64-desktop darwin-arm64-desktop
darwin-amd64-desktop: $(BUILD_DIR)/rproxy-desktop-darwin-amd64
darwin-arm64-desktop: $(BUILD_DIR)/rproxy-desktop-darwin-arm64

$(BUILD_DIR)/$(BINARY)-linux-amd64: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=linux   GOARCH=amd64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-linux-arm64: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=linux   GOARCH=arm64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-windows-amd64.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-windows-arm64.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=arm64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-darwin-amd64: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin  GOARCH=amd64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-darwin-arm64: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin  GOARCH=arm64 go build -tags "server" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

# ── Desktop targets (require CGO + platform webkit, build on same OS only) ──

## Linux desktop targets (requires webkitgtk dev headers)
linux-desktop: linux-amd64-desktop linux-arm64-desktop
linux-amd64-desktop: $(BUILD_DIR)/rproxy-desktop-linux-amd64
linux-arm64-desktop: $(BUILD_DIR)/rproxy-desktop-linux-arm64

$(BUILD_DIR)/rproxy-desktop-linux-amd64: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/rproxy-desktop-linux-arm64: build-frontend
	@if ! command -v aarch64-linux-gnu-gcc > /dev/null 2>&1; then \
		echo "SKIP rproxy-desktop-linux-arm64: install gcc-aarch64-linux-gnu for arm64 desktop cross-compilation"; \
	else \
		mkdir -p $(BUILD_DIR) && \
		GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN); \
	fi

## macOS desktop targets (requires macOS SDK; cross-compile from Linux needs osxcross)

$(BUILD_DIR)/rproxy-desktop-darwin-amd64: build-frontend
	@mkdir -p $(BUILD_DIR)
	@if [ "$(HOST_OS)" != "darwin" ] && ! command -v x86_64-apple-darwin24-clang > /dev/null 2>&1 && ! command -v o64-clang > /dev/null 2>&1; then \
		echo "  SKIP rproxy-desktop-darwin-amd64: build on macOS or install osxcross for cross-compilation"; \
	else \
		GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN); \
	fi

$(BUILD_DIR)/rproxy-desktop-darwin-arm64: build-frontend
	@mkdir -p $(BUILD_DIR)
	@if [ "$(HOST_OS)" != "darwin" ] && ! command -v arm64-apple-darwin24-clang > /dev/null 2>&1 && ! command -v oa64-clang > /dev/null 2>&1; then \
		echo "  SKIP rproxy-desktop-darwin-arm64: build on macOS or install osxcross for cross-compilation"; \
	else \
		GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN); \
	fi

## Windows desktop targets (pure Go, uses WebView2 via syscall)
windows-desktop: windows-amd64-desktop windows-arm64-desktop
windows-amd64-desktop: $(BUILD_DIR)/rproxy-desktop-windows-amd64.exe
windows-arm64-desktop: $(BUILD_DIR)/rproxy-desktop-windows-arm64.exe

$(BUILD_DIR)/rproxy-desktop-windows-amd64.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags "desktop" -ldflags "$(LDFLAGS) -H windowsgui" -o $@ $(MAIN)

$(BUILD_DIR)/rproxy-desktop-windows-arm64.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -tags "desktop" -ldflags "$(LDFLAGS) -H windowsgui" -o $@ $(MAIN)

# ── Launchers (bundled into desktop archives as `launch`) ──

## Build every platform's launcher
launcher: windows-launcher linux-launcher darwin-launcher

## Windows launcher: double-click entry point for shells that block the main exe
windows-launcher: windows-amd64-launcher windows-arm64-launcher
windows-amd64-launcher: $(BUILD_DIR)/launch-windows-amd64.exe
windows-arm64-launcher: $(BUILD_DIR)/launch-windows-arm64.exe

$(BUILD_DIR)/launch-windows-amd64.exe: $(LAUNCHER_SOURCES) cmd/rproxy-launcher/rsrc_windows_amd64.syso
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui" -o $@ ./cmd/rproxy-launcher/

$(BUILD_DIR)/launch-windows-arm64.exe: $(LAUNCHER_SOURCES) cmd/rproxy-launcher/rsrc_windows_arm64.syso
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui" -o $@ ./cmd/rproxy-launcher/

## Linux launcher (pure Go, cross-compiles anywhere)
linux-launcher: linux-amd64-launcher linux-arm64-launcher
linux-amd64-launcher: $(BUILD_DIR)/launch-linux-amd64
linux-arm64-launcher: $(BUILD_DIR)/launch-linux-arm64

$(BUILD_DIR)/launch-linux-amd64: $(LAUNCHER_SOURCES)
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o $@ ./cmd/rproxy-launcher/

$(BUILD_DIR)/launch-linux-arm64: $(LAUNCHER_SOURCES)
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-s -w" -o $@ ./cmd/rproxy-launcher/

## macOS launcher (pure Go, cross-compiles anywhere)
darwin-launcher: darwin-amd64-launcher darwin-arm64-launcher
darwin-amd64-launcher: $(BUILD_DIR)/launch-darwin-amd64
darwin-arm64-launcher: $(BUILD_DIR)/launch-darwin-arm64

$(BUILD_DIR)/launch-darwin-amd64: $(LAUNCHER_SOURCES)
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o $@ ./cmd/rproxy-launcher/

$(BUILD_DIR)/launch-darwin-arm64: $(LAUNCHER_SOURCES)
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-s -w" -o $@ ./cmd/rproxy-launcher/

# ── Desktop release archives ──
#
# One archive per platform/arch. Inside every archive the names are fixed:
#   windows  launch.exe + rproxy-desktop.exe   (.zip)
#   linux    launch     + rproxy-desktop       (.tar.gz)
#   darwin   launch     + rproxy.app           (.zip)
# so the launcher always finds the desktop program next to it.

## Build all desktop release archives available on this host
desktop-packages: windows-desktop-package linux-desktop-package darwin-desktop-package

## Windows desktop archives: rproxy-desktop-windows-{amd64,arm64}.zip
windows-desktop-package: windows-desktop windows-launcher
	@for arch in amd64 arm64; do \
		./scripts/make-desktop-package.sh windows $$arch || exit 1; \
	done

## Linux desktop archives: rproxy-desktop-linux-<arch>.tar.gz (skips arches not built)
linux-desktop-package: linux-desktop linux-launcher
	@for arch in amd64 arm64; do \
		if [ -f $(BUILD_DIR)/rproxy-desktop-linux-$$arch ]; then \
			./scripts/make-desktop-package.sh linux $$arch || exit 1; \
		else \
			echo "  SKIP rproxy-desktop-linux-$$arch.tar.gz: desktop binary not built"; \
		fi; \
	done

## macOS desktop archives: rproxy-desktop-darwin-<arch>.zip (run on macOS)
darwin-desktop-package: darwin-desktop darwin-launcher darwin-app
	@for arch in amd64 arm64; do \
		if [ -d $(BUILD_DIR)/rproxy-darwin-$$arch.app ]; then \
			./scripts/make-desktop-package.sh darwin $$arch || exit 1; \
		else \
			echo "  SKIP rproxy-desktop-darwin-$$arch.zip: app bundle not built"; \
		fi; \
	done

## Windows desktop debug targets (no -H windowsgui — console output visible, includes symbols)
windows-desktop-debug: windows-amd64-desktop-debug windows-arm64-desktop-debug
windows-amd64-desktop-debug: $(BUILD_DIR)/rproxy-desktop-windows-amd64-debug.exe
windows-arm64-desktop-debug: $(BUILD_DIR)/rproxy-desktop-windows-arm64-debug.exe

$(BUILD_DIR)/rproxy-desktop-windows-amd64-debug.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/rproxy-desktop-windows-arm64-debug.exe: build-frontend
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -tags "desktop" -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

# ── Brand assets ──

## Regenerate PNG/ICO/ICNS assets from assets/logo/rproxy.svg (needs ImageMagick)
icons:
	./scripts/gen-icons.sh

## Rebuild the Windows .syso icon/version resources (needs network + go-winres)
winres:
	go run github.com/tc-hib/go-winres@v0.3.3 simply \
		--icon $(ICON_DIR)/rproxy.ico \
		--arch amd64,arm64 \
		--out cmd/rproxy/rsrc \
		--manifest none \
		--file-description "Multi-protocol reverse proxy" \
		--product-name "rproxy" \
		--product-version $(APP_VERSION) \
		--file-version $(APP_VERSION) \
		--copyright "MIT License"
	cp cmd/rproxy/rsrc_windows_amd64.syso cmd/rproxy-launcher/rsrc_windows_amd64.syso
	cp cmd/rproxy/rsrc_windows_arm64.syso cmd/rproxy-launcher/rsrc_windows_arm64.syso

## Package the desktop binaries as macOS .app bundles (run on macOS)
darwin-app: darwin-amd64-app darwin-arm64-app

darwin-amd64-app: $(BUILD_DIR)/rproxy-desktop-darwin-amd64
	@if [ -f "$<" ]; then \
		./scripts/make-app-bundle.sh $< "$(APP_VERSION)" "$(BUILD_DIR)/rproxy-darwin-amd64.app"; \
	else echo "  SKIP rproxy-darwin-amd64.app: desktop binary not built"; fi

darwin-arm64-app: $(BUILD_DIR)/rproxy-desktop-darwin-arm64
	@if [ -f "$<" ]; then \
		./scripts/make-app-bundle.sh $< "$(APP_VERSION)" "$(BUILD_DIR)/rproxy-darwin-arm64.app"; \
	else echo "  SKIP rproxy-darwin-arm64.app: desktop binary not built"; fi

# ── Dev & test ──

## Run tests
test:
	go test -count=1 ./...

## Run tests with race detector
test-race:
	go test -race -count=1 ./...

## Vet all packages
vet:
	go vet ./...

## Build frontend assets and sync to embed location
build-frontend:
	@if [ -f internal/ui/frontend/dist/index.html ]; then \
		echo "  frontend assets already present, skipping build"; \
	elif [ -f frontend/dist/index.html ]; then \
		echo "  frontend dist exists, syncing to embed location"; \
	elif command -v npm >/dev/null 2>&1; then \
		cd frontend && [ -d node_modules ] || npm install && npm run build; \
	else \
		echo "  SKIP: frontend assets not found (install npm to build frontend)"; \
		exit 0; \
	fi
	@if [ -d frontend/dist ]; then \
		mkdir -p internal/ui/frontend/dist && \
		cp -r frontend/dist/* internal/ui/frontend/dist/; \
	fi

## Run web UI server
run-web: build-server
	$(BUILD_DIR)/$(BINARY) run --webui --listen 0.0.0.0:9528

## Remove all build artifacts, frontend output and caches
clean:
	rm -rf $(BUILD_DIR)
	rm -rf frontend/dist
	rm -rf frontend/node_modules/.vite
	rm -rf internal/ui/frontend/dist

## Show help
help:
	@echo "rproxy — reverse proxy with web/desktop UI"
	@echo ""
	@echo "Usage: make <target>"
	@echo ""
	@echo "Targets:"
	@awk '/^## / { desc=substr($$0, 4); next } \
	     /^[a-zA-Z_-]+:/ && desc { split($$0, a, ":"); printf "  \033[36m%-35s\033[0m %s\n", a[1], desc; desc="" }' \
	     $(MAKEFILE_LIST) | sort -k2
