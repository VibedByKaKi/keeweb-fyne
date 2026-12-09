package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// walk calls fn on an object and everything inside it.
func walk(t *testing.T, o fyne.CanvasObject, fn func(fyne.CanvasObject)) {
	fn(o)
	switch v := o.(type) {
	case *fyne.Container:
		for _, c := range v.Objects {
			walk(t, c, fn)
		}
	case fyne.Widget:
		for _, c := range test.TempWidgetRenderer(t, v).Objects() {
			walk(t, c, fn)
		}
	}
}

type placed struct {
	pos  fyne.Position
	size fyne.Size
}

func snapshot(t *testing.T, root fyne.CanvasObject) map[fyne.CanvasObject]placed {
	out := map[fyne.CanvasObject]placed{}
	walk(t, root, func(o fyne.CanvasObject) {
		if o.Visible() {
			out[o] = placed{o.Position(), o.Size()}
		}
	})
	return out
}

// Clicking a field must not move or resize anything, like in KeeWeb where the field is a text input all along.
func TestClickingAFieldKeepsTheLayout(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	win.Resize(fyne.NewSize(1280, 800))
	a.openScreen.openDemo()
	a.selectEntry(a.list.entries[0])

	root := a.det.root
	before := snapshot(t, root)
	var rows []*tapRow
	walk(t, root, func(o fyne.CanvasObject) {
		if r, ok := o.(*tapRow); ok && r.OnTap != nil && r.Visible() {
			rows = append(rows, r)
		}
	})
	if len(rows) == 0 {
		t.Fatal("the details have no field to click")
	}
	moved := 0
	for _, r := range rows {
		test.Tap(r)
		after := snapshot(t, root)
		for o, p := range before {
			q, ok := after[o]
			if !ok {
				continue
			}
			if _, isEntry := o.(*blurEntry); isEntry {
				continue
			}
			if _, isRow := o.(*tapRow); isRow {
				continue
			}
			if _, isEdit := o.(*widget.Entry); isEdit {
				continue
			}
			if abs32(q.pos.Y-p.pos.Y) > 0.5 || abs32(q.size.Height-p.size.Height) > 0.5 {
				moved++
				t.Errorf("%T moved from %v %v to %v %v after a click", o, p.pos, p.size, q.pos, q.size)
			}
		}
		a.win.Canvas().Unfocus()
		before = snapshot(t, root)
		if moved > 5 {
			break
		}
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
