#!/usr/bin/env bash
# gen-icons.sh — render every raster icon from the master SVG.
#
# Requires: ImageMagick 7 (`magick`) and python3.
#
#   assets/logo/rproxy.svg           1024x1024 master (source of truth)
#   assets/logo/rproxy-mark.svg      glyph only, for wordmarks / dark surfaces
#
# Generated (all under assets/logo unless noted):
#   rproxy-{16,24,32,48,64,128,256,512,1024}.png   full-bleed app icons
#   rproxy.ico                                     Windows (7 sizes)
#   rproxy-macos-1024.png                          padded + shadowed tile
#   rproxy.icns                                    macOS (11 entries)
#   ../../internal/brand/icon.png                  256px PNG embedded in Go
#   ../../frontend/public/{favicon.svg,favicon.ico,logo.svg}
#
# The build does not need this script: all outputs are committed. Run it only
# after editing rproxy.svg or rproxy-mark.svg.

set -euo pipefail

cd "$(dirname "$0")/.."
ROOT=$(pwd)
OUT="$ROOT/assets/logo"
SRC="$OUT/rproxy.svg"

command -v magick >/dev/null 2>&1 || { echo "error: ImageMagick 7 (magick) is required" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "error: python3 is required" >&2; exit 1; }
[ -f "$SRC" ] || { echo "error: missing $SRC" >&2; exit 1; }

SIZES="16 24 32 48 64 128 256 512 1024"
ICO_SIZES="16 24 32 48 64 128 256"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

render() { # render <size> <output>
  magick -background none -density 192 "$SRC" -resize "${1}x${1}" \
    -depth 8 -strip "$2"
}

echo "==> PNG app icons"
for s in $SIZES; do
  render "$s" "$OUT/rproxy-$s.png"
  echo "    rproxy-$s.png"
done

echo "==> Windows .ico"
for s in $ICO_SIZES; do
  if [ "$s" -lt 128 ]; then
    mkdir -p "$TMP/ico"
    cp "$OUT/rproxy-$s.png" "$TMP/ico/rproxy-$s.png"
    magick "$OUT/rproxy-$s.png" -depth 8 -alpha on "bgra:$TMP/ico/.ico-$s.bgra"
  else
    mkdir -p "$TMP/ico"
    cp "$OUT/rproxy-$s.png" "$TMP/ico/rproxy-$s.png"
  fi
done
python3 "$ROOT/scripts/make-ico.py" "$OUT/rproxy.ico" "$TMP/ico"

echo "==> macOS padded tile"
# Inset the 1024 tile to 824px (the macOS grid) and add a soft drop shadow.
magick -background none -density 192 "$SRC" -resize 824x824 -depth 8 -strip "$TMP/tile.png"
magick "$TMP/tile.png" \
  \( +clone -background '#0f172a' -shadow 24x8+0+12 \) +swap \
  -background none -layers merge +repage \
  -gravity center -background none -extent 1024x1024 \
  -depth 8 -strip "$OUT/rproxy-macos-1024.png"
for s in 16 32 64 128 256 512; do
  magick "$OUT/rproxy-macos-1024.png" -resize "${s}x${s}" -depth 8 -strip "$TMP/mac-$s.png"
done

echo "==> macOS .icns"
python3 "$ROOT/scripts/make-icns.py" "$OUT/rproxy-macos-1024.png" "$TMP" "$OUT/rproxy.icns"
echo "    rproxy.icns"

echo "==> sync assets into the tree"
mkdir -p "$ROOT/internal/brand" "$ROOT/frontend/public"
cp "$OUT/rproxy-256.png" "$ROOT/internal/brand/icon.png"
cp "$SRC" "$ROOT/frontend/public/favicon.svg"
cp "$SRC" "$ROOT/frontend/public/logo.svg"
cp "$OUT/rproxy.ico" "$ROOT/frontend/public/favicon.ico"

echo "==> done"
for f in "$OUT"/rproxy-*.png; do
  identify "$f" | sed 's/^/    /'
done
