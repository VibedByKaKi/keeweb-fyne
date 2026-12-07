package main

import (
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func near(t *testing.T, name string, got, want, tol float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > float64(tol) {
		t.Errorf("%s is %.1f, KeeWeb has %.1f", name, got, want)
	}
}

// The numbers come from getBoundingClientRect of app.keeweb.info at 1280 by 800 with the demo open.
func TestDesktopLayoutMatchesKeeWeb(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	win.Resize(fyne.NewSize(1280, 800))
	a.openScreen.openDemo()
	a.selectEntry(a.list.entries[0])

	r := layoutReport(a)
	menu, list, det, foot := r["menu"].(rect), r["list"].(rect), r["details"].(rect), r["footer"].(rect)
	near(t, "menu x", menu.X, 0, 1)
	near(t, "menu width", menu.W, 180, 1)
	near(t, "list x", list.X, 181, 1)
	near(t, "list width", list.W, 300, 1)
	near(t, "details x", det.X, 482, 2)
	near(t, "details width", det.W, 798, 2)
	near(t, "footer top", foot.Y, 753, 2)
	near(t, "footer height", foot.H, 47, 1)
	near(t, "body height", list.H, 753, 1)
	near(t, "list item height", r["listItemHeight"].(float32), 48, 1.5)
	near(t, "menu item height", r["menuItemHeight"].(float32), 33, 3)
}

// KeeWeb switches to one pane at 620 px.
func TestMobileLayoutMatchesKeeWeb(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	win.Resize(fyne.NewSize(412, 915))
	a.openScreen.openDemo()

	r := layoutReport(a)
	list := r["list"].(rect)
	near(t, "list item height", r["listItemHeight"].(float32), 57, 1.5)
	near(t, "list width", list.W, 412, 1.5)
	near(t, "footer height", r["footer"].(rect).H, 55, 1)
	if a.det.root.Visible() || a.menu.root.Visible() {
		t.Error("only the list shows on a phone")
	}
	a.selectEntry(a.list.entries[0])
	det := layoutReport(a)["details"].(rect)
	near(t, "details width", det.W, 412, 1.5)
	if a.list.root.Visible() {
		t.Error("the list hides while the details show")
	}
	win.Resize(fyne.NewSize(621, 800))
	if !a.menu.root.Visible() || !a.list.root.Visible() || !a.det.root.Visible() {
		t.Error("three panes show above 620 px")
	}
}
