package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// popupRow is one line of a dropdown: an icon, a text and an optional check mark.
type popupRow struct {
	Icon    fyne.CanvasObject
	Text    string
	Hint    string
	Checked bool
	Action  func()
}

// showDropdown shows rows under an anchor, in the style of the KeeWeb dropdown with a roomy line height. The
// dropdown stays until a row is chosen or the user taps outside of it.
func (a *App) showDropdown(anchor fyne.CanvasObject, rows []popupRow) {
	box := container.New(layout.NewCustomPaddedVBoxLayout(2))
	var pop *widget.PopUp
	for _, r := range rows {
		r := r
		icon := r.Icon
		if icon == nil {
			icon = canvas.NewRectangle(color.Transparent)
		}
		label := newCLabel(r.Text, theme.ColorNameForeground)
		label.Natural = true
		parts := []fyne.CanvasObject{sized(32, 24, container.NewCenter(icon)), label}
		if r.Hint != "" {
			hint := newCLabel(r.Hint, theme.ColorNamePlaceHolder)
			hint.Natural = true
			parts = append(parts, hint)
		}
		if r.Checked {
			parts = append(parts, widget.NewIcon(iconCheck))
		}
		row := newTapRow(container.New(&rowLayout{Gap: 10, Stretch: 1}, parts...), func() {
			pop.Hide()
			if r.Action != nil {
				r.Action()
			}
		})
		row.MinHeight = 44
		row.Pad = fyne.NewSize(12, 4)
		row.Selected = false
		box.Add(row)
	}
	content := container.NewStack(canvas.NewRectangle(theme.Color(theme.ColorNameMenuBackground)), container.New(layout.NewCustomPaddedLayout(6, 6, 6, 6), box))
	pop = widget.NewPopUp(content, a.win.Canvas())
	a.trackPopup(pop)
	min := content.MinSize()
	w := fyne.Max(240, min.Width)
	size := a.win.Canvas().Size()
	if w > size.Width-8 {
		w = size.Width - 8
	}
	pop.Resize(fyne.NewSize(w, min.Height))
	// Under the anchor, with the right edges aligned when it would run over the edge of the window.
	ap := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
	x := ap.X
	if x+w > size.Width-4 {
		x = ap.X + anchor.Size().Width - w
	}
	x = fyne.Max(4, fyne.Min(x, size.Width-w-4))
	y := ap.Y + anchor.Size().Height + 4
	if y+min.Height > size.Height-4 {
		y = fyne.Max(4, size.Height-min.Height-4)
	}
	pop.ShowAtPosition(fyne.NewPos(x, y))
}
