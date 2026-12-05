#!/usr/bin/env bash
# make-desktop-package.sh — assemble one per-arch desktop release archive.
#
# Usage: scripts/make-desktop-package.sh <os> <arch>
#   os:   windows | linux | darwin
#   arch: amd64 | arm64
#
# Inputs are read from build/ (produced by `make`):
#   windows  build/rproxy-desktop-windows-<arch>.exe + build/launch-windows-<arch>.exe
#   linux    build/rproxy-desktop-linux-<arch>       + build/launch-linux-<arch>
#   darwin   build/rproxy-darwin-<arch>.app          + build/launch-darwin-<arch>
#
# Outputs:
#   windows  build/rproxy-desktop-windows-<arch>.zip
#   linux    build/rproxy-desktop-linux-<arch>.tar.gz
#   darwin   build/rproxy-desktop-darwin-<arch>.zip
#
# Every archive has the same fixed layout at its root, so the bundled launcher
# never has to guess the desktop program's name:
#   windows  launch.exe + rproxy-desktop.exe
#   linux    launch     + rproxy-desktop
#   darwin   launch     + rproxy.app

set -euo pipefail

usage() {
	echo "usage: $0 <windows|linux|darwin> <amd64|arm64>" >&2
	exit 2
}

[ "$#" -eq 2 ] || usage
OS=$1
ARCH=$2

case "$OS" in
	windows | linux | darwin) ;;
	*) echo "error: unsupported os: $OS" >&2; usage ;;
esac
case "$ARCH" in
	amd64 | arm64) ;;
	*) echo "error: unsupported arch: $ARCH" >&2; usage ;;
esac

ROOT=$(cd "$(dirname "$0")/.." && pwd)
BUILD="$ROOT/build"
STAGE="$BUILD/.pkg-$OS-$ARCH"

case "$OS" in
	windows)
		DESKTOP="$BUILD/rproxy-desktop-windows-$ARCH.exe"
		LAUNCH="$BUILD/launch-windows-$ARCH.exe"
		OUT="$BUILD/rproxy-desktop-windows-$ARCH.zip"
		;;
	linux)
		DESKTOP="$BUILD/rproxy-desktop-linux-$ARCH"
		LAUNCH="$BUILD/launch-linux-$ARCH"
		OUT="$BUILD/rproxy-desktop-linux-$ARCH.tar.gz"
		;;
	darwin)
		DESKTOP="$BUILD/rproxy-darwin-$ARCH.app"
		LAUNCH="$BUILD/launch-darwin-$ARCH"
		OUT="$BUILD/rproxy-desktop-darwin-$ARCH.zip"
		;;
esac

for f in "$DESKTOP" "$LAUNCH"; do
	if [ ! -e "$f" ]; then
		echo "error: missing $f" >&2
		echo "       build it first (make <platform>-desktop <platform>-launcher)" >&2
		exit 1
	fi
done

rm -rf "$STAGE"
mkdir -p "$STAGE"
trap 'rm -rf "$STAGE"' EXIT
rm -f "$OUT"

case "$OS" in
	windows)
		command -v zip >/dev/null 2>&1 || { echo "error: zip is required to package Windows archives" >&2; exit 1; }
		install -m 0755 "$LAUNCH" "$STAGE/launch.exe"
		install -m 0755 "$DESKTOP" "$STAGE/rproxy-desktop.exe"
		(cd "$STAGE" && zip -q -X -9 "$OUT" launch.exe rproxy-desktop.exe)
		;;
	linux)
		install -m 0755 "$LAUNCH" "$STAGE/launch"
		install -m 0755 "$DESKTOP" "$STAGE/rproxy-desktop"
		tar -C "$STAGE" -czf "$OUT" launch rproxy-desktop
		;;
	darwin)
		command -v ditto >/dev/null 2>&1 || { echo "error: ditto is required to package macOS archives (run on macOS)" >&2; exit 1; }
		install -m 0755 "$LAUNCH" "$STAGE/launch"
		# ditto (not cp -R) keeps the bundle's permissions and metadata intact.
		ditto "$DESKTOP" "$STAGE/rproxy.app"
		# Strip resource fork/xattr/ACL sidecars: they would add a __MACOSX
		# directory and are not needed by the unsigned bundle.
		ditto -c -k --norsrc --noextattr --noacl "$STAGE" "$OUT"
		;;
esac

# Verify the archive root contains exactly the expected entries; a silent
# layout regression would break the launcher on users' machines.
case "$OS" in
	windows) EXPECTED=$'launch.exe\nrproxy-desktop.exe' ;;
	linux) EXPECTED=$'launch\nrproxy-desktop' ;;
	darwin) EXPECTED=$'launch\nrproxy.app' ;;
esac
case "$OS" in
	windows | darwin)
		command -v unzip >/dev/null 2>&1 || { echo "error: unzip is required to verify $OUT" >&2; exit 1; }
		# __MACOSX is where macOS zip tools put AppleDouble metadata; ignore it
		# (ditto is invoked with --norsrc/--noextattr so it should not appear).
		ACTUAL=$(unzip -Z1 "$OUT" | cut -d/ -f1 | grep -v '^__MACOSX$' | LC_ALL=C sort -u)
		;;
	linux)
		ACTUAL=$(tar -tzf "$OUT" | cut -d/ -f1 | LC_ALL=C sort -u)
		;;
esac

if [ "$ACTUAL" != "$(printf '%s\n' "$EXPECTED" | LC_ALL=C sort)" ]; then
	echo "error: unexpected archive layout in $OUT" >&2
	echo "  expected top-level entries: $(printf '%s\n' "$EXPECTED" | tr '\n' ' ')" >&2
	echo "  actual top-level entries:   $(printf '%s\n' "$ACTUAL" | tr '\n' ' ')" >&2
	exit 1
fi

SIZE=$(wc -c <"$OUT" | tr -d ' ')
echo "  packaged $OUT (${SIZE} bytes)"
printf '%s\n' "$ACTUAL" | sed 's/^/    /'
