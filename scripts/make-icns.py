#!/usr/bin/env python3
"""Assemble a macOS .icns container from PNG renders.

Usage: make-icns.py <master-1024.png> <png-dir> <output.icns>

<png-dir> must contain mac-{16,32,64,128,256,512}.png rendered from the
padded macOS tile. The 1024px entry is taken from <master-1024.png>.

Modern macOS accepts PNG payloads for every icon type, so no JPEG 2000 or
legacy RLE encoding is needed.
"""

import os
import struct
import sys

# ICNS OSType -> pixel size (includes the @2x retina variants).
ENTRIES = [
    (b"icp4", 16),
    (b"icp5", 32),
    (b"icp6", 64),
    (b"ic07", 128),
    (b"ic08", 256),
    (b"ic09", 512),
    (b"ic10", 1024),
    (b"ic11", 32),
    (b"ic12", 64),
    (b"ic13", 256),
    (b"ic14", 512),
]

PNG_MAGIC = b"\x89PNG\r\n\x1a\n"


def read_png(path: str) -> bytes:
    with open(path, "rb") as fh:
        data = fh.read()
    if not data.startswith(PNG_MAGIC):
        raise SystemExit(f"error: {path} is not a PNG")
    return data


def main() -> None:
    if len(sys.argv) != 4:
        raise SystemExit(__doc__)
    master_path, png_dir, out_path = sys.argv[1:]

    payloads = {}
    for size in (16, 32, 64, 128, 256, 512):
        payloads[size] = read_png(os.path.join(png_dir, f"mac-{size}.png"))
    payloads[1024] = read_png(master_path)

    chunks = []
    for ostype, size in ENTRIES:
        data = payloads[size]
        chunks.append(struct.pack(">4sI", ostype, 8 + len(data)) + data)

    body = b"".join(chunks)
    with open(out_path, "wb") as fh:
        fh.write(b"icns")
        fh.write(struct.pack(">I", 8 + len(body)))
        fh.write(body)

    print(f"    {out_path}: {len(ENTRIES)} entries, {8 + len(body)} bytes")


if __name__ == "__main__":
    main()
