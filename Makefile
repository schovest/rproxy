# rproxy Makefile — cross-platform build
BINARY   := rproxy
MAIN     := ./cmd/rproxy
BUILD_DIR := build

# Auto-detect host OS / Arch for default build
HOST_OS   := $(shell go env GOOS)
HOST_ARCH := $(shell go env GOARCH)

# Build-time metadata
VERSION  ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS  := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

.PHONY: all build clean test vet linux windows darwin build-ui build-ui-server dev-ui dev-ui-server build-frontend build-all run-web

all: linux windows darwin

## Build for host OS/Arch
build: $(BUILD_DIR)/$(BINARY)-$(HOST_OS)-$(HOST_ARCH)$(if $(filter windows,$(HOST_OS)),.exe,)

## Linux targets
linux: linux-amd64 linux-arm64
linux-amd64: $(BUILD_DIR)/$(BINARY)-linux-amd64
linux-arm64: $(BUILD_DIR)/$(BINARY)-linux-arm64

## Windows targets
windows: windows-amd64 windows-arm64
windows-amd64: $(BUILD_DIR)/$(BINARY)-windows-amd64.exe
windows-arm64: $(BUILD_DIR)/$(BINARY)-windows-arm64.exe

## macOS targets
darwin: darwin-amd64 darwin-arm64
darwin-amd64: $(BUILD_DIR)/$(BINARY)-darwin-amd64
darwin-arm64: $(BUILD_DIR)/$(BINARY)-darwin-arm64

## Build recipes
$(BUILD_DIR)/$(BINARY)-linux-amd64:
	@mkdir -p $(BUILD_DIR)
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-linux-arm64:
	@mkdir -p $(BUILD_DIR)
	GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-windows-amd64.exe:
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-windows-arm64.exe:
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-darwin-amd64:
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

$(BUILD_DIR)/$(BINARY)-darwin-arm64:
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $@ $(MAIN)

## Run tests
test:
	go test -count=1 ./...

## Run tests with race detector
test-race:
	go test -race -count=1 ./...

## Vet all packages
vet:
	go vet ./...

## Build UI (desktop mode) - requires wails3 CLI
build-ui:
	wails3 task build

## Build UI (web-only mode) - requires wails3 CLI
build-ui-server:
	wails3 task build:server

## Run UI in dev mode - requires wails3 CLI
dev-ui:
	wails3 task dev

## Run UI in web-only dev mode - requires wails3 CLI
dev-ui-server:
	wails3 task dev:server

## Build full binary with UI (web-only mode, no Wails needed)
build-all: build-frontend
	@mkdir -p $(BUILD_DIR)
	@cp -r frontend/dist internal/ui/frontend/ 2>/dev/null || true
	GOOS=$(HOST_OS) GOARCH=$(HOST_ARCH) go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) $(MAIN)

## Build frontend assets and sync to embed location
build-frontend:
	cd frontend && npm run build
	@mkdir -p internal/ui/frontend/dist
	@cp -r frontend/dist/* internal/ui/frontend/dist/

## Run web-only UI server (builds frontend if needed)
run-web: build-all
	$(BUILD_DIR)/$(BINARY) ui --web-only --listen 0.0.0.0:9528

## Remove build artifacts
clean:
	rm -rf $(BUILD_DIR)
