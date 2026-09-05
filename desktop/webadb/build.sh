#!/usr/bin/env bash
# Builds the browser device layer: Go -> WASM, plus Go's wasm_exec.js loader.
#
# Run from desktop/webadb/. Output lands in web/public/, which Vite serves at the root.
set -euo pipefail

cd "$(dirname "$0")"

mkdir -p web/public

echo "==> building main.wasm"
GOOS=js GOARCH=wasm go build -trimpath -o web/public/main.wasm .

# wasm_exec.js must come from the same Go release that produced the module — the
# host/guest ABI changes between versions and a mismatch fails at instantiation.
GOROOT="$(go env GOROOT)"
if [ -f "$GOROOT/lib/wasm/wasm_exec.js" ]; then
	cp "$GOROOT/lib/wasm/wasm_exec.js" web/public/wasm_exec.js
elif [ -f "$GOROOT/misc/wasm/wasm_exec.js" ]; then
	cp "$GOROOT/misc/wasm/wasm_exec.js" web/public/wasm_exec.js
else
	echo "could not find wasm_exec.js under $GOROOT" >&2
	exit 1
fi

echo "==> $(du -h web/public/main.wasm | cut -f1) main.wasm"
echo "Now: cd web && npm install && npm run dev"
