package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// barEntry is the entry that has the edit bar. The bar is a popup, and the canvas sends typing to its focus, which is
// empty, so the app hands typed runes and keys on to this entry.
var barEntry *blurEntry

// showEditBar shows the cursor and selection buttons of a keyboard that has none, under the field that is being
// edited: Home, the arrows, End, Select all, Cut, Copy and Paste, and a Select toggle that extends the selection while
// the cursor moves. It is a popup, because a tap on a normal button would take the focus away from the field.
// Phones only. The returned function hides it.
func (a *App) showEditBar(e *blurEntry) func() {
	if !a.isMobile() && !fyne.CurrentDevice().IsMobile() {
		return func() {}
	}
	clip := a.fa.Clipboard()
	key := func(name fyne.KeyName) func() {
		return func() { e.TypedKey(&fyne.KeyEvent{Name: name}) }
	}
	shortcut := func(s fyne.Shortcut) func() {
		return func() { e.TypedShortcut(s) }
	}
	shifted := false
	var shiftBtn *iconButton
	shiftBtn = newIconButton(theme.ContentAddIcon(), func() {
		shifted = !shifted
		if shifted {
			e.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
		} else {
			e.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
		}
		shiftBtn.Selected = shifted
		shiftBtn.Refresh()
	})
	shiftBtn.SetIcon(theme.ViewFullScreenIcon())
	btn := func(res fyne.Resource, fn func()) *iconButton {
		b := newIconButton(res, fn)
		b.Pad = 6
		return b
	}
	bar := container.NewHBox(
		btn(theme.MediaSkipPreviousIcon(), key(fyne.KeyHome)),
		btn(theme.NavigateBackIcon(), key(fyne.KeyLeft)),
		btn(theme.NavigateNextIcon(), key(fyne.KeyRight)),
		btn(theme.MediaSkipNextIcon(), key(fyne.KeyEnd)),
		shiftBtn,
		btn(theme.GridIcon(), shortcut(&fyne.ShortcutSelectAll{})),
		btn(theme.ContentCutIcon(), shortcut(&fyne.ShortcutCut{Clipboard: clip})),
		btn(theme.ContentCopyIcon(), shortcut(&fyne.ShortcutCopy{Clipboard: clip})),
		btn(theme.ContentPasteIcon(), shortcut(&fyne.ShortcutPaste{Clipboard: clip})),
	)
	content := container.NewStack(canvas.NewRectangle(theme.Color(theme.ColorNameMenuBackground)), container.New(layout.NewCustomPaddedLayout(2, 2, 4, 4), bar))
	pop := widget.NewPopUp(content, a.win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(e)
	x := (a.win.Canvas().Size().Width - pop.MinSize().Width) / 2
	if x < 4 {
		x = 4
	}
	y := pos.Y + e.Size().Height + 2
	if h := a.win.Canvas().Size().Height; y+pop.MinSize().Height > h {
		y = pos.Y - pop.MinSize().Height - 2
	}
	pop.ShowAtPosition(fyne.NewPos(x, y))
	barEntry = e
	return func() {
		if barEntry == e {
			barEntry = nil
		}
		if shifted {
			e.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
		}
		pop.Hide()
	}
}
