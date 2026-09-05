//go:build js && wasm

package adb

import (
	"errors"
	"fmt"
	"strings"
	"syscall/js"
)

// BridgeName is the global object the JavaScript side installs to service ADB calls.
// It must expose one method:
//
//	run(args: string[]) => Promise<{ output: string, exitCode: number }>
//
// where args is an adb argv with the binary name already stripped — exactly what
// Runner.Run receives on the desktop.
const BridgeName = "nepsisAdb"

// JSRunner implements Executor by handing an adb argv to a JavaScript bridge, which
// translates it into calls against a WebUSB ADB client (Tango) in the page.
//
// The point of this type is that it is the *only* thing the browser build has to
// supply. Commands takes an Executor, not a *Runner, so every one of its ~30 adb
// invocations reaches the phone through this one method with no change to
// commands.go — the argv strings it builds are the whole contract.
type JSRunner struct{}

// NewJSRunner returns a Runner backed by the page's ADB bridge. It fails if the
// bridge has not been installed yet, which is the browser equivalent of adb not
// being on PATH: a setup error worth reporting distinctly from "no phone attached".
func NewJSRunner() (*JSRunner, error) {
	if js.Global().Get(BridgeName).IsUndefined() {
		return nil, fmt.Errorf("ADB bridge %q not installed on the page", BridgeName)
	}
	return &JSRunner{}, nil
}

// Run executes an ADB command and returns its combined output.
//
// The contract deliberately mirrors Runner.Run rather than JavaScript convention:
// combined stdout+stderr, trimmed, and a non-zero exit turned into an error whose
// text carries the output. Callers in commands.go parse that output and, in a few
// places, treat any error as "false" — so drifting from this shape would change
// behaviour in code this prototype is trying to leave untouched.
func (r *JSRunner) Run(args ...string) (string, error) {
	bridge := js.Global().Get(BridgeName)
	if bridge.IsUndefined() {
		return "", fmt.Errorf("ADB bridge %q not installed on the page", BridgeName)
	}

	jsArgs := make([]any, len(args))
	for i, a := range args {
		jsArgs[i] = a
	}

	joined := strings.Join(args, " ")
	res, err := await(bridge.Call("run", js.ValueOf(jsArgs)))
	if err != nil {
		return "", fmt.Errorf("adb %s: %w", joined, err)
	}

	out := res.Get("output").String()
	// Devices without shell protocol v2 cannot report an exit status at all, and the
	// bridge reports 0 for them. Real adb behaves the same way against those devices,
	// so commands.go is already written not to depend on it.
	if code := res.Get("exitCode").Int(); code != 0 {
		return "", fmt.Errorf("adb %s: exit status %d\n%s", joined, code, out)
	}
	return strings.TrimSpace(out), nil
}

// await blocks the calling goroutine until a JavaScript promise settles.
//
// This is safe only because every exported entry point runs its work on a fresh
// goroutine (see the wasm main package). Blocking here on the goroutine that JS
// called into would deadlock: the JS stack could never unwind to run the
// microtask that settles the promise.
func await(promise js.Value) (js.Value, error) {
	type settled struct {
		value js.Value
		err   error
	}
	ch := make(chan settled, 1)

	onOK := js.FuncOf(func(_ js.Value, p []js.Value) any {
		var v js.Value
		if len(p) > 0 {
			v = p[0]
		}
		ch <- settled{value: v}
		return nil
	})
	onErr := js.FuncOf(func(_ js.Value, p []js.Value) any {
		msg := "unknown JavaScript error"
		if len(p) > 0 {
			msg = jsErrorText(p[0])
		}
		ch <- settled{err: errors.New(msg)}
		return nil
	})

	promise.Call("then", onOK, onErr)
	res := <-ch

	// Released after the receive, never from inside the handler: Release on a func
	// that is mid-invocation is undefined behaviour.
	onOK.Release()
	onErr.Release()

	return res.value, res.err
}

// jsErrorText pulls a readable message out of whatever a promise rejected with.
func jsErrorText(v js.Value) string {
	if v.IsUndefined() || v.IsNull() {
		return "unknown JavaScript error"
	}
	if msg := v.Get("message"); !msg.IsUndefined() && msg.String() != "" {
		return msg.String()
	}
	return v.String()
}
