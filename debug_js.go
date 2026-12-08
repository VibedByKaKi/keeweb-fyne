//go:build js

package main

import (
	"encoding/json"
	"syscall/js"
	"time"
)

var current *App

// exposeDebug lets the page read the layout, so a browser can compare it with KeeWeb.
func exposeDebug(a *App) {
	current = a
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
