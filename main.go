package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

func main() {
	fa := app.NewWithID("dev.kaki.keeweb")
	fa.SetIcon(fyne.NewStaticResource("icon.png", iconPNG))
	applyTheme(fa, fa.Preferences().StringWithFallback("theme", "System"))

	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	a.installShortcuts()
	exposeDebug(a)
	startLinkOverlay(a)

	// The platform may report its dark or light variant after the first frame, so redraw then and on every change.
	redraw := func() {
		fyne.Do(func() {
			a.refreshAll()
			win.Content().Refresh()
		})
	}
	changes := make(chan fyne.Settings)
	fa.Settings().AddChangeListener(changes)
	go func() {
		for range changes {
			redraw()
		}
	}()
	time.AfterFunc(700*time.Millisecond, redraw)
	time.AfterFunc(2500*time.Millisecond, redraw)
	win.Resize(fyne.NewSize(1280, 800))
	win.SetMaster()
	win.ShowAndRun()
}
