package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// tipDelay is how long the pointer stays on a button before its tip shows, like the delay of a browser.
const tipDelay = 600 * time.Millisecond

// tipState shows a short text under a button while the pointer is over it, like the title of an element in KeeWeb.
type tipState struct {
	timer *time.Timer
	pop   *widget.PopUp
}

// arm starts the timer that shows text under o.
func (t *tipState) arm(o fyne.CanvasObject, text string) {
	if text == "" || fyne.CurrentDevice().IsMobile() {
		return
	}
	t.disarm()
	t.timer = time.AfterFunc(tipDelay, func() {
		fyne.Do(func() {
			c := fyne.CurrentApp().Driver().CanvasForObject(o)
			if c == nil || !o.Visible() {
				return
			}
			bg := canvas.NewRectangle(theme.Color(theme.ColorNameMenuBackground))
			bg.StrokeColor = theme.Color(theme.ColorNameSeparator)
			bg.StrokeWidth = 1
			bg.CornerRadius = 3
			label := newCLabel(text, theme.ColorNameForeground)
			label.Natural = true
			body := container.NewStack(bg, container.NewPadded(label))
			t.pop = widget.NewPopUp(body, c)
			size := body.MinSize()
			t.pop.Resize(size)
			pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
			x := fyne.Min(pos.X, c.Size().Width-size.Width-4)
			y := pos.Y + o.Size().Height + 4
			if y+size.Height > c.Size().Height {
				y = pos.Y - size.Height - 4
			}
			t.pop.ShowAtPosition(fyne.NewPos(fyne.Max(4, x), y))
		})
	})
}

// disarm cancels the timer and hides the tip.
func (t *tipState) disarm() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	if t.pop != nil {
		t.pop.Hide()
		t.pop = nil
	}
}
