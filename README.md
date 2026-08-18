# Nepsis

Nepsis is a desktop control panel for locking down an Android phone. It installs a silent Device Owner app (SoberAdmin) that enforces restrictions — hiding or removing apps, blocking app stores — without any cloud account, server, or persistent connection. All communication happens over USB via ADB.

## For users

Full usage documentation is built into the app. After launching Nepsis, open the **Docs** tab in the sidebar for guides on setup, app management, and troubleshooting.

## Screenshots

<!-- Uncomment each line once the matching file exists in docs/images/ (see docs/images/README.md for how to capture them). -->
<!-- ![Nepsis main window](docs/images/app-main.png) -->
<!-- ![Downloading from the Releases page](docs/images/releases-page.png) -->
<!-- ![Setup wizard with a phone connected](docs/images/setup-flow.png) -->

_Screenshots coming soon — see [`docs/images/README.md`](docs/images/README.md)._

## Download & install

Grab the build for your operating system from the [latest release](../../releases/latest). No separate ADB install or Android tooling is needed — everything is bundled inside the app.

> **Note:** Nepsis is not code-signed, so on first launch your OS will show a warning that it's from an unidentified developer. The steps below tell you how to get past it. This is expected and safe.

### Windows

1. Download `nepsis-windows-amd64-installer.exe` and run it.
2. If Windows SmartScreen shows a blue "Windows protected your PC" box, click **More info → Run anyway**.
3. Follow the installer. Nepsis is added to the Start Menu.

If your phone isn't detected, you may need the manufacturer's USB driver (search "*&lt;your phone brand&gt;* USB driver" or "Google USB Driver").

### macOS

1. Download `nepsis-macos-universal.zip` and double-click to unzip.
2. Drag **Nepsis.app** into your **Applications** folder.
3. The first time you open it, **right-click Nepsis.app → Open**, then confirm in the dialog. (On recent macOS, if there's no "Open" button, go to **System Settings → Privacy & Security** and click **Open Anyway**.)
4. If macOS says the app is "damaged and can't be opened," it's just the download quarantine. Open **Terminal** and run:
   ```bash
   xattr -cr /Applications/Nepsis.app
   ```
   Then open the app normally.

Works on both Intel and Apple Silicon Macs (macOS 11+).

### Linux

The build is an x86-64 binary that uses your system's GTK/WebKit libraries.

1. Download and extract `nepsis-linux-amd64.tar.gz`.
2. Install the runtime libraries if you don't have them (Debian/Ubuntu shown):
   ```bash
   sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0
   ```
3. Make it executable and run:
   ```bash
   chmod +x nepsis
   ./nepsis
   ```

If your phone connects but shows as unauthorized or with "no permissions," install the Android udev rules:

```bash
sudo apt install android-sdk-platform-tools-common
```

then unplug and replug the phone.

### First run (all platforms)

1. On the phone, enable **USB debugging** (Settings → About phone → tap *Build number* 7×, then Settings → Developer options → USB debugging).
2. Plug the phone into the computer with a **data** USB cable and tap **Allow** on the "trust this computer" prompt.
3. Open Nepsis — it detects the phone automatically and walks you through installing SoberAdmin. Open the in-app **Docs** tab for the full guide.

The phone must be running **Android 8.0 (Oreo) or newer**.

> **Before you start:** installing SoberAdmin as Device Owner requires a phone with **no Google accounts signed in**. On a phone that's already in use, Android often only allows this right after a **factory reset**. Nepsis does not back up or restore anything for you, and a factory reset erases everything on the phone — contacts, photos, messages, app data — so sync anything you want to keep to a cloud account first. Contacts held in a Google account come back on their own once you sign in again.

## Removing Nepsis and restoring the phone

Everything Nepsis does is reversible from the app — you do **not** need to factory-reset the phone to undo it. To return a phone to normal:

1. Connect the phone to the computer and open Nepsis (same as setup: USB debugging on, tap **Allow** on the phone).
2. In the **Setup** tab, click **Remove Accountability Mode**, type `RESET` to confirm, then click **Reset Everything**. This **un-hides every app**, **removes the app-install block**, **turns the Distraction Filter off**, and finally **removes SoberAdmin as Device Owner** — the phone is now unlocked. Everything but the last step needs Device Owner still in place, so if one of them fails the reset stops rather than continuing.
3. SoberAdmin is still installed as an ordinary app at this point. Uninstall it on the phone the normal way: **Settings → Apps → Nepsis → Uninstall** (this is only possible after step 2, because Device Owner apps can't be uninstalled).
4. Sign back into your Google account(s) under **Settings → Accounts**. Contacts and anything else that syncs will come back on their own.

If you used the Distraction Filter, it set **Private DNS** to _Automatic_ while it ran; the reset turns the filter off, which puts back the provider you had configured. It cannot restore Private DNS being switched **off** entirely (Android only lets an admin app choose _Automatic_ or a specific provider), and it cannot apply a provider the phone can't reach at that moment — so check the setting afterwards if you had chosen one deliberately. Once SoberAdmin is uninstalled you can set it again under **Settings → Network & internet → Private DNS**. If you never chose a provider yourself, _Automatic_ is the stock default and there is nothing to undo.

Otherwise the phone is as it was — minus anything a factory reset removed, if one was needed to install in the first place. Whatever was synced to your account returns with step 4.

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
- **Signing** — release builds use the Android debug keystore. That is historical, not required: it used to pair with `debuggable true` for `adb run-as` access. Release builds are no longer debuggable, but the key must stay the same one every time — SoberAdmin is Device Owner and cannot be uninstalled, and `adb install -r` refuses a key change.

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
