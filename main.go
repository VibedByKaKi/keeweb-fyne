package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

func main() {
	fa := app.NewWithID("dev.kaki.keeweb")
	fa.SetIcon(fyne.NewStaticResource("icon.png", iconPNG))
	applyTheme(fa, fa.Preferences().StringWithFallback("theme", "System"))

	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetContent(a.build())
	a.installShortcuts()
	win.Resize(fyne.NewSize(1280, 800))
	win.SetMaster()
	win.ShowAndRun()
}
