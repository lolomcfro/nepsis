#!/usr/bin/env python3
"""Screenshot an X11 window to a PNG. No dependencies, no sudo.

    python3 tools/screenshot.py --list
    python3 tools/screenshot.py Sober out.png

Captures the window's own surface rather than a screen region, so it does not
matter whether the window is occluded or where it sits on screen. Grabbing the
root window is deliberately not offered: under Xwayland (WSLg) there is no
composited root and XGetImage on it fails.
"""

import argparse
import ctypes
import os
import struct
import sys
import zlib

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from x11window import (  # noqa: E402
    ALL_PLANES, ZPIXMAP, find_window, list_windows, load_x11, open_display,
)


def encode_png(rgb: bytes, width: int, height: int) -> bytes:
    """Encode raw RGB into a PNG using only zlib."""
    raw = bytearray()
    stride = width * 3
    for y in range(height):
        raw.append(0)  # per-scanline filter: None
        raw += rgb[y * stride : (y + 1) * stride]

    def chunk(tag: bytes, data: bytes) -> bytes:
        return (
            struct.pack(">I", len(data))
            + tag
            + data
            + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
        )

    ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)  # 8-bit truecolour
    return (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(bytes(raw), 6))
        + chunk(b"IEND", b"")
    )


def capture(x, dpy, win, width, height) -> bytes:
    img_p = x.XGetImage(dpy, win, 0, 0, width, height, ALL_PLANES, ZPIXMAP)
    if not img_p:
        raise SystemExit("XGetImage failed (window unmapped, or no readable surface)")
    img = img_p.contents
    bpl, bpp = img.bytes_per_line, img.bits_per_pixel
    buf = ctypes.string_at(img.data, bpl * height)

    step = bpp // 8
    rgb = bytearray(width * height * 3)
    for row in range(height):
        base = row * bpl
        out = row * width * 3
        for col in range(width):
            px = base + col * step
            # 32bpp X11 on a little-endian host is BGRX.
            rgb[out] = buf[px + 2]
            rgb[out + 1] = buf[px + 1]
            rgb[out + 2] = buf[px]
            out += 3
    return encode_png(bytes(rgb), width, height)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("window", nargs="?", help="substring of the window title")
    ap.add_argument("output", nargs="?", default="window.png", help="PNG path")
    ap.add_argument("--list", action="store_true", help="list windows and exit")
    args = ap.parse_args()

    x = load_x11()
    dpy = open_display(x)

    if args.list:
        for win, name, geo in list_windows(x, dpy):
            print(f"0x{win:x}  {geo}  {name!r}")
        return 0

    if not args.window:
        ap.error("a window title substring is required (or use --list)")

    win, name, width, height = find_window(x, dpy, args.window)
    with open(args.output, "wb") as fh:
        fh.write(capture(x, dpy, win, width, height))
    print(f"wrote {args.output} — {name!r} {width}x{height}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
