//go:build js

package main

import (
	"strconv"
	"syscall/js"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// linkBox is a link on the canvas: where it is and where it goes.
type linkBox struct {
	url        string
	x, y, w, h float32
}

// dragBox is the name of a field on the canvas, and what a drag of it carries.
type dragBox struct {
	text       func() string
	x, y, w, h float32
}

// collectLinks walks the visible objects of the window and returns the links in it, and the names of fields that can be
// dragged to a page of the browser, as KeeWeb lets you drag a field into a login form.
func collectLinks(o fyne.CanvasObject, out *[]linkBox, drags *[]dragBox) {
	if o == nil || !o.Visible() {
		return
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
	switch v := o.(type) {
	case *widget.Hyperlink:
		if v.URL != nil {
			*out = append(*out, linkBox{v.URL.String(), pos.X, pos.Y, v.Size().Width, v.Size().Height})
		}
	case *kwLink:
		if v.URL != "" {
			*out = append(*out, linkBox{v.URL, pos.X, pos.Y, v.Size().Width, v.Size().Height})
		}
	case *tapRow:
		if v.Link != nil {
			if u, w := v.Link(); u != "" {
				*out = append(*out, linkBox{u, pos.X, pos.Y, w, v.Size().Height})
			}
		}
		if v.DragText != nil && v.Size().Width > 0 {
			*drags = append(*drags, dragBox{v.DragText, pos.X, pos.Y, v.Size().Width, v.Size().Height})
		}
		collectLinks(v.content, out, drags)
	case *secondaryArea:
		collectLinks(v.content, out, drags)
	case *fyne.Container:
		for _, c := range v.Objects {
			collectLinks(c, out, drags)
		}
	case *container.Scroll:
		collectLinks(v.Content, out, drags)
	case *container.ThemeOverride:
		collectLinks(v.Content, out, drags)
	}
}

// startLinkOverlay puts a transparent <a> over every link of the canvas. The browser then treats it as a link:
// it shows the address on hover, offers its own menu on a right click and opens it with a middle click.
func startLinkOverlay(a *App) {
	doc := js.Global().Get("document")
	var anchors, grips []js.Value
	// grabbed is what the field that is dragged now gives, asked when the drag starts so that the page never holds it.
	var grabbed []func() string
	update := func() {
		var boxes []linkBox
		var drags []dragBox
		collectLinks(a.win.Content(), &boxes, &drags)
		grabbed = grabbed[:0]
		for _, d := range drags {
			grabbed = append(grabbed, d.text)
		}
		canvasEl := doc.Call("querySelector", "canvas")
		var offX, offY float64
		if canvasEl.Truthy() {
			r := canvasEl.Call("getBoundingClientRect")
			offX, offY = r.Get("left").Float(), r.Get("top").Float()
		}
		for len(anchors) < len(boxes) {
			el := doc.Call("createElement", "a")
			st := el.Get("style")
			st.Set("position", "fixed")
			st.Set("zIndex", "10")
			st.Set("cursor", "pointer")
			el.Set("target", "_blank")
			el.Set("rel", "noopener noreferrer")
			doc.Get("body").Call("appendChild", el)
			anchors = append(anchors, el)
		}
		for len(grips) < len(drags) {
			i := len(grips)
			el := doc.Call("createElement", "div")
			st := el.Get("style")
			st.Set("position", "fixed")
			st.Set("zIndex", "9")
			st.Set("cursor", "grab")
			el.Set("draggable", true)
			el.Call("setAttribute", "data-kwdrag", "1")
			el.Call("addEventListener", "dragstart", js.FuncOf(func(_ js.Value, args []js.Value) any {
				if i < len(grabbed) {
					if t := grabbed[i](); t != "" {
						args[0].Get("dataTransfer").Call("setData", "text/plain", t)
					}
				}
				return nil
			}))
			doc.Get("body").Call("appendChild", el)
			grips = append(grips, el)
		}
		for i, el := range grips {
			st := el.Get("style")
			if i >= len(drags) {
				st.Set("display", "none")
				continue
			}
			b := drags[i]
			st.Set("display", "block")
			st.Set("left", px(offX+float64(b.x)))
			st.Set("top", px(offY+float64(b.y)))
			st.Set("width", px(float64(b.w)))
			st.Set("height", px(float64(b.h)))
		}
		for i, el := range anchors {
			st := el.Get("style")
			if i >= len(boxes) {
				st.Set("display", "none")
				continue
			}
			b := boxes[i]
			el.Set("href", b.url)
			el.Set("title", b.url)
			st.Set("display", "block")
			st.Set("left", px(offX+float64(b.x)))
			st.Set("top", px(offY+float64(b.y)))
			st.Set("width", px(float64(b.w)))
			st.Set("height", px(float64(b.h)))
		}
	}
	go func() {
		for range time.Tick(300 * time.Millisecond) {
			fyne.Do(update)
		}
	}()
}

func px(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + "px" }
