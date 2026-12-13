//go:build js

package main

import (
	"encoding/json"
	"syscall/js"
	"time"

	"fyne.io/fyne/v2"
)

var current *App

// exposeDebug lets the page read the layout, so a browser can compare it with KeeWeb.
func exposeDebug(a *App) {
	current = a
	// keewebOpenWebDAV(url, user, password, masterPassword) does what More, WebDAV and the password field do, for scripted checks.
	js.Global().Set("keewebOpenWebDAV", js.FuncOf(func(_ js.Value, args []js.Value) any {
		w := WebDAV{URL: args[0].String(), User: args[1].String(), Password: args[2].String()}
		master := args[3].String()
		go func() {
			data, rev, err := w.Load()
			var v *Vault
			if err == nil {
				v, err = OpenVault(w.nameOf(), "", data, master, nil)
			}
			fyne.Do(func() {
				if err != nil {
					current.showError("Error opening file", err)
					return
				}
				v.Remote, v.Rev = &w, rev
				current.addVault(v)
			})
		}()
		return nil
	}))
	js.Global().Set("keewebLayout", js.FuncOf(func(js.Value, []js.Value) any {
		b, _ := json.Marshal(layoutReport(current))
		return string(b)
	}))
}

// A WebAssembly program sees UTC. Use the offset of the browser so that dates read like they do in KeeWeb.
func init() {
	offset := js.Global().Get("Date").New().Call("getTimezoneOffset").Int()
	time.Local = time.FixedZone("browser", -offset*60)
}

// reloadPage reloads the browser tab, for Settings, Advanced, Reload the app.
func reloadPage() { js.Global().Get("location").Call("reload") }

// capsLockOn tells whether the last key event of the page had Caps Lock on.
func capsLockOn() bool { return js.Global().Get("keewebCaps").Truthy() }
