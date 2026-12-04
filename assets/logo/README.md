# rproxy logo

The mark is a custom lowercase **r** on an indigo-to-cyan app tile: a single
routed request moving forward. The tile gradient is drawn from the Web UI
accent (`#6366f1`), so the icon and the interface read as one product.

## Files

| File | Purpose |
|------|---------|
| `rproxy.svg` | **Source of truth.** 1024×1024 app tile. Edit this file, then regenerate. |
| `rproxy-mark.svg` | The glyph alone, on transparency (dark surfaces / custom lockups). |
| `rproxy-{16,24,32,48,64,128,256,512,1024}.png` | Raster app icons, full-bleed tile. |
| `rproxy.ico` | Windows icon: 16/24/32/48/64 BMP + 128/256 PNG entries. |
| `rproxy-macos-1024.png` | 824 px tile centered on a 1024 px canvas with a soft shadow. |
| `rproxy.icns` | macOS icon: 16–1024 px, including @2x variants. |

Brand palette:

| Token | Value | Use |
|-------|-------|-----|
| indigo-700 | `#4338ca` | tile gradient start |
| indigo-500 | `#6366f1` | tile mid / UI accent |
| cyan-400 | `#22d3ee` | tile gradient end |
| white | `#ffffff` | monogram, 18%→0 sheen, 12% hairline |

## Regenerate

```bash
make icons   # PNG + ICO + ICNS, syncs internal/brand and frontend/public
make winres  # Windows .syso (icon + VERSIONINFO), needs network + go-winres
```

`make icons` needs ImageMagick 7 (`magick`) and `python3`. The rendered assets
are committed, so a normal build never needs either. The release workflow reruns
`make winres` before building Windows binaries so the VERSIONINFO matches the
release tag; the committed `.syso` files are the local-build fallback.

## Usage rules

- Keep the tile intact; do not crop, rotate or recolor the gradient.
- Minimum icon size: 16 px; the ICO ships dedicated 16/24/32 px frames.
- Clear space: at least 25% of the icon width on every side.
- On dark surfaces use the tile or `rproxy-mark.svg` (white). On light surfaces
  use the tile; the 12% hairline keeps the rounded edge visible.
