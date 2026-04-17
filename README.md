# Nepsis

Nepsis is a desktop control panel for locking down an Android phone. It installs a silent Device Owner app (SoberAdmin) that enforces restrictions — hiding or removing apps, blocking app stores — without any cloud account, server, or persistent connection. All communication happens over USB via ADB.

## For users

Full usage documentation is built into the app. After launching Nepsis, open the **Docs** tab in the sidebar for guides on setup, app management, contacts backup, and troubleshooting.

## Project structure

```
sober/
├── android/          # SoberAdmin APK (Kotlin, Device Owner enforcement)
├── desktop/          # Nepsis desktop app (Go + Wails + Svelte)
│   ├── app.go        # Wails-bound methods (backend logic)
│   ├── adb/          # ADB command layer
│   ├── config/       # Persistent config (~/.config/sober/config.json)
│   ├── assets/       # Bundled ADB binaries + sober-admin.apk
│   └── frontend/     # Svelte UI
│       └── src/docs/ # In-app documentation (Markdown)
└── docs/             # Design specs and implementation plans
```

## Building from source

### Prerequisites

| Tool | Version |
|---|---|
| Go | 1.23+ |
| Wails CLI | v2.11+ |
| Node.js + npm | any recent LTS |
| Java | 11+ |
| Android SDK | API 34 (compileSdk) |

Install the Wails CLI:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

The Android SDK will auto-create `~/.android/debug.keystore` on first build. If it doesn't exist, create it:

```bash
keytool -genkey -v -keystore ~/.android/debug.keystore \
  -alias androiddebugkey -keyalg RSA -keysize 2048 \
  -validity 10000 -storepass android -keypass android \
  -dname "CN=Android Debug,O=Android,C=US"
```

### 1. Build the Android APK

```bash
cd android
./gradlew assembleRelease
```

Output: `android/app/build/outputs/apk/release/app-release.apk`

Copy it into the desktop assets so it gets embedded in the Go binary:

```bash
cp android/app/build/outputs/apk/release/app-release.apk desktop/assets/sober-admin.apk
```

If you bumped `versionCode` in `android/app/build.gradle`, also update `BundledAdminVersion` in `desktop/embed.go` to match.

### 2. Run the desktop app (dev mode)

```bash
cd desktop
wails dev
```

This starts the Go backend and a Vite dev server with hot reload. The app opens automatically. You can also connect a browser to `http://localhost:34115` for DevTools access.

### 3. Build the desktop app for distribution

```bash
cd desktop
wails build
```

Produces a single binary under `desktop/build/bin/`. The binary includes the Svelte frontend, ADB binaries for all platforms, and the SoberAdmin APK — no external dependencies required to run.

## Architecture notes

- **ADB over USB only** — no network, no cloud, no accounts. The phone must have USB debugging enabled.
- **Device Owner** — SoberAdmin is installed as Android Device Owner, which prevents the user from uninstalling it from the phone.
- **Embedded assets** — ADB binaries (Linux/macOS/Windows) and the APK are embedded in the Go binary via `go:embed` (`desktop/embed.go`). The correct platform binary is extracted to a temp dir at runtime.
- **Phone as source of truth** — no local database. App state is queried fresh from the device on each connection.
- **Signing** — release builds use the Android debug keystore. This is intentional: `debuggable true` is required for `adb run-as` access, which the contacts backup mechanism depends on.

## Running tests

Android unit tests (Robolectric):

```bash
cd android
./gradlew test
```

Go unit tests:

```bash
cd desktop
go test ./...
```
