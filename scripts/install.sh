#!/bin/sh
# rproxy install script — remote install & upgrade
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/schovest/rproxy/main/scripts/install.sh | sh
#
# Installs the latest rproxy server binary to ~/.local/bin.
# Re-running upgrades to the latest version automatically.

set -eu

OWNER="schovest"
REPO="rproxy"
INSTALL_DIR="${HOME}/.local/bin"
BINARY_NAME="rproxy"

# ── Helpers ──────────────────────────────────────────────

info()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
ok()    { printf '\033[1;32m  ✓\033[0m %s\n' "$*"; }
err()   { printf '\033[1;31m  ✗\033[0m %s\n' "$*" >&2; }

need_cmd() {
    command -v "$1" >/dev/null 2>&1 || { err "required command not found: $1"; exit 1; }
}

# ── Pre-flight checks ───────────────────────────────────

need_cmd uname
need_cmd curl
need_cmd rm

# ── Detect OS / Arch ────────────────────────────────────

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)

case "$OS" in
    linux)         OS=linux   ;;
    darwin)        OS=darwin  ;;
    *) err "unsupported OS: $uname -s ($OS)"; exit 1 ;;
esac

case "$ARCH" in
    x86_64|amd64)  ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) err "unsupported architecture: $ARCH"; exit 1 ;;
esac

info "Detected platform: ${OS}/${ARCH}"

# ── Get latest version (redirect-based, no API) ─────────
#
# Uses the /releases/latest redirect which returns the tag URL.
# This avoids GitHub API rate limits entirely.

get_latest_version() {
    _url=$(curl -fsSL -o /dev/null -w '%{url_effective}' \
        "https://github.com/${OWNER}/${REPO}/releases/latest" 2>/dev/null || true)
    # Extract tag from URL: .../releases/tag/v1.2.3 → v1.2.3
    _tag="${_url##*/}"
    if [ -z "$_tag" ] || [ "$_tag" = "latest" ]; then
        err "could not determine latest version"
        err "please check your network or specify a version manually"
        exit 1
    fi
    echo "$_tag"
}

# ── Get installed version (if any) ──────────────────────

get_installed_version() {
    if command -v "$BINARY_NAME" >/dev/null 2>&1; then
        # Output: "rproxy version v1.2.3, build abc1234"
        "$BINARY_NAME" version 2>/dev/null \
            | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' \
            | head -1 || true
    fi
}

# ── Main ────────────────────────────────────────────────

LATEST=$(get_latest_version)
info "Latest version: ${LATEST}"

CURRENT=$(get_installed_version)
if [ -n "$CURRENT" ]; then
    if [ "$CURRENT" = "$LATEST" ]; then
        ok "rproxy ${CURRENT} is already installed and up to date"
        exit 0
    fi
    info "Upgrading: ${CURRENT} → ${LATEST}"
else
    info "Installing rproxy ${LATEST}"
fi

# ── Download ────────────────────────────────────────────

ASSET="${BINARY_NAME}-${OS}-${ARCH}"
DOWNLOAD_URL="https://github.com/${OWNER}/${REPO}/releases/download/${LATEST}/${ASSET}"

TMPFILE=$(mktemp)
cleanup() { rm -f "$TMPFILE"; }
trap cleanup EXIT

info "Downloading ${DOWNLOAD_URL}"
if ! curl -fsSL -o "$TMPFILE" "$DOWNLOAD_URL"; then
    err "download failed"
    err "the asset '${ASSET}' may not exist in release ${LATEST}"
    exit 1
fi
ok "Download complete"

# ── Install ─────────────────────────────────────────────

mkdir -p "$INSTALL_DIR"
chmod +x "$TMPFILE"
mv "$TMPFILE" "${INSTALL_DIR}/${BINARY_NAME}"
trap - EXIT  # disable cleanup, file already moved

ok "Installed to ${INSTALL_DIR}/${BINARY_NAME}"

# ── Verify ──────────────────────────────────────────────

INSTALLED=$("${INSTALL_DIR}/${BINARY_NAME}" version 2>/dev/null \
    | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' | head -1 || echo "unknown")
ok "Version: ${INSTALLED}"

# ── PATH hint ───────────────────────────────────────────

if ! echo "$PATH" | tr ':' '\n' | grep -qx "$INSTALL_DIR"; then
    printf '\n'
    info "Add ${INSTALL_DIR} to your PATH:"
    printf '\n'
    case "$SHELL" in
        */zsh)   printf '  echo '\''export PATH="%s:$PATH"'\'' >> ~/.zshrc\n' "$INSTALL_DIR" ;;
        */fish)  printf '  fish_add_path %s\n' "$INSTALL_DIR" ;;
        *)       printf '  echo '\''export PATH="%s:$PATH"'\'' >> ~/.bashrc\n' "$INSTALL_DIR" ;;
    esac
    printf '\n'
fi

info "Done!"
