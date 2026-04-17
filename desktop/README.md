# desktop

Go + Wails + Svelte desktop app for Nepsis. See the [top-level README](../README.md) for prerequisites and full build instructions.

## Dev mode

```bash
wails dev
```

Starts the Go backend and a Vite dev server with hot reload. App opens automatically. Connect a browser to `http://localhost:34115` for DevTools access to Go methods.

## Build

```bash
wails build
```

Produces a single binary under `build/bin/` with the frontend, ADB binaries, and SoberAdmin APK embedded.

## Frontend

The Svelte source is in `frontend/src/`. In-app documentation lives in `frontend/src/docs/` as plain Markdown files.
