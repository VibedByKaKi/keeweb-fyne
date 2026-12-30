package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type lastFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	URL  string `json:"url,omitempty"`
	User string `json:"user,omitempty"`
	// Cached files are kept in the app storage, on a browser or a phone.
	Cached bool `json:"cached,omitempty"`
	// Origin is where a stored file came from, so that opening that file again replaces the stored copy.
	Origin string `json:"origin,omitempty"`
}

// App holds the state shared by every view.
type App struct {
	// popups are the open popups that sit at a spot of the window, and lastSize is the window size they were placed for.
	popups   []*widget.PopUp
	lastSize fyne.Size
	// noted describes what the notification of the selected entry shows.
	noted string
	fa    fyne.App
	win   fyne.Window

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
	group      *groupPanel

	main       *fyne.Container
	body       *fyne.Container
	toastCard  *fyne.Container
	toastLabel *widget.Label
	toastBg    *canvas.Rectangle
	toastHost  *fyne.Container
	toastGen   int
	bg         *canvas.Rectangle
	shell      *fyne.Container

	shortcuts map[shortcutKey]func()

	// drag is what the pointer is carrying while an entry or a group is dragged.
	drag *dragState

	// menuW and listW are the widths of the menu and of the list, which the user can drag.
	menuW, listW float32

	// lastAction is when the user last did something, as unix nanoseconds, for the Auto lock setting.
	lastAction atomic.Int64
}

func newApp(fa fyne.App, win fyne.Window) *App {
	a := &App{fa: fa, win: win, opts: defaultSearch(), sortBy: "title", menuW: menuWidth, listW: listWidth}
	noteApp.Lock()
	noteApp.a = a
	noteApp.Unlock()
	if w := fa.Preferences().Int("menuViewWidth"); w >= 130 && w <= 300 {
		a.menuW = float32(w)
	}
	if w := fa.Preferences().Int("listViewWidth"); w >= 200 && w <= 600 {
		a.listW = float32(w)
	}
	if s := fa.Preferences().String("lastFiles"); s != "" {
		_ = json.Unmarshal([]byte(s), &a.last)
	}
	if s := fa.Preferences().String("sort"); s != "" {
		a.sortBy = s
	}
	a.watchAutoLock()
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
	a.group = newGroupPanel(a)

	a.main = container.New(&paneLayout{a: a}, a.menu.root, newDragSep(a, 1), a.list.root, newDragSep(a, 2), a.det.root, a.group.root)
	a.body = container.NewStack(a.openScreen.root, a.main, a.settings.root)
	a.bg = canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	a.refreshAll()
	go func() {
		var last time.Time
		for range time.Tick(5 * time.Second) {
			if m := a.fa.Preferences().Int("autoSaveInterval"); m > 0 && time.Since(last) >= time.Duration(m)*time.Minute {
				last = time.Now()
				fyne.Do(a.autoSync)
			}
		}
	}()
	a.toastLabel = widget.NewLabel("")
	a.toastLabel.Wrapping = fyne.TextWrapWord
	a.toastLabel.Alignment = fyne.TextAlignCenter
	// A solid pill in the opposite colors of the window, so that both of its ends can be seen.
	a.toastBg = canvas.NewRectangle(theme.Color(theme.ColorNameForeground))
	a.toastBg.CornerRadius = 8
	a.toastBg.StrokeWidth = 1
	a.toastCard = container.NewStack(a.toastBg, container.New(layout.NewCustomPaddedLayout(2, 2, 10, 10), container.NewThemeOverride(a.toastLabel, invertedTheme{})))
	a.toastCard.Hide()
	a.shell = container.New(footerLayout{a: a}, a.body, a.foot.root)
	a.toastHost = container.New(toastLayout{a: a}, a.toastCard)
	return container.NewStack(a.bg, a.shell, a.toastHost)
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
	if a.shell != nil {
		a.shell.Refresh()
	}
	a.syncNotification()
}

// toast shows a short message above the footer. It is part of the window, not an overlay, because removing an
// overlay of Fyne also removes everything shown over it, such as an error dialog.
func (a *App) toast(msg string) {
	fg := theme.Color(theme.ColorNameForeground)
	r, g, b, _ := fg.RGBA()
	a.toastBg.FillColor = color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xF2}
	a.toastBg.StrokeColor = theme.Color(theme.ColorNameBackground)
	a.toastBg.Refresh()
	// A label that wraps reports only the width of its longest word, so a short message is not wrapped, and the pill is as
	// wide as the text. A message wider than the window wraps.
	a.toastLabel.Wrapping = fyne.TextWrapOff
	if fyne.MeasureText(msg, theme.TextSize(), fyne.TextStyle{}).Width+48 > a.win.Canvas().Size().Width-24 {
		a.toastLabel.Wrapping = fyne.TextWrapWord
	}
	a.toastLabel.SetText(msg)
	a.toastCard.Show()
	a.toastCard.Refresh()
	// The pill takes its place by the size of the text, so the layout that places it runs again.
	a.toastHost.Refresh()
	a.toastGen++
	gen := a.toastGen
	time.AfterFunc(1500*time.Millisecond, func() {
		fyne.Do(func() {
			if a.toastGen == gen {
				a.toastCard.Hide()
			}
		})
	})
}

// trackPopup remembers a popup that sits at a spot of the window, so that a resize of the window can close it.
func (a *App) trackPopup(p *widget.PopUp) { a.popups = append(a.popups, p) }

// sizeChanged closes the menus and popups when the window gets another size. They keep the position they had, which is
// outside the window or on the wrong thing afterwards, and the first click would only be used to dismiss them.
func (a *App) sizeChanged(size fyne.Size) {
	if a.lastSize == size {
		return
	}
	first := a.lastSize == fyne.Size{}
	widthChanged := a.lastSize.Width != size.Width
	a.lastSize = size
	// On a phone the keyboard changes the height only, and it comes and goes while a popup opens, so it keeps them.
	if first || (a.isMobile() && !widthChanged) {
		return
	}
	later(func() {
		if fyne.CurrentApp() != a.fa {
			return
		}
		for _, p := range a.popups {
			p.Hide()
		}
		a.popups = nil
		for _, o := range a.win.Canvas().Overlays().List() {
			if m, ok := o.(*widget.PopUpMenu); ok {
				m.Hide()
			}
		}
	})
}

// invertedTheme draws text in the color of the window, for the text on the toast.
type invertedTheme struct{}

func (invertedTheme) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (t invertedTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if n == theme.ColorNameForeground {
		return t.cur().Color(theme.ColorNameBackground, v)
	}
	return t.cur().Color(n, v)
}
func (t invertedTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.cur().Font(s) }
func (t invertedTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.cur().Icon(n) }
func (t invertedTheme) Size(n fyne.ThemeSizeName) float32       { return t.cur().Size(n) }

// toastLayout puts the message in the middle, above the footer.
type toastLayout struct{ a *App }

func (toastLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(0, 0) }

func (l toastLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	l.a.sizeChanged(size)
	ms := objs[0].MinSize()
	if ms.Width > size.Width-24 {
		ms.Width = size.Width - 24
	}
	objs[0].Resize(ms)
	objs[0].Move(fyne.NewPos((size.Width-ms.Width)/2, size.Height-l.a.footerSpace(size.Width)-ms.Height-14))
}

func (a *App) copyText(text, what string) {
	if text == "" {
		return
	}
	a.setClipboard(text, what == "Password" || what == "One-time code")
	// KeeWeb says "Copied", with the seconds when the clipboard is cleared later.
	msg := "Copied"
	if secs := a.fa.Preferences().Int("clipboardSeconds"); secs > 0 && !isWeb() && !fyne.CurrentDevice().IsMobile() {
		msg = fmt.Sprintf("Copied for %d seconds", secs)
	}
	a.toast(msg)
	if what == "Password" && a.fa.Preferences().Bool("lockOnCopy") {
		time.AfterFunc(300*time.Millisecond, func() { fyne.Do(a.lock) })
	}
	// The desktop app clears the clipboard after the time chosen in Settings.
	secs := a.fa.Preferences().Int("clipboardSeconds")
	if secs <= 0 || isWeb() || fyne.CurrentDevice().IsMobile() {
		return
	}
	time.AfterFunc(time.Duration(secs)*time.Second, func() {
		fyne.Do(func() {
			if a.fa.Clipboard().Content() == text {
				a.fa.Clipboard().SetContent("")
			}
		})
	})
}

func (a *App) webdavEnabled() bool { return a.fa.Preferences().BoolWithFallback("webdavEnabled", true) }

// showLogs shows what the app logged, for Settings, Advanced.
func (a *App) showLogs() {
	text := widget.NewLabel(appLog.String())
	text.Wrapping = fyne.TextWrapWord
	text.Selectable = true
	text.TextStyle = fyne.TextStyle{Monospace: true}
	scroll := container.NewVScroll(text)
	scroll.SetMinSize(fyne.NewSize(280, fyne.Min(320, a.win.Canvas().Size().Height-200)))
	copyBtn := widget.NewButton("Copy", func() { a.fa.Clipboard().SetContent(appLog.String()) })
	d := dialog.NewCustom("App logs", "Close", container.NewBorder(nil, copyBtn, nil, nil, scroll), a.win)
	size := a.win.Canvas().Size()
	d.Resize(fyne.NewSize(fyne.Min(560, size.Width-24), d.MinSize().Height))
	d.Show()
}

// showError shows an error until the user closes it. The text can be selected and copied.
func (a *App) showError(title string, err error) {
	logf("%s: %v", title, err)
	msg := widget.NewLabel(err.Error())
	msg.Wrapping = fyne.TextWrapWord
	msg.Selectable = true
	copyBtn := widget.NewButton("Copy", func() { a.fa.Clipboard().SetContent(err.Error()) })
	scroll := container.NewVScroll(msg)
	scroll.SetMinSize(fyne.NewSize(280, fyne.Min(220, a.win.Canvas().Size().Height-200)))
	d := dialog.NewCustom(title, "OK", container.NewBorder(nil, copyBtn, nil, nil, scroll), a.win)
	size := a.win.Canvas().Size()
	d.Resize(fyne.NewSize(fyne.Min(420, size.Width-24), d.MinSize().Height))
	d.Show()
}

func (a *App) rememberFile(name, path string) {
	if path == "" {
		return
	}
	out := []lastFile{{Name: name, Path: path}}
	others := 0
	for _, f := range a.last {
		if f.Cached {
			// A file that the app keeps stays on the list, because nothing else holds its data.
			out = append(out, f)
			continue
		}
		if f.Path != path && others < 4 {
			out = append(out, f)
			others++
		}
	}
	// A file that falls off the list takes its fingerprint with it, unless another entry has the name.
	kept := map[string]bool{}
	for _, f := range out {
		kept[f.Name] = true
	}
	for _, f := range a.last {
		if !f.Cached && !kept[f.Name] {
			a.disableBio(f.Name)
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
	v.OnModified = func() { a.changed(v) }
	logf("Opened %s", v.Name)
	a.panel = ""
	a.query = ""
	a.selected = nil
	a.showDetails = false
	a.filter = Filter{Kind: filterAll}
	a.list.search.SetText("")
	a.autoSelect()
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
	logf("Closed %s", v.Name)
	if a.selected != nil && a.selected.Vault == v {
		a.selected = nil
	}
	if a.filter.Vault == v {
		a.filter = Filter{Kind: filterAll}
	}
	a.refreshAll()
}

func canWritePath() bool {
	return runtime.GOOS != "android" && runtime.GOOS != "js" && runtime.GOOS != "ios"
}

// save writes the vault to its file, or asks for a place when it has none.
func (a *App) save(v *Vault, saveAs bool) {
	if v.Remote != nil && !saveAs {
		a.syncVault(v, func(err error) {
			if err != nil {
				a.showError("Save error", errString("Error saving to file\n"+err.Error()))
				return
			}
			a.toast("Saved " + v.Name)
		})
		return
	}
	data, err := v.Encode()
	if err != nil {
		a.showError("Save error", errString("Error saving to file\n"+err.Error()))
		return
	}
	if v.Path != "" && !saveAs && canWritePath() {
		if err := os.WriteFile(v.Path, data, 0o600); err != nil {
			a.showError("Save error", errString("Error saving to file\n"+err.Error()))
			return
		}
		v.saved()
		a.foot.refresh()
		logf("Saved %s", v.Name)
		a.toast("Saved " + v.Name)
		return
	}
	name := strings.TrimSuffix(v.Name, ".kdbx") + ".kdbx"
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			a.showError("Save error", errString("Error saving to file\n"+err.Error()))
			return
		}
		if w == nil {
			return
		}
		defer w.Close()
		if _, err := w.Write(data); err != nil {
			a.showError("Save error", errString("Error saving to file\n"+err.Error()))
			return
		}
		if canWritePath() {
			v.Path = w.URI().Path()
			a.rememberFile(v.Name, v.Path)
		}
		v.Created = false
		v.saved()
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

// searchOptions are the options of the search. With the advanced panel closed, KeeWeb searches the plain way.
func (a *App) searchOptions() SearchOptions {
	if a.opts.Advanced {
		return a.opts
	}
	return defaultSearch()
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
			if a.filter.Kind == filterGroup && a.fa.Preferences().Bool("hideSubgroups") && e.Group != a.filter.Group {
				continue
			}
			var top *Group
			if a.filter.Kind == filterGroup {
				top = a.filter.Group
			}
			if a.filter.Kind != filterTrash && e.Group.searchOff(top) {
				continue
			}
			if a.query != "" && !a.searchOptions().match(e, a.query) {
				continue
			}
			out = append(out, e)
		}
	}
	sortEntries(out, a.sortBy, a.query, a.opts.Advanced && a.opts.Protect)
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
	if a.panel == "group" {
		a.panel = ""
	}
	a.filter = f
	a.showMenu = false
	// KeeWeb keeps the selected entry while the new list has it.
	keep := a.selected
	a.selected = nil
	a.showDetails = false
	if keep != nil && !a.isMobile() {
		for _, e := range a.visibleEntries() {
			if e == keep {
				a.selected, a.showDetails = keep, true
			}
		}
	}
	a.autoSelect()
	a.menu.refresh()
	a.list.refresh()
	a.det.show(a.selected)
	a.main.Refresh()
}

// reselect drops a selection that the search hid and selects the first match instead, like KeeWeb.
func (a *App) reselect() {
	if a.selected != nil {
		for _, e := range a.visibleEntries() {
			if e == a.selected {
				return
			}
		}
		a.selected = nil
		a.showDetails = false
	}
	a.autoSelect()
	a.det.show(a.selected)
}

// autoSelect selects the first entry like KeeWeb does when the list changes. A phone shows the list first.
func (a *App) autoSelect() {
	if a.isMobile() || a.selected != nil {
		return
	}
	if es := a.visibleEntries(); len(es) > 0 {
		a.selected = es[0]
		a.showDetails = true
	}
}

// paneLayout places the menu, list and details like the KeeWeb flex layout, and switches to single pane below 620px.
type paneLayout struct{ a *App }

func (l *paneLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(240, 200) }

func (l *paneLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	// KeeWeb draws lines between the entries on a phone only.
	if hide := size.Width > mobileWidth; l.a.list != nil && l.a.list.list.HideSeparators != hide {
		l.a.list.list.HideSeparators = hide
		l.a.list.list.Refresh()
		l.a.list.styleSearch()
	}
	menu, sep1, list, sep2, det, grp := objs[0], objs[1], objs[2], objs[3], objs[4], objs[5]
	place := func(o fyne.CanvasObject, x, w float32) {
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(w, size.Height))
	}
	// The group page takes the place of the list and the details, and the menu stays, as it does in KeeWeb.
	if l.a.panel == "group" && (l.a.group.g != nil || l.a.group.tag != "") {
		setVisible(grp, true)
		setVisible(list, false)
		setVisible(sep2, false)
		setVisible(det, false)
		if size.Width <= mobileWidth {
			setVisible(menu, l.a.showMenu)
			setVisible(sep1, l.a.showMenu)
			if l.a.showMenu {
				place(menu, 0, menuWidth)
				place(sep1, menuWidth, 1)
				place(grp, menuWidth+1, size.Width-menuWidth-1)
			} else {
				place(grp, 0, size.Width)
			}
			return
		}
		setVisible(menu, true)
		setVisible(sep1, true)
		mw := l.a.menuW
		place(menu, 0, mw)
		place(sep1, mw-2, 5)
		place(grp, mw+1, size.Width-mw-1)
		return
	}
	setVisible(grp, false)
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
	lw := l.a.listW
	if size.Width-l.a.menuW-lw < 260 {
		lw = size.Width - l.a.menuW - 260
		if lw < 200 {
			lw = 200
		}
	}
	// The group page stays hidden here, because it only shows in place of the list and the details.
	for _, o := range objs {
		if o != grp {
			setVisible(o, true)
		}
	}
	mw := l.a.menuW
	place(menu, 0, mw)
	// The dividers are 1 px lines inside a wider area, where they can be dragged.
	place(sep1, mw-2, 5)
	place(list, mw+1, lw)
	place(sep2, mw+1+lw-2, 5)
	place(det, mw+2+lw, size.Width-mw-2-lw)
}

// deskOnly keeps its child at zero size in the single pane layout, so a phone gives the room back.
type deskOnly struct{ a *App }

func (l deskOnly) MinSize(objs []fyne.CanvasObject) fyne.Size {
	if l.a.isMobile() {
		return fyne.NewSize(0, 0)
	}
	return objs[0].MinSize()
}

func (l deskOnly) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	if l.a.isMobile() {
		objs[0].Resize(fyne.NewSize(0, 0))
		return
	}
	objs[0].Resize(size)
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
	mobile := l.a.isMobile()
	// A child of no size is hidden too, since the painters draw an icon of no size as an empty image.
	setVisible(objs[0], mobile)
	if !mobile {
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
// KeeWeb hides the footer until a file is open.
type footerLayout struct{ a *App }

// footerSpace is the height the footer takes, which is none before a file is open.
func (a *App) footerSpace(width float32) float32 {
	if !a.hasVaults() {
		return 0
	}
	return footerHeightFor(width, footerHeight)
}

// footerHeightFor is 47 px on a desktop and 55 px at phone width, as measured in KeeWeb.
func footerHeightFor(width, min float32) float32 {
	if width <= mobileWidth && min < 55 {
		return 55
	}
	return min
}

func (l footerLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	b, f := objs[0].MinSize(), objs[1].MinSize()
	if !l.a.hasVaults() {
		return b
	}
	return fyne.NewSize(max(b.Width, f.Width), b.Height+f.Height)
}

func (l footerLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	if !l.a.hasVaults() {
		setVisible(objs[1], false)
		objs[0].Move(fyne.NewPos(0, 0))
		objs[0].Resize(size)
		return
	}
	setVisible(objs[1], true)
	fh := footerHeightFor(size.Width, objs[1].MinSize().Height)
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(size.Width, size.Height-fh))
	objs[1].Move(fyne.NewPos(0, size.Height-fh))
	objs[1].Resize(fyne.NewSize(size.Width, fh))
}
