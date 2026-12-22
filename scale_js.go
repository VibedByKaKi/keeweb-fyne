//go:build js

package main

import (
	"syscall/js"
	"time"

	"fyne.io/fyne/v2"
)

// watchScale makes the app follow the zoom of the browser. Zooming the page changes the pixel ratio of the screen but
// not the number of pixels of the canvas, so Fyne keeps drawing at the old scale while it reads the pointer at the new
// one, and clicks and the wheel land beside what the user points at. Applying the settings again makes Fyne work out the
// scale and lay out the window once more.
func (a *App) watchScale() {
	last := js.Global().Get("devicePixelRatio").Float()
	js.Global().Call("addEventListener", "resize", js.FuncOf(func(js.Value, []js.Value) any {
		js.Global().Get("console").Call("log", "kw: resize", js.Global().Get("devicePixelRatio").Float(), last)
		if now := js.Global().Get("devicePixelRatio").Float(); now != last {
			last = now
			// The driver reads the new ratio in its own resize handler, so this waits for that.
			time.AfterFunc(150*time.Millisecond, func() {
				fyne.Do(func() {
					s := a.fa.Settings()
					s.SetTheme(s.Theme())
					js.Global().Get("console").Call("log", "kw: settings applied")
				})
			})
		}
		return nil
	}))
}
