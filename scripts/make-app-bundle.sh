#!/usr/bin/env bash
# make-app-bundle.sh — wrap a rproxy-desktop binary in a macOS .app bundle.
#
# Usage: make-app-bundle.sh <binary> <version> <output.app>
#
# The bundle carries the icon, a correct identifier and the version, so
# Finder/Dock/About all show rproxy instead of a generic executable.
# Bare Mach-O binaries cannot carry icons on macOS; only bundles can.

set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <binary> <version> <output.app>" >&2
  exit 2
fi

BINARY=$1
VERSION=$2
APP=$3

[ -f "$BINARY" ] || { echo "error: binary not found: $BINARY" >&2; exit 1; }

ROOT=$(cd "$(dirname "$0")/.." && pwd)
ICON="$ROOT/assets/logo/rproxy.icns"
[ -f "$ICON" ] || { echo "error: icon not found: $ICON" >&2; exit 1; }

# CFBundleShortVersionString must be a dotted numeric version.
SHORT_VERSION=$(printf '%s' "$VERSION" | sed -E 's/^v//' \
  | grep -Eo '^[0-9]+\.[0-9]+\.[0-9]+' || true)
[ -n "$SHORT_VERSION" ] || SHORT_VERSION="0.0.0"

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

install -m 0755 "$BINARY" "$APP/Contents/MacOS/rproxy"
install -m 0644 "$ICON" "$APP/Contents/Resources/rproxy.icns"
printf 'APPL????' > "$APP/Contents/PkgInfo"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>rproxy</string>
	<key>CFBundleDisplayName</key>
	<string>rproxy</string>
	<key>CFBundleIdentifier</key>
	<string>io.github.schovest.rproxy</string>
	<key>CFBundleExecutable</key>
	<string>rproxy</string>
	<key>CFBundleIconFile</key>
	<string>rproxy</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleShortVersionString</key>
	<string>${SHORT_VERSION}</string>
	<key>CFBundleVersion</key>
	<string>${SHORT_VERSION}</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.developer-tools</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>MIT License</string>
</dict>
</plist>
PLIST

echo "  bundled $APP (version $SHORT_VERSION)"
