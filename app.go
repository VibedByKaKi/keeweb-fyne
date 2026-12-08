package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type lastFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	URL  string `json:"url,omitempty"`
	User string `json:"user,omitempty"`
}

// App holds the state shared by every view.
type App struct {
	fa  fyne.App
	win fyne.Window

	vaults []*Vault
	last   []lastFile

	filter   Filter
	query    string
	opts     SearchOptions
	sortBy   string
	selected *Entry

	showMenu    bool
	showDetails bool
	panel       string

	openScreen *openScreen
	menu       *menuView
	list       *listView
	det        *detailsView
	foot       *footerView
	settings   *settingsView

	main   *fyne.Container
	body   *fyne.Container
	toastP *widget.PopUp
	bg     *canvas.Rectangle

	shortcuts map[shortcutKey]func()
}

func newApp(fa fyne.App, win fyne.Window) *App {
	a := &App{fa: fa, win: win, opts: defaultSearch(), sortBy: "title"}
	if s := fa.Preferences().String("lastFiles"); s != "" {
		_ = json.Unmarshal([]byte(s), &a.last)
	}
	if s := fa.Preferences().String("sort"); s != "" {
		a.sortBy = s
	}
	return a
}

func (a *App) isMobile() bool { return a.win.Canvas().Size().Width <= mobileWidth }

func (a *App) hasVaults() bool { return len(a.vaults) > 0 }

func (a *App) build() fyne.CanvasObject {
	a.openScreen = newOpenScreen(a)
	a.menu = newMenuView(a)
	a.list = newListView(a)
	a.det = newDetailsView(a)
	a.foot = newFooterView(a)
	a.settings = newSettingsView(a)

	a.main = container.New(&paneLayout{a: a}, a.menu.root, widget.NewSeparator(), a.list.root, widget.NewSeparator(), a.det.root)
	a.body = container.NewStack(a.openScreen.root, a.main, a.settings.root)
	a.bg = canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	a.refreshAll()
	go func() {
		for range time.Tick(30 * time.Second) {
			fyne.Do(a.autoSync)
		}
	}()
	return container.NewStack(a.bg, container.New(footerLayout{}, a.body, a.foot.root))
}

// refreshAll redraws every view from the current state.
func (a *App) refreshAll() {
	// Some platforms report the dark or light variant after the first frame and leave the window background behind.
	a.bg.FillColor = theme.Color(theme.ColorNameBackground)
	a.bg.Refresh()
	a.foot.refresh()
	a.menu.refresh()
	a.list.refresh()
	a.det.show(a.selected)
	a.settings.refresh()
	a.updateScreens()
}

func (a *App) updateScreens() {
	switch {
	case a.panel == "settings":
		a.openScreen.root.Hide()
		a.main.Hide()
		a.settings.root.Show()
	case !a.hasVaults():
		a.openScreen.root.Show()
		a.main.Hide()
		a.settings.root.Hide()
	default:
		a.openScreen.root.Hide()
		a.main.Show()
		a.settings.root.Hide()
	}
	a.main.Refresh()
	a.body.Refresh()
}

func (a *App) toast(msg string) {
	if a.toastP != nil {
		a.toastP.Hide()
	}
	l := widget.NewLabel(msg)
	p := widget.NewPopUp(l, a.win.Canvas())
	cs := a.win.Canvas().Size()
	ms := p.MinSize()
	p.Move(fyne.NewPos((cs.Width-ms.Width)/2, cs.Height-footerHeight-ms.Height-12))
	p.Show()
	a.toastP = p
	time.AfterFunc(1500*time.Millisecond, func() {
		fyne.Do(func() {
			if a.toastP == p {
				p.Hide()
				a.toastP = nil
			}
		})
	})
}

func (a *App) copyText(text, what string) {
	if text == "" {
		return
	}
	a.fa.Clipboard().SetContent(text)
	a.toast(what + " copied")
	// KeeWeb clears the clipboard after a minute.
	if !a.fa.Preferences().BoolWithFallback("clearClipboard", true) {
		return
	}
	time.AfterFunc(time.Minute, func() {
		fyne.Do(func() {
			if a.fa.Clipboard().Content() == text {
				a.fa.Clipboard().SetContent("")
			}
		})
	})
}

func (a *App) showError(title string, err error) {
	dialog.ShowError(fmt.Errorf("%s: %w", title, err), a.win)
}

func (a *App) rememberFile(name, path string) {
	if path == "" {
		return
	}
	var out []lastFile
	out = append(out, lastFile{Name: name, Path: path})
	for _, f := range a.last {
		if f.Path != path && len(out) < 5 {
			out = append(out, f)
		}
	}
	a.last = out
	a.saveLast()
}

func (a *App) forgetFile(path, url string) {
	var out []lastFile
	for _, f := range a.last {
		if f.Path != path || f.URL != url {
			out = append(out, f)
		}
	}
	a.last = out
	a.saveLast()
}

func (a *App) saveLast() {
	b, _ := json.Marshal(a.last)
	a.fa.Preferences().SetString("lastFiles", string(b))
}

// addVault shows a freshly opened or created vault.
func (a *App) addVault(v *Vault) {
	a.vaults = append(a.vaults, v)
	a.panel = ""
	a.query = ""
	a.selected = nil
	a.showDetails = false
	a.filter = Filter{Kind: filterAll}
	if v.Created && len(a.vaults) == 1 {
		a.filter = Filter{Kind: filterGroup, Group: v.Root, Vault: v}
	}
	a.list.search.SetText("")
	a.refreshAll()
}

func (a *App) closeVault(v *Vault) {
	var rest []*Vault
	for _, x := range a.vaults {
		if x != v {
			rest = append(rest, x)
		}
	}
	a.vaults = rest
	if a.selected != nil && a.selected.Vault == v {
		a.selected = nil
	}
	if a.filter.Vault == v {
		a.filter = Filter{Kind: filterAll}
	}
	a.refreshAll()
}

// lock closes every vault, asking about unsaved changes first.
func (a *App) lock() {
	if !a.hasVaults() {
		return
	}
	var modified []*Vault
	for _, v := range a.vaults {
		if v.Modified && !v.Demo {
			modified = append(modified, v)
		}
	}
	closeAll := func() {
		a.vaults = nil
		a.selected = nil
		a.filter = Filter{Kind: filterAll}
		a.query = ""
		a.showDetails = false
		a.panel = ""
		a.openScreen.reset()
		a.refreshAll()
	}
	if len(modified) == 0 {
		closeAll()
		return
	}
	d := dialog.NewCustomConfirm("Close without saving?", "Close", "Cancel",
		widget.NewLabel("Your changes will be lost."), func(ok bool) {
			if ok {
				closeAll()
			}
		}, a.win)
	d.Show()
}

func canWritePath() bool {
	return runtime.GOOS != "android" && runtime.GOOS != "js" && runtime.GOOS != "ios"
}

// save writes the vault to its file, or asks for a place when it has none.
func (a *App) save(v *Vault, saveAs bool) {
	if v.Remote != nil && !saveAs {
		a.syncVault(v, func(err error) {
			if err != nil {
				a.showError("Error saving file", err)
				return
			}
			a.toast("Saved " + v.Name)
		})
		return
	}
	data, err := v.Encode()
	if err != nil {
		a.showError("Error saving file", err)
		return
	}
	if v.Path != "" && !saveAs && canWritePath() {
		if err := os.WriteFile(v.Path, data, 0o600); err != nil {
			a.showError("Error saving file", err)
			return
		}
		v.Modified = false
		a.foot.refresh()
		a.toast("Saved " + v.Name)
		return
	}
	name := strings.TrimSuffix(v.Name, ".kdbx") + ".kdbx"
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			a.showError("Error saving file", err)
			return
		}
		if w == nil {
			return
		}
		defer w.Close()
		if _, err := w.Write(data); err != nil {
			a.showError("Error saving file", err)
			return
		}
		if canWritePath() {
			v.Path = w.URI().Path()
			a.rememberFile(v.Name, v.Path)
		}
		v.Created = false
		v.Modified = false
		a.foot.refresh()
		a.toast("Saved " + v.Name)
	}, a.win)
	d.SetFileName(name)
	d.Show()
}

func readAll(r fyne.URIReadCloser) ([]byte, error) {
	defer r.Close()
	return io.ReadAll(r)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrNotExist) {
		return "File not found"
	}
	m := err.Error()
	if strings.Contains(strings.ToLower(m), "hash") || strings.Contains(strings.ToLower(m), "credential") || strings.Contains(strings.ToLower(m), "hmac") {
		return "Invalid password or key file"
	}
	return m
}

// shortcutKey identifies a keyboard shortcut in the table of the app.
type shortcutKey struct {
	name fyne.KeyName
	mod  fyne.KeyModifier
}

// shortcutHook receives the custom shortcuts that a focused entry would otherwise swallow, because Fyne hands a
// shortcut to the focused widget only and never to the window.
var shortcutHook func(*desktop.CustomShortcut) bool

func (a *App) installShortcuts() {
	a.shortcuts = map[shortcutKey]func(){}
	add := func(name fyne.KeyName, fn func()) {
		a.shortcuts[shortcutKey{name, fyne.KeyModifierShortcutDefault}] = fn
		a.win.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: name, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) { fn() })
	}
	add(fyne.KeyS, func() {
		// Leaving a field commits what was typed in it, then the file is saved.
		a.win.Canvas().Unfocus()
		if v := a.activeVault(); v != nil {
			a.save(v, false)
		}
	})
	add(fyne.KeyF, func() {
		if a.hasVaults() && a.panel == "" {
			a.win.Canvas().Focus(a.list.search)
		}
	})
	add(fyne.KeyL, a.lock)
	add(fyne.KeyN, func() { a.list.newEntry() })
	add(fyne.KeyG, func() { a.showGenerator() })
	add(fyne.KeyComma, a.toggleSettings)
	shortcutHook = func(s *desktop.CustomShortcut) bool {
		fn, ok := a.shortcuts[shortcutKey{s.KeyName, s.Modifier}]
		if ok {
			fn()
		}
		return ok
	}
}

// activeVault is the vault of the selected entry, filter or the first one.
func (a *App) activeVault() *Vault {
	if a.selected != nil {
		return a.selected.Vault
	}
	if a.filter.Vault != nil {
		return a.filter.Vault
	}
	if len(a.vaults) > 0 {
		return a.vaults[0]
	}
	return nil
}

func (a *App) toggleSettings() {
	if a.panel == "settings" {
		a.panel = ""
	} else {
		a.panel = "settings"
	}
	a.settings.refresh()
	a.updateScreens()
}

// visibleEntries applies the menu filter, the search and the sort order.
func (a *App) visibleEntries() []*Entry {
	var out []*Entry
	for _, v := range a.vaults {
		for _, e := range v.AllEntries() {
			if !a.filter.Matches(e) {
				continue
			}
			if a.filter.Kind == filterGroup && a.filter.Vault != v {
				continue
			}
			if a.query != "" && !a.opts.match(e, a.query) {
				continue
			}
			out = append(out, e)
		}
	}
	sortEntries(out, a.sortBy)
	return out
}

func (a *App) selectEntry(e *Entry) {
	a.selected = e
	a.showDetails = e != nil
	a.det.show(e)
	a.list.highlight()
	a.main.Refresh()
}

func (a *App) setFilter(f Filter) {
	a.filter = f
	a.showMenu = false
	a.selected = nil
	a.showDetails = false
	a.menu.refresh()
	a.list.refresh()
	a.det.show(nil)
	a.main.Refresh()
}

// paneLayout places the menu, list and details like the KeeWeb flex layout, and switches to single pane below 620px.
type paneLayout struct{ a *App }

func (l *paneLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(240, 200) }

func (l *paneLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	menu, sep1, list, sep2, det := objs[0], objs[1], objs[2], objs[3], objs[4]
	place := func(o fyne.CanvasObject, x, w float32) {
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(w, size.Height))
	}
	if size.Width <= mobileWidth {
		details := l.a.showDetails && l.a.selected != nil
		menuOn := l.a.showMenu && !details
		setVisible(det, details)
		setVisible(list, !details)
		setVisible(menu, menuOn)
		setVisible(sep1, menuOn)
		setVisible(sep2, false)
		switch {
		case details:
			place(det, 0, size.Width)
		case menuOn:
			place(menu, 0, menuWidth)
			place(sep1, menuWidth, 1)
			place(list, menuWidth+1, size.Width-menuWidth-1)
		default:
			place(list, 0, size.Width)
		}
		return
	}
	lw := float32(listWidth)
	if size.Width-menuWidth-lw < 260 {
		lw = size.Width - menuWidth - 260
		if lw < 200 {
			lw = 200
		}
	}
	for _, o := range objs {
		setVisible(o, true)
	}
	place(menu, 0, menuWidth)
	place(sep1, menuWidth, 1)
	place(list, menuWidth+1, lw)
	place(sep2, menuWidth+1+lw, 1)
	place(det, menuWidth+2+lw, size.Width-menuWidth-2-lw)
}

// mobileOnly keeps its child at zero size above 620px, so the hamburger exists only in the single pane layout.
type mobileOnly struct{ a *App }

func (l mobileOnly) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if !l.a.isMobile() {
		return fyne.NewSize(0, 0)
	}
	return objs[0].MinSize()
}

func (l mobileOnly) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	if !l.a.isMobile() {
		objs[0].Resize(fyne.NewSize(0, 0))
		return
	}
	objs[0].Resize(size)
}

// setVisible changes the visibility only when it differs, because showing an object inside a layout pass starts another pass.
func setVisible(o fyne.CanvasObject, v bool) {
	if o.Visible() == v {
		return
	}
	if v {
		o.Show()
	} else {
		o.Hide()
	}
}

// footerLayout puts the footer under the body with no gap, like the KeeWeb flex column.
type footerLayout struct{}

// footerHeightFor is 47 px on a desktop and 55 px at phone width, as measured in KeeWeb.
func footerHeightFor(width, min float32) float32 {
	if width <= mobileWidth && min < 55 {
		return 55
	}
	return min
}

func (footerLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	b, f := objs[0].MinSize(), objs[1].MinSize()
	return fyne.NewSize(max(b.Width, f.Width), b.Height+f.Height)
}

func (footerLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	fh := footerHeightFor(size.Width, objs[1].MinSize().Height)
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(size.Width, size.Height-fh))
	objs[1].Move(fyne.NewPos(0, size.Height-fh))
	objs[1].Resize(fyne.NewSize(size.Width, fh))
}
