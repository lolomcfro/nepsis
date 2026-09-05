# webadb — browser device layer (prototype)

Nepsis's Go device layer compiled to WebAssembly and pointed at a WebUSB ADB client
instead of a forked `adb` binary. It exists to answer one question:

> How much of `adb/commands.go` survives a move to the browser?

**Answer: all of it.** The prototype touches two existing files and adds five lines of
Go to them, both times a build tag. `commands.go`, `device.go`, and `app_manager.go` are
byte-for-byte identical to `main`.

This is not a product. There is no UI, no config persistence, and no setup flow — see
[What this does not cover](#what-this-does-not-cover).

## Why it works

`adb/commands.go:52` already declares the seam:

```go
type Executor interface {
    Run(args ...string) (string, error)
}
```

`Commands` holds an `Executor`, not a `*Runner`. Everything the package does — 35 call
sites in `commands.go` plus one in `device.go` — goes through that single method as an
adb argv. So the browser build needs exactly one new implementation of one method, and
the ~600 lines of command construction, output parsing, and return-channel polling
above it are untouched.

Across all 36 call sites the argv uses only **three verbs**:

| Verb                           | Sites | Browser implementation                                |
| ------------------------------ | ----: | ----------------------------------------------------- |
| `shell …`                      |    33 | `adb.subprocess.shellProtocol.spawnWaitText()`        |
| `install` / `install-multiple` |     2 | `PackageManager.installStream()` / an install session |
| `devices`                      |     1 | `AdbDaemonWebUsbDeviceManager.getDevices()`           |

`start-server` / `kill-server` have no browser equivalent and need none: there is no adb
server, because the page *is* the client. The whole server bring-up problem disappears.

## Layout

```
adb/runner_js.go          JSRunner — the one new Executor (js/wasm only)
webadb/main_wasm.go       exports the device API to JS as promise-returning functions
webadb/web/src/adb-shim.js  the shim: adb argv -> Tango calls
webadb/web/src/main.js    harness page wiring
webadb/test/bridge_test.mjs  drives the built WASM against a fake device, in Node
```

## Build and run

```bash
./build.sh                    # Go -> web/public/main.wasm, plus wasm_exec.js
cd web && npm install
npm run dev                   # Chromium only
```

Verify without hardware:

```bash
./build.sh && node test/bridge_test.mjs
```

That harness asserts the argv the Go side emits is exactly what real `adb` would have
received — including that `LIST_APPS` still reads the exchange file out of
`/sdcard/Android/data/com.sober.admin/files` and never through `run-as`. It caught one
real ordering mistake while being written, so it earns its keep.

## Findings

### What survives unmodified

- All of `adb/commands.go`, `device.go`, `app_manager.go` — including `ParseAppList`,
  `ParseDevices`, the `data="true"` broadcast-result regex, and the poll-for-file
  return channel with its timeouts.
- The Go test suite. `go test ./...` passes unchanged.
- The JSON shapes the Svelte frontend consumes, because `App` still marshals through
  its existing json tags.

### What had to change

1. **`adb/runner.go` gets `//go:build !js`** (+3 lines of comment, +1 tag). It uses
   `os/exec` and extracts an embedded binary; neither exists in a browser.
2. **`adb/runner_test.go` gets the same tag.** It tests the exec Runner. Without this,
   `GOOS=js GOARCH=wasm go vet ./...` fails — the build itself is fine.

That is the entire diff against tracked files.

### What does not survive — and it is not `commands.go`

**`app.go`'s APK provisioning.** `InstallAPK(path string)` takes a filesystem path, and
`app.go` produces one by writing the embedded APK to a temp file. A browser has no
filesystem. The shim works around it by treating the argument as an opaque token into a
Map of Blobs the page holds (`registerBlob`), and `commands.go` forwards the string to
`adb install -r` without ever interpreting it — which is the only reason the Go side
needs no change. But **the caller does**: whatever replaces `app.go` has to hand over
bytes, not a path.

**Everything else in `app.go`.** It is Wails-bound, uses `os.UserConfigDir()` for
config, and owns the setup flow. None of that is `commands.go`'s problem, but it is
real work — it is the layer a browser port would actually have to rewrite.

### Fidelity details worth knowing

- **Tango does not quote argv.** `AdbNoneProtocolSubprocessService` does
  `command.join(" ")` with no escaping. The shim applies `escapeArg` per argument
  itself. Every current call site would have worked without it; the first package name
  or blocked domain containing a shell metacharacter would not have.
- **Exit codes need shell protocol v2** (Android 7+). Below that, neither Tango nor real
  adb can report one, so the shim reports 0 and the Go side falls back to parsing
  output — which is what it already does for `am broadcast`.
- **`-r` is dropped on install.** Session-based installs replace by default and Tango
  exposes no `replaceExisting` option, so the flag is dropped rather than mismapped.
- **`installStream` returns void**, but `InstallAPK` checks adb's output for the literal
  string `"Success"`, so the shim synthesises it.
- **Tango's `noneProtocol` uses `exec:`, not `shell:`**, so output is not CRLF-mangled.
  That is a difference from real `adb shell`, and a favourable one for parsing.

## What this does not cover

- No UI. The Svelte frontend is not ported.
- No config persistence (`config/` still uses `os.UserConfigDir()`).
- No setup / Device Owner provisioning flow.
- **Never run against a real phone.** Every claim here is from the compiler, the Go test
  suite, and the Node harness against a fake device. WebUSB enumeration, the RSA auth
  handshake, and a real install are all unverified.

## Known blockers for productionising

1. **Chromium only.** Firefox and Safari have both declined WebUSB. No iOS.
2. **USB claim conflicts.** A running local adb server holds the interface and the page
   cannot claim it; the user must `adb kill-server` first. Linux needs udev rules,
   Windows needs the WinUSB/Google driver. This is the main support burden for every
   WebUSB ADB tool.
3. **Binary size.** 3.7 MB of WASM (uncompressed) for the device layer alone.
4. **Re-auth churn.** The ADB keypair lives in IndexedDB; clearing site data re-prompts
   "Allow USB debugging" on the phone.
5. **The privacy trade is not obviously favourable.** A page is re-delivered by a server
   on every load, so the origin can ship different code to one user silently. A signed
   binary is verified once. Legibility up, verifiability down.
