//go:build !(js && wasm)

package main

import (
	"fmt"
	"os"
)

// This package only has a real implementation for GOOS=js GOARCH=wasm. Without this
// stub, `go build ./...` and `go vet ./...` fail on the whole repo with "build
// constraints exclude all Go files", because every other file here is tagged out.
func main() {
	fmt.Fprintln(os.Stderr, "webadb is the browser build; compile it with GOOS=js GOARCH=wasm (see build.sh)")
	os.Exit(1)
}
