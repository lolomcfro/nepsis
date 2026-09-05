//go:build js && wasm

// Command webadb is the browser build of Nepsis's device layer: the same adb.Commands
// the desktop app drives, compiled to WebAssembly and pointed at a WebUSB ADB client
// instead of a forked adb binary.
//
// It exists to answer one question — how much of adb/commands.go survives the move to
// a browser — so it exports the device API and nothing else. There is no UI here; the
// page in web/ is a harness, not a product.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"github.com/sober/desktop/adb"
)

func main() {
	runner, err := adb.NewJSRunner()
	if err != nil {
		// Surfacing this as a rejected export rather than a panic keeps the failure
		// legible in the page: every call reports the same setup problem.
		js.Global().Set("nepsisReady", js.ValueOf(false))
		js.Global().Set("nepsisError", js.ValueOf(err.Error()))
		select {}
	}

	c := adb.NewCommands(runner)
	api := js.Global().Get("Object").New()

	// Device identity and admin state.
	export(api, "listDevices", func([]js.Value) (any, error) {
		out, err := runner.Run("devices")
		if err != nil {
			return nil, err
		}
		return toJSON(adb.ParseDevices(out))
	})
	export(api, "deviceInfo", func([]js.Value) (any, error) {
		model, version := c.GetDeviceInfo()
		return toJSON(map[string]string{"model": model, "androidVersion": version})
	})
	export(api, "isDeviceOwnerInstalled", func([]js.Value) (any, error) {
		return c.IsDeviceOwnerInstalled(), nil
	})
	export(api, "installedAdminVersion", func([]js.Value) (any, error) {
		return c.GetInstalledAdminVersionCode()
	})
	export(api, "countGoogleAccounts", func([]js.Value) (any, error) {
		return c.CountGoogleAccounts()
	})
	export(api, "setDeviceOwner", func([]js.Value) (any, error) {
		return nil, c.SetDeviceOwner()
	})
	export(api, "clearDeviceOwner", func([]js.Value) (any, error) {
		return nil, c.ClearDeviceOwner()
	})

	// App control. These are the broadcasts that carry a --es extra.
	export(api, "listApps", func([]js.Value) (any, error) {
		apps, err := c.ListApps()
		if err != nil {
			return nil, err
		}
		return toJSON(apps)
	})
	export(api, "hideApp", func(a []js.Value) (any, error) { return nil, c.HideApp(str(a, 0)) })
	export(api, "showApp", func(a []js.Value) (any, error) { return nil, c.ShowApp(str(a, 0)) })
	export(api, "suspendApp", func(a []js.Value) (any, error) { return nil, c.SuspendApp(str(a, 0)) })
	export(api, "unsuspendApp", func(a []js.Value) (any, error) { return nil, c.UnsuspendApp(str(a, 0)) })
	export(api, "uninstallApp", func(a []js.Value) (any, error) { return nil, c.UninstallApp(str(a, 0)) })

	// Policy.
	export(api, "applyRestrictions", func([]js.Value) (any, error) { return nil, c.ApplyRestrictions() })
	export(api, "clearRestrictions", func([]js.Value) (any, error) { return nil, c.ClearRestrictions() })
	export(api, "allowInstalls", func([]js.Value) (any, error) { return nil, c.AllowInstalls() })
	export(api, "blockInstalls", func([]js.Value) (any, error) { return nil, c.BlockInstalls() })
	export(api, "getInstallsBlocked", func([]js.Value) (any, error) { return c.GetInstallsBlocked() })
	export(api, "getPrivateDnsBypassing", func([]js.Value) (any, error) { return c.GetPrivateDnsBypassing() })

	// GIF block and the domain list — the two paths that read a file back off the phone.
	export(api, "setGifBlock", func(a []js.Value) (any, error) { return nil, c.SetGifBlock(boolAt(a, 0)) })
	export(api, "getGifBlockEnabled", func([]js.Value) (any, error) { return c.GetGifBlockEnabled() })
	export(api, "getBlockedDomains", func([]js.Value) (any, error) {
		domains, err := c.GetBlockedDomains()
		if err != nil {
			return nil, err
		}
		return toJSON(domains)
	})
	export(api, "addBlockedDomain", func(a []js.Value) (any, error) { return nil, c.AddBlockedDomain(str(a, 0)) })
	export(api, "removeBlockedDomain", func(a []js.Value) (any, error) { return nil, c.RemoveBlockedDomain(str(a, 0)) })

	// Install. The argument is not a filesystem path — the browser has none. It is a
	// token the JS bridge minted for a Blob it holds (see registerBlob in adb-shim.js).
	// commands.go forwards the string to `adb install -r` without interpreting it, which
	// is the only reason this works unmodified.
	export(api, "installAPK", func(a []js.Value) (any, error) { return nil, c.InstallAPK(str(a, 0)) })

	js.Global().Set("nepsis", api)
	js.Global().Set("nepsisReady", js.ValueOf(true))

	// wasm_exec treats main returning as program exit, which would invalidate every
	// exported function. Park forever instead.
	select {}
}

// export installs fn on obj as a function returning a Promise.
func export(obj js.Value, name string, fn func(args []js.Value) (any, error)) {
	obj.Set(name, js.FuncOf(func(_ js.Value, args []js.Value) any {
		return promise(func() (any, error) { return fn(args) })
	}))
}

// promise runs work on a new goroutine and settles a JS promise with the result.
//
// The goroutine is not optional. JSRunner.Run blocks until JS settles a promise, and
// the microtask that settles it cannot run until the current JS stack unwinds. Doing
// the work inline — on the goroutine JS called into — would therefore deadlock on the
// first adb command.
func promise(work func() (any, error)) js.Value {
	executor := js.FuncOf(func(_ js.Value, pr []js.Value) any {
		resolve, reject := pr[0], pr[1]
		go func() {
			defer func() {
				if r := recover(); r != nil {
					reject.Invoke(jsError(fmt.Sprintf("panic in device call: %v", r)))
				}
			}()
			v, err := work()
			if err != nil {
				reject.Invoke(jsError(err.Error()))
				return
			}
			resolve.Invoke(js.ValueOf(v))
		}()
		return nil
	})
	p := js.Global().Get("Promise").New(executor)
	// The Promise constructor calls the executor synchronously, so it has already run
	// and will not be called again by the time New returns.
	executor.Release()
	return p
}

func jsError(msg string) js.Value {
	return js.Global().Get("Error").New(msg)
}

// toJSON serialises a Go value for the JS side. Structs like adb.App already carry the
// json tags the Svelte frontend expects, so going through JSON keeps the browser build
// and the Wails build handing the UI the identical shape.
func toJSON(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func str(args []js.Value, i int) string {
	if i >= len(args) {
		return ""
	}
	return args[i].String()
}

func boolAt(args []js.Value, i int) bool {
	if i >= len(args) {
		return false
	}
	return args[i].Bool()
}
