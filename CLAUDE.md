# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Nepsis is a desktop control panel (Go + Wails + Svelte) that locks down an Android phone by installing **SoberAdmin**, a Device Owner app. All communication is over USB via ADB — no network, cloud, accounts, or local database. Phone state is queried fresh on each connection; the phone is the source of truth.

## Two components

- `android/` — SoberAdmin APK (Kotlin). Installed as Device Owner so the user cannot uninstall it.
- `desktop/` — Nepsis app. Go backend (`app.go` holds Wails-bound methods), Svelte frontend in `frontend/`, ADB layer in `adb/`, persistent config in `config/`.

## How desktop controls the phone

The desktop never talks to Android APIs directly. It shells out to `adb` and sends `am broadcast` intents (actions like `com.sober.HIDE_APP`, `com.sober.APPLY_RESTRICTIONS`, `com.sober.LIST_APPS`) to SoberAdmin's `CommandReceiver`, which invokes `DevicePolicyManager`. Adding a new device operation means: add the action + handler in the Android `CommandReceiver`/`PolicyManager`, then add the matching `am broadcast` call in `desktop/adb/commands.go`.

`CommandReceiver` is exported but requires `android.permission.INSTALL_PACKAGES`, which the adb shell user holds (`adb install` depends on it) and normal apps cannot get. Do not swap in a permission with the `development` protection flag, such as `DUMP`: `pm grant` can give those to any app, permanently. It runs as Device Owner, so without that guard any app on the phone could broadcast `CLEAR_RESTRICTIONS` or `CLEAR_DEVICE_OWNER` and undo the lockdown. Do not remove it; `CommandReceiverPermissionTest` fails the build if you do.

Caveat: `am broadcast` always prints `result=0` regardless of success, so results that need a return value are written to a file on the phone and pulled back via ADB (see `LIST_APPS` / `GET_BLOCKED_DOMAINS`).

That exchange file lives in the admin's **external** files directory (`/sdcard/Android/data/com.sober.admin/files`, `exchangeDir` in `adb/commands.go`, `exchangeFile()` in `CommandReceiver.kt`) — reachable by `adb shell` without `run-as`. It deliberately does **not** use the app's private cache dir: reading that needs `run-as`, `run-as` needs a debuggable build, and shipping a debuggable release exposed the app's storage and logcat to anyone with USB access. Do not reintroduce `run-as`; `TestReturnChannelNeverUsesRunAs` fails the build if you do.

## Everything ships in one binary

`desktop/embed.go` uses `go:embed` to bundle the Svelte frontend, per-platform ADB binaries (Linux/macOS/Windows), and `sober-admin.apk`. The right ADB binary is extracted to a temp dir at runtime. The final `wails build` output has no external runtime dependencies.

## Build & test

Build order matters: the APK must exist before the desktop build embeds it.

```bash
# 1. Android APK
cd android && ./gradlew assembleRelease
cp app/build/outputs/apk/release/app-release.apk ../desktop/assets/sober-admin.apk

# 2. Desktop dev (Go backend + Vite hot reload; DevTools at http://localhost:34115)
cd desktop && wails dev

# 3. Desktop distributable binary -> desktop/build/bin/
cd desktop && wails build
```

Tests:

```bash
cd android && ./gradlew test      # Robolectric
cd desktop && go test ./...
go test ./adb -run TestName       # single Go test
```

CI (on PRs) also enforces formatting and blocks on it: `ktlintCheck` (Kotlin), `gofmt -l` (Go), `npx prettier --check .` (frontend). Run these before pushing. It additionally checks the admin version — see below.

Testing `PolicyManager` against `DevicePolicyManager`: use plain JUnit with a Mockito-mocked DPM, not Robolectric. Robolectric 4.11 neither shadows `addUserRestriction` nor tolerates the framework class being mocked under its classloader, and fails with a bare `NoSuchMethodError` either way. Robolectric is still right for reading real framework state — see `PolicyManagerPrivateDnsTest` driving `Settings.Global` under `@Config(sdk = [28])`.

## Versioning the embedded APK — do not do this by hand

On connect, the desktop auto-updates the on-phone admin if the installed versionCode is lower than `BundledAdminVersion` in `desktop/embed.go`. Three things therefore have to agree: `versionCode` in `android/app/build.gradle`, `BundledAdminVersion`, and the embedded `desktop/assets/sober-admin.apk` itself.

**`.github/workflows/admin-version.yml` owns all three.** When a merge to `main` touches `android/app/src/**` or `build.gradle`, it bumps both numbers, rebuilds the APK, verifies the built APK really reports the new versionCode, and commits back to `main`.

So in a PR: change the Android code and leave the versions alone. CI **fails** any PR that edits `versionCode` or `BundledAdminVersion` — a bump in a PR lands on top of the automated one and skips a number, and it races every other open PR for the same value. It also fails if the two numbers ever disagree.

`versionName` is not automated. It is a human label; set it deliberately or not at all.

## Signing

Release builds are signed with the Android debug keystore. This is now purely historical — it used to pair with `debuggable true`, which enabled the `adb run-as` reads the return channel depended on. Release builds are no longer debuggable and nothing uses `run-as`, but the key stays put for the reason below.

**The key must be the same one every time.** The desktop updates the admin with `adb install -r`, and Android refuses a reinstall signed by a different key. Because SoberAdmin is Device Owner it cannot be uninstalled to recover, so a key change strands the phone until a factory reset.

CI and releases restore one shared key from the `ANDROID_DEBUG_KEYSTORE_B64` repo secret (base64 of `~/.android/debug.keystore`). `release.yml` and `admin-version.yml` refuse to run without it; PR CI falls back to a throwaway key with a warning, since fork PRs cannot read secrets and that APK is only a build check.

Locally the keystore auto-creates on first build if absent — which means **a locally generated key will not match the shared one**, and an APK you build cannot update a phone running a CI-built admin. If you hit `INSTALL_FAILED_UPDATE_INCOMPATIBLE`, that is why; use the same keystore the secret holds.

## Docs

In-app user documentation lives in `desktop/frontend/src/docs/` (Markdown, indexed by `index.json`), shown in the app's Docs tab. Design specs and implementation plans are in `docs/`.
