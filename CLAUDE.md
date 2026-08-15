# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Nepsis is a desktop control panel (Go + Wails + Svelte) that locks down an Android phone by installing **SoberAdmin**, a Device Owner app. All communication is over USB via ADB — no network, cloud, accounts, or local database. Phone state is queried fresh on each connection; the phone is the source of truth.

## Two components

- `android/` — SoberAdmin APK (Kotlin). Installed as Device Owner so the user cannot uninstall it.
- `desktop/` — Nepsis app. Go backend (`app.go` holds Wails-bound methods), Svelte frontend in `frontend/`, ADB layer in `adb/`, persistent config in `config/`.

## How desktop controls the phone

The desktop never talks to Android APIs directly. It shells out to `adb` and sends `am broadcast` intents (actions like `com.sober.HIDE_APP`, `com.sober.APPLY_RESTRICTIONS`, `com.sober.EXPORT_CONTACTS`) to SoberAdmin's `CommandReceiver`, which invokes `DevicePolicyManager`. Adding a new device operation means: add the action + handler in the Android `CommandReceiver`/`PolicyManager`, then add the matching `am broadcast` call in `desktop/adb/commands.go`.

Caveat: `am broadcast` always prints `result=0` regardless of success, so results that need a return value are written to a file on the phone and pulled back via ADB (see contacts export/import).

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

CI (on PRs) also enforces formatting and blocks on it: `ktlintCheck` (Kotlin), `gofmt -l` (Go), `npx prettier --check .` (frontend). Run these before pushing.

## Versioning the embedded APK

When you change `versionCode` in `android/app/build.gradle` and re-embed the APK, bump `BundledAdminVersion` in `desktop/embed.go` to match. On connect, the desktop auto-updates the on-phone admin if its installed versionCode is lower.

## Signing

Release builds are signed with the Android debug keystore on purpose: `debuggable true` enables `adb run-as`, which the contacts backup depends on. The keystore auto-creates on first build; if missing, see README for the `keytool` command.

## Docs

In-app user documentation lives in `desktop/frontend/src/docs/` (Markdown, indexed by `index.json`), shown in the app's Docs tab. Design specs and implementation plans are in `docs/`.
