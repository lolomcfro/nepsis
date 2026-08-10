# tools/

Scripts for verifying the desktop UI by actually looking at it and clicking it,
rather than trusting that it compiled.

They exist because "the frontend builds and the Go tests pass" says nothing
about whether a control renders where you think it does or responds to a click.
A layout bug that hid the whole Distraction Filter section whenever the app
search matched nothing survived every automated check in CI and was only caught
by taking a screenshot.

## Why these instead of xdotool / imagemagick / scrot

Installing those needs `sudo`, which an agent or a CI job frequently does not
have. These are pure `ctypes` against `libX11` and `libXtst`, which are already
on any machine with an X server, plus `zlib` from the standard library for PNG
encoding. No pip, no apt, no venv.

## Requirements

- A reachable X display (`DISPLAY` set). WSLg counts.
- `libX11` and, for `drive.py`, `libXtst` (XTest extension).
- Python 3.8+. No third-party packages.

## screenshot.py

```bash
python3 tools/screenshot.py --list             # enumerate named windows
python3 tools/screenshot.py Sober out.png      # capture by title substring
```

Captures the window's own surface, so occlusion and screen position are
irrelevant. It does not offer a full-screen grab on purpose: under Xwayland
(WSLg) there is no composited root window and `XGetImage` on it fails.

The Wails app publishes a tiny 10x10 window alongside the real one, so window
lookup picks the largest match rather than the first.

## drive.py

```bash
python3 tools/drive.py Sober click 350 349 type reddit.com key Return
python3 tools/drive.py Sober scroll up 25
```

Commands apply in order, so a single invocation can carry out a whole
interaction. Coordinates are window-relative and match `screenshot.py` output
1:1, so you can read them straight off a capture.

| command | effect |
| --- | --- |
| `click X Y` | left-click at window-relative coordinates |
| `type TEXT` | type a string (ASCII; unmappable characters are skipped) |
| `key KEYSYM` | one named key: `Return`, `BackSpace`, `Tab`, `Escape`, … |
| `scroll up\|down N` | wheel over the window centre |
| `sleep SECONDS` | wait for a re-render or a round trip to the phone |

## Working with them

**Screenshot after every step, and assert on the image.** A click that landed
correctly can look identical to one that missed, because focus is often
invisible — that is exactly how the missing `:focus` style on the block-a-site
input went unnoticed. Do not infer that an action worked; look.

**Beware of side effects that erase their own evidence.** Verifying a UI action
by checking for a file on the phone is unreliable when the code deletes that
file after reading it. Android's broadcast history
(`adb shell dumpsys activity broadcasts`) survives, so a before/after count of
a given action is a sound way to prove the UI reached the device.

**A page can scroll under you.** Keystrokes sent with nothing focused scroll the
webview, which silently changes every coordinate you measured. Re-screenshot
after anything that might have moved the viewport.
