"""Minimal X11 helpers shared by screenshot.py and drive.py.

Deliberately dependency-free: ctypes against libX11/libXtst, which are already
present anywhere an X server is. Installing imagemagick/xdotool needs sudo,
which an agent or a CI job often does not have.
"""

import ctypes
import ctypes.util

ZPIXMAP = 2
ALL_PLANES = 0xFFFFFFFFFFFFFFFF
REVERT_TO_PARENT = 1


class XImage(ctypes.Structure):
    """Layout of XImage from Xlib.h. ctypes inserts the pointer padding for us."""

    _fields_ = [
        ("width", ctypes.c_int),
        ("height", ctypes.c_int),
        ("xoffset", ctypes.c_int),
        ("format", ctypes.c_int),
        ("data", ctypes.c_void_p),
        ("byte_order", ctypes.c_int),
        ("bitmap_unit", ctypes.c_int),
        ("bitmap_bit_order", ctypes.c_int),
        ("bitmap_pad", ctypes.c_int),
        ("depth", ctypes.c_int),
        ("bytes_per_line", ctypes.c_int),
        ("bits_per_pixel", ctypes.c_int),
        ("red_mask", ctypes.c_ulong),
        ("green_mask", ctypes.c_ulong),
        ("blue_mask", ctypes.c_ulong),
    ]


def load_x11():
    """Return libX11 with the argtypes/restypes we rely on already declared."""
    path = ctypes.util.find_library("X11")
    if not path:
        raise RuntimeError("libX11 not found")
    x = ctypes.CDLL(path)

    x.XOpenDisplay.restype = ctypes.c_void_p
    x.XOpenDisplay.argtypes = [ctypes.c_char_p]
    x.XDefaultRootWindow.restype = ctypes.c_ulong
    x.XDefaultRootWindow.argtypes = [ctypes.c_void_p]
    x.XGetImage.restype = ctypes.POINTER(XImage)
    x.XGetImage.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int, ctypes.c_int,
        ctypes.c_uint, ctypes.c_uint, ctypes.c_ulong, ctypes.c_int,
    ]
    x.XFetchName.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.POINTER(ctypes.c_char_p),
    ]
    x.XQueryTree.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong,
        ctypes.POINTER(ctypes.c_ulong), ctypes.POINTER(ctypes.c_ulong),
        ctypes.POINTER(ctypes.POINTER(ctypes.c_ulong)), ctypes.POINTER(ctypes.c_uint),
    ]
    x.XGetGeometry.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.POINTER(ctypes.c_ulong),
        ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_int),
        ctypes.POINTER(ctypes.c_uint), ctypes.POINTER(ctypes.c_uint),
        ctypes.POINTER(ctypes.c_uint), ctypes.POINTER(ctypes.c_uint),
    ]
    x.XTranslateCoordinates.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.c_ulong, ctypes.c_int, ctypes.c_int,
        ctypes.POINTER(ctypes.c_int), ctypes.POINTER(ctypes.c_int),
        ctypes.POINTER(ctypes.c_ulong),
    ]
    x.XStringToKeysym.restype = ctypes.c_ulong
    x.XStringToKeysym.argtypes = [ctypes.c_char_p]
    x.XKeysymToKeycode.restype = ctypes.c_ubyte
    x.XKeysymToKeycode.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
    x.XRaiseWindow.argtypes = [ctypes.c_void_p, ctypes.c_ulong]
    x.XSetInputFocus.argtypes = [
        ctypes.c_void_p, ctypes.c_ulong, ctypes.c_int, ctypes.c_ulong,
    ]
    x.XFlush.argtypes = [ctypes.c_void_p]
    return x


def load_xtest():
    """Return libXtst for synthetic input, with argtypes declared."""
    path = ctypes.util.find_library("Xtst")
    if not path:
        raise RuntimeError("libXtst not found (XTest extension unavailable)")
    t = ctypes.CDLL(path)
    t.XTestFakeMotionEvent.argtypes = [
        ctypes.c_void_p, ctypes.c_int, ctypes.c_int, ctypes.c_int, ctypes.c_ulong,
    ]
    t.XTestFakeButtonEvent.argtypes = [
        ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_ulong,
    ]
    t.XTestFakeKeyEvent.argtypes = [
        ctypes.c_void_p, ctypes.c_uint, ctypes.c_int, ctypes.c_ulong,
    ]
    return t


def open_display(x):
    dpy = x.XOpenDisplay(None)
    if not dpy:
        raise RuntimeError("cannot open DISPLAY (is one set, and is it reachable?)")
    return dpy


def geometry(x, dpy, win):
    """(width, height) of a drawable, or None if the query fails."""
    root = ctypes.c_ulong()
    px, py = ctypes.c_int(), ctypes.c_int()
    w, h = ctypes.c_uint(), ctypes.c_uint()
    bw, depth = ctypes.c_uint(), ctypes.c_uint()
    ok = x.XGetGeometry(
        dpy, win, ctypes.byref(root), ctypes.byref(px), ctypes.byref(py),
        ctypes.byref(w), ctypes.byref(h), ctypes.byref(bw), ctypes.byref(depth),
    )
    return (int(w.value), int(h.value)) if ok else None


def list_windows(x, dpy, root=None):
    """Every named window in the tree as (id, name, (width, height) | None)."""
    if root is None:
        root = x.XDefaultRootWindow(dpy)
    found = []

    def walk(win):
        namep = ctypes.c_char_p()
        if x.XFetchName(dpy, win, ctypes.byref(namep)) and namep.value:
            found.append(
                (win, namep.value.decode("utf-8", "replace"), geometry(x, dpy, win))
            )
        r, parent = ctypes.c_ulong(), ctypes.c_ulong()
        kids, n = ctypes.POINTER(ctypes.c_ulong)(), ctypes.c_uint()
        if x.XQueryTree(
            dpy, win, ctypes.byref(r), ctypes.byref(parent),
            ctypes.byref(kids), ctypes.byref(n),
        ) and n.value:
            for i in range(n.value):
                walk(kids[i])

    walk(root)
    return found


def find_window(x, dpy, match, min_width=200):
    """Largest window whose title contains `match` (case-insensitive).

    min_width filters out tiny helper windows that share the app's name — Wails
    apps, for example, expose a 10x10 window alongside the real one.
    """
    cands = [
        t for t in list_windows(x, dpy)
        if match.lower() in t[1].lower() and t[2] and t[2][0] >= min_width
    ]
    if not cands:
        raise SystemExit(f"no window matching {match!r}")
    win, name, (w, h) = max(cands, key=lambda t: t[2][0] * t[2][1])
    return win, name, w, h
