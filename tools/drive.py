#!/usr/bin/env python3
"""Drive an X11 window with synthetic input (XTest). No dependencies, no sudo.

    python3 tools/drive.py Sober click 350 349 type reddit.com key Return

Commands are applied in order, so one invocation can carry out a whole
interaction. Coordinates are window-relative — read them straight off a
screenshot taken with screenshot.py, which captures at the same scale.

    click X Y        left-click at window-relative coordinates
    type TEXT        type a string (ASCII; unmappable characters are skipped)
    key KEYSYM       press one named key, e.g. Return, BackSpace, Tab, Escape
    scroll up|down N wheel over the window centre
    sleep SECONDS    wait, e.g. for a re-render or a round trip to a device

Caveat worth knowing: a click that lands correctly can still look like it
missed, because focus is often invisible. Prefer asserting on a screenshot
after the fact rather than trusting that a click "must have" worked.
"""

import ctypes
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from x11window import (  # noqa: E402
    REVERT_TO_PARENT, find_window, load_x11, load_xtest, open_display,
)

# Characters needing Shift, mapped to their X keysym names.
SHIFTED = {
    "!": "exclam", "@": "at", "#": "numbersign", "$": "dollar", "%": "percent",
    "^": "asciicircum", "&": "ampersand", "*": "asterisk", "(": "parenleft",
    ")": "parenright", "_": "underscore", "+": "plus", "?": "question",
    ":": "colon", '"': "quotedbl", "<": "less", ">": "greater", "~": "asciitilde",
    "{": "braceleft", "}": "braceright", "|": "bar",
}
PLAIN = {
    ".": "period", "-": "minus", "/": "slash", " ": "space", ",": "comma",
    ";": "semicolon", "'": "apostrophe", "=": "equal", "[": "bracketleft",
    "]": "bracketright", "\\": "backslash", "`": "grave",
}


class Driver:
    def __init__(self, match):
        self.x = load_x11()
        self.xtst = load_xtest()
        self.dpy = open_display(self.x)
        self.root = self.x.XDefaultRootWindow(self.dpy)
        self.win, self.name, self.w, self.h = find_window(self.x, self.dpy, match)
        self.x.XRaiseWindow(self.dpy, self.win)
        self.x.XSetInputFocus(self.dpy, self.win, REVERT_TO_PARENT, 0)
        self.x.XFlush(self.dpy)
        time.sleep(0.4)  # let the WM settle before the first event

    def to_screen(self, rx, ry):
        ax, ay = ctypes.c_int(), ctypes.c_int()
        child = ctypes.c_ulong()
        self.x.XTranslateCoordinates(
            self.dpy, self.win, self.root, rx, ry,
            ctypes.byref(ax), ctypes.byref(ay), ctypes.byref(child),
        )
        return ax.value, ay.value

    def click(self, rx, ry):
        ax, ay = self.to_screen(rx, ry)
        self.xtst.XTestFakeMotionEvent(self.dpy, -1, ax, ay, 0)
        self.x.XFlush(self.dpy)
        time.sleep(0.15)
        self.xtst.XTestFakeButtonEvent(self.dpy, 1, 1, 0)
        self.xtst.XTestFakeButtonEvent(self.dpy, 1, 0, 0)
        self.x.XFlush(self.dpy)
        time.sleep(0.3)
        print(f"click ({rx},{ry}) -> screen ({ax},{ay})")

    def scroll(self, direction, count):
        button = 4 if direction == "up" else 5
        ax, ay = self.to_screen(self.w // 2, self.h // 2)
        self.xtst.XTestFakeMotionEvent(self.dpy, -1, ax, ay, 0)
        self.x.XFlush(self.dpy)
        time.sleep(0.1)
        for _ in range(count):
            self.xtst.XTestFakeButtonEvent(self.dpy, button, 1, 0)
            self.xtst.XTestFakeButtonEvent(self.dpy, button, 0, 0)
            self.x.XFlush(self.dpy)
            time.sleep(0.05)
        time.sleep(0.3)
        print(f"scroll {direction} x{count}")

    def key(self, name, shift=False):
        ks = self.x.XStringToKeysym(name.encode())
        if ks == 0:
            return False
        kc = self.x.XKeysymToKeycode(self.dpy, ks)
        if kc == 0:
            return False
        shift_kc = self.x.XKeysymToKeycode(
            self.dpy, self.x.XStringToKeysym(b"Shift_L")
        )
        if shift:
            self.xtst.XTestFakeKeyEvent(self.dpy, shift_kc, 1, 0)
        self.xtst.XTestFakeKeyEvent(self.dpy, kc, 1, 0)
        self.xtst.XTestFakeKeyEvent(self.dpy, kc, 0, 0)
        if shift:
            self.xtst.XTestFakeKeyEvent(self.dpy, shift_kc, 0, 0)
        self.x.XFlush(self.dpy)
        time.sleep(0.03)
        return True

    def type_text(self, text):
        for ch in text:
            if ch.isalpha() and ch.isascii():
                self.key(ch.lower(), shift=ch.isupper())
            elif ch.isdigit():
                self.key(ch)
            elif ch in SHIFTED:
                self.key(SHIFTED[ch], shift=True)
            elif ch in PLAIN:
                self.key(PLAIN[ch])
            else:
                print(f"  (skipped unmappable {ch!r})", file=sys.stderr)
        print(f"type {text!r}")


def main() -> int:
    argv = sys.argv[1:]
    if not argv:
        print(__doc__)
        return 2
    drv = Driver(argv[0])
    args, i = argv[1:], 0
    while i < len(args):
        cmd = args[i]
        if cmd == "click":
            drv.click(int(args[i + 1]), int(args[i + 2]))
            i += 3
        elif cmd == "type":
            drv.type_text(args[i + 1])
            i += 2
        elif cmd == "key":
            if not drv.key(args[i + 1]):
                print(f"unknown keysym {args[i + 1]!r}", file=sys.stderr)
                return 2
            print(f"key {args[i + 1]}")
            i += 2
        elif cmd == "scroll":
            drv.scroll(args[i + 1], int(args[i + 2]))
            i += 3
        elif cmd == "sleep":
            time.sleep(float(args[i + 1]))
            i += 2
        else:
            print(f"unknown command {cmd!r}", file=sys.stderr)
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
