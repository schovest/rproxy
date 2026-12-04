// Package brand exposes the rproxy logo assets that are compiled into the
// binary.
//
// icon.png is a copy of assets/logo/rproxy-256.png. Regenerate both with
// scripts/gen-icons.sh after editing the master SVG.
package brand

import _ "embed"

// IconPNG is the 256x256 app icon handed to Wails for the native window,
// the taskbar/dock tile and the About dialog.
//
//go:embed icon.png
var IconPNG []byte
