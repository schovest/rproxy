#!/usr/bin/env python3
"""Pack PNG renders into a Windows .ico.

Usage: make-ico.py <out.ico> <png-dir>

<png-dir> must contain rproxy-{16,24,32,48,64,128,256}.png. Sizes below 128
are stored as 32-bit BMP (widest shell compatibility), 128 and 256 as PNG
(Vista+ PNG icon entries). Typical output is well under 100 KB, instead of
the ~370 KB ImageMagick writes when it stores every frame uncompressed.

Raw BGRA for the BMP frames is produced by ImageMagick before this script is
called, keeping this file stdlib-only.
"""

import os
import struct
import sys

SIZES = [16, 24, 32, 48, 64, 128, 256]
PNG_ENTRY_MIN = 128
PNG_MAGIC = b"\x89PNG\r\n\x1a\n"


def bmp_frame(bgra: bytes, size: int) -> bytes:
    """Build a 32-bit ICO BMP frame (bottom-up XOR + 1bpp AND mask)."""
    xor = bytearray(size * size * 4)
    stride = size * 4
    for y in range(size):
        src = (size - 1 - y) * stride
        dst = y * stride
        xor[dst : dst + stride] = bgra[src : src + stride]

    # 1bpp AND mask: 1 = transparent. Modern Windows uses the alpha channel,
    # but a correct mask keeps legacy icon readers from painting the corners.
    mask_row = ((size + 31) // 32) * 4
    and_mask = bytearray(mask_row * size)
    for y in range(size):
        row = y * mask_row
        for x in range(size):
            if bgra[(y * size + x) * 4 + 3] == 0:
                and_mask[row + x // 8] |= 0x80 >> (x % 8)
    and_mask = bytes(and_mask)

    header = struct.pack(
        "<IiiHHIIiiII",
        40,            # biSize
        size,          # biWidth
        size * 2,      # biHeight (XOR + AND)
        1,             # biPlanes
        32,            # biBitCount
        0,             # biCompression (BI_RGB)
        len(xor),      # biSizeImage: the XOR bitmap only; the AND mask follows
        0, 0, 0, 0,    # px/m, colors
    )
    return header + bytes(xor) + and_mask


def load_png(path: str) -> bytes:
    with open(path, "rb") as fh:
        data = fh.read()
    if not data.startswith(PNG_MAGIC):
        raise SystemExit(f"error: {path} is not a PNG")
    return data


def main() -> None:
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    out_path, png_dir = sys.argv[1:]

    frames = []
    for size in SIZES:
        if size >= PNG_ENTRY_MIN:
            frames.append((size, load_png(os.path.join(png_dir, f"rproxy-{size}.png"))))
        else:
            raw_path = os.path.join(png_dir, f".ico-{size}.bgra")
            with open(raw_path, "rb") as fh:
                bgra = fh.read()
            if len(bgra) != size * size * 4:
                raise SystemExit(f"error: {raw_path}: expected {size*size*4} bytes, got {len(bgra)}")
            frames.append((size, bmp_frame(bgra, size)))

    offset = 6 + 16 * len(frames)
    directory = bytearray()
    payload = bytearray()
    for size, data in frames:
        directory += struct.pack(
            "<BBBBHHII",
            0 if size >= 256 else size,
            0 if size >= 256 else size,
            0, 0, 1, 32, len(data), offset,
        )
        payload += data
        offset += len(data)

    with open(out_path, "wb") as fh:
        fh.write(struct.pack("<HHH", 0, 1, len(frames)))
        fh.write(directory)
        fh.write(payload)

    print(f"    {out_path}: {len(frames)} sizes, {6 + len(directory) + len(payload)} bytes")


if __name__ == "__main__":
    main()
