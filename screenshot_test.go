package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// TestScreenshots renders the main screens offscreen so CI can publish them next to the KeeWeb originals.
// It only runs when SHOTS_DIR is set.
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("SHOTS_DIR")
	if dir == "" {
		t.Skip("SHOTS_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fa := test.NewApp()
	defer fa.Quit()
	for _, variant := range []struct {
		name string
		v    fyne.ThemeVariant
	}{{"dark", theme.VariantDark}, {"light", theme.VariantLight}} {
		fa.Settings().SetTheme(&variantTheme{Theme: theme.DefaultTheme(), variant: variant.v})
		for _, size := range []struct {
			name string
			w, h float32
		}{{"desktop", 1280, 800}, {"mobile", 412, 915}} {
			win := fa.NewWindow("KeeWeb")
			a := newApp(fa, win)
			win.SetPadded(false)
			win.SetContent(a.build())
			win.Resize(fyne.NewSize(size.w, size.h))
			save := func(step string) {
				img := win.Canvas().Capture()
				f, err := os.Create(filepath.Join(dir, size.name+"-"+variant.name+"-"+step+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, img); err != nil {
					t.Fatal(err)
				}
			}
			save("open")
			a.openScreen.openDemo()
			if len(a.list.entries) == 0 {
				t.Fatal("the demo list is empty")
			}
			save("list")
			a.selectEntry(a.list.entries[0])
			save("details")
			if size.name == "mobile" {
				a.showDetails = false
				a.showMenu = true
				a.main.Refresh()
				save("menu")
			}
			a.toggleSettings()
			save("settings")
			win.Close()
		}
	}
}
