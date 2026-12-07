//go:build js

package main

import (
	"encoding/json"
	"syscall/js"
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
