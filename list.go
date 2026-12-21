package main

import (
	"image/color"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// entryRow is one list item: the icon, the title and the user name below it.
type entryRow struct {
	widget.BaseWidget
	icon  *widget.Icon
	title *clabel
	descr *clabel
	box   *fyne.Container
	app   *App
	entry *Entry
	bg    *canvas.Rectangle
}

func newEntryRow(a *App) *entryRow {
	r := &entryRow{icon: widget.NewIcon(entryIconRes(0, "")), title: newCLabel("title", theme.ColorNameForeground), descr: newCLabel("description", theme.ColorNamePlaceHolder)}
	r.descr.SetSize(0.85)
	r.app = a
	r.bg = canvas.NewRectangle(color.Transparent)
	r.bg.CornerRadius = theme.InputRadiusSize()
	// Like in KeeWeb the icon is on the line of the title, and the description starts under the icon.
	first := container.NewBorder(nil, nil, container.New(layout.NewCustomPaddedLayout(0, 0, 0, 4), container.NewCenter(sized(15, 15, r.icon))), nil, r.title)
	r.box = container.New(rowPad{a: a}, container.New(layout.NewCustomPaddedVBoxLayout(0), first, r.descr))
	r.ExtendBaseWidget(r)
	return r
}

func (r *entryRow) CreateRenderer() fyne.WidgetRenderer {
	// The highlight of the selected entry is drawn here, with a margin, instead of by the list across the full width.
	return widget.NewSimpleRenderer(container.NewStack(container.New(layout.NewCustomPaddedLayout(1, 1, 8, 8), r.bg), container.New(rowHeight{a: r.app}, r.box)))
}

// rowHeight makes the row 48 px high, or 57 px at phone width like KeeWeb.
type rowHeight struct{ a *App }

func (l rowHeight) MinSize(objs []fyne.CanvasObject) fyne.Size {
	ms := objs[0].MinSize()
	// The height does not follow the font, so a larger font on a phone does not make the list longer than in KeeWeb.
	// A larger font in Settings, which adds 2 px a step to the 12 px of KeeWeb, makes the rows taller by the same share.
	scale := 1 + float32(fontStep)/6
	// The list puts its padding between the rows, which counts in the 48 px of the row pitch of KeeWeb.
	ms.Height = 48*scale - theme.Padding()
	if l.a != nil && l.a.isMobile() {
		ms.Height = 57*scale - theme.Padding()
	}
	return ms
}

func (l rowHeight) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(size)
}

func (r *entryRow) set(e *Entry) {
	r.entry = e
	if r.app != nil && r.app.selected == e && !r.app.isMobile() {
		r.bg.FillColor = theme.Color(ColorNameListSelected)
		r.title.SetColorName(theme.ColorNameForegroundOnPrimary)
		r.descr.SetColorName(theme.ColorNameForegroundOnPrimary)
	} else {
		r.bg.FillColor = color.Transparent
		r.title.SetColorName(theme.ColorNameForeground)
		r.descr.SetColorName(theme.ColorNamePlaceHolder)
	}
	r.bg.Refresh()
	r.icon.SetResource(entryIconRes(e.IconID, e.Color))
	title := e.Title
	if title == "" {
		title = "(no title)"
	}
	r.title.SetText(title)
	r.title.SetStyle(fyne.TextStyle{Strikethrough: e.Expired()})
	r.descr.SetText(r.description(e))
}

// description is the second line of a row, which follows the sort order like in KeeWeb.
func (r *entryRow) description(e *Entry) string {
	var d string
	switch strings.TrimPrefix(r.app.sortBy, "-") {
	case "website":
		d = e.URL
		if d == "" {
			d = "(no website)"
		}
	case "user":
		d = e.User
		if d == "" {
			d = "(no user)"
		}
	case "created":
		d = fmtTime(e.Created)
	case "updated":
		d = fmtTime(e.Updated)
	case "attachments":
		var names []string
		for _, a := range e.Attach {
			names = append(names, a.Name)
		}
		d = strings.Join(names, ", ")
		if d == "" {
			d = "(no attachments)"
		}
	default:
		d = e.User
		if d == "" {
			d = e.Notes
		}
		if d == "" {
			d = e.URL
		}
	}
	if d == "" {
		return " "
	}
	return strings.Split(d, "\n")[0]
}

// listView is the middle column: the search header and the list of entries.
type listView struct {
	a       *App
	root    *fyne.Container
	search  *blurEntry
	clear   *iconButton
	adv     *fyne.Container
	list    *widget.List
	table   *widget.Table
	empty   fyne.CanvasObject
	header  *fyne.Container
	entries []*Entry
	silent  bool
	menuBtn *iconButton
	newBtn  *iconButton
	sortBtn *iconButton
	stack   *fyne.Container

	searchBorder *canvas.Rectangle
	searchPhone  bool
}

func newListView(a *App) *listView {
	l := &listView{a: a}
	l.search = newBlurEntry()
	l.search.OnSubmitted = func(string) { a.win.Canvas().Unfocus() }
	// KeeWeb moves through the list with the arrow keys while the search box has the focus, and Escape clears it.
	l.search.OnKey = func(k *fyne.KeyEvent) bool {
		switch k.Name {
		case fyne.KeyDown:
			l.step(1)
		case fyne.KeyUp:
			l.step(-1)
		case fyne.KeyEscape:
			l.search.SetText("")
			a.win.Canvas().Unfocus()
		default:
			return false
		}
		return true
	}
	l.search.OnChanged = func(s string) {
		a.query = s
		if s == "" {
			l.clear.Hide()
		} else {
			l.clear.Show()
		}
		a.reselect()
		l.refresh()
	}
	l.clear = newIconButton(theme.CancelIcon(), func() { l.search.SetText("") })
	l.clear.Hide()
	l.search.ActionItem = l.clear

	// The magnifier and its caret sit inside the search box and open the advanced options, like in KeeWeb.
	advBtn := newTapRow(container.NewHBox(widget.NewIcon(theme.SearchIcon()), sized(12, 24, container.NewCenter(sized(12, 12, widget.NewIcon(theme.MenuDropDownIcon()))))), func() {
		a.opts.Advanced = !a.opts.Advanced
		l.buildAdvanced()
	})
	advBtn.NoHover = true
	advBtn.Pad = fyne.NewSize(8, 0)
	l.menuBtn = newIconButton(theme.MenuIcon(), func() {
		a.showMenu = !a.showMenu
		a.main.Refresh()
	})
	l.newBtn = newIconButton(theme.ContentAddIcon(), func() { l.createMenu() })
	l.newBtn.Tip = "Add New"
	l.sortBtn = newIconButton(iconSortAsc, func() { l.sortMenu() })
	l.sortBtn.Tip = "Sort"

	l.adv = container.NewVBox()
	l.searchBorder = canvas.NewRectangle(color.Transparent)
	l.searchBorder.StrokeWidth = 1
	l.searchBorder.CornerRadius = theme.InputRadiusSize()
	field := container.NewStack(l.searchBorder, container.NewBorder(nil, nil, advBtn, nil, container.NewThemeOverride(l.search, bareInput{})))
	l.styleSearch()
	top := container.NewBorder(nil, nil, container.New(mobileOnly{a: a}, l.menuBtn), container.NewHBox(l.newBtn, l.sortBtn), field)
	l.header = container.NewVBox(container.New(layout.NewCustomPaddedLayout(9, 9, 9, 9), top), l.adv)

	l.list = widget.NewList(
		func() int { return len(l.entries) },
		func() fyne.CanvasObject { return newEntryRow(a) },
		func(id widget.ListItemID, o fyne.CanvasObject) {
			if id < len(l.entries) {
				o.(*entryRow).set(l.entries[id])
			}
		})
	l.list.OnSelected = func(id widget.ListItemID) {
		if l.silent || id >= len(l.entries) {
			return
		}
		a.selectEntry(l.entries[id])
	}

	// The empty list of KeeWeb is the logo, "Empty" and a hint, all in the muted color.
	mutedLabel := func(text string, size float32, bold bool) fyne.CanvasObject {
		t := newCLabel(text, theme.ColorNamePlaceHolder)
		t.Natural = true
		t.Center = true
		t.SetSize(size)
		if bold {
			t.SetStyle(fyne.TextStyle{Bold: true})
		}
		return t
	}
	emptyIcon := widget.NewIcon(theme.NewDisabledResource(iconKey))
	empty := container.New(layout.NewCustomPaddedVBoxLayout(10),
		container.NewCenter(sized(80, 80, emptyIcon)),
		mutedLabel("Empty", 2.0, true),
		mutedLabel("add with + button above", 1.0, false),
	)
	l.empty = container.NewCenter(empty)
	l.buildTable()
	l.table.Hide()
	l.stack = container.NewStack(container.NewThemeOverride(l.list, noHighlight{}), container.NewThemeOverride(l.table, noHighlight{}), l.empty)
	l.root = container.NewBorder(l.header, nil, nil, nil, l.stack)
	l.buildAdvanced()
	return l
}

func (l *listView) buildAdvanced() {
	a := l.a
	l.adv.Objects = nil
	if a.opts.Advanced {
		check := func(label string, p *bool) fyne.CanvasObject {
			c := widget.NewCheck(label, func(v bool) {
				*p = v
				l.refresh()
			})
			c.SetChecked(*p)
			return c
		}
		o := &a.opts
		grid := container.NewGridWithColumns(2,
			check("User", &o.User), check("Other fields", &o.Other),
			check("Website", &o.URL), check("Secure fields", &o.Protect),
			check("Notes", &o.Notes), check("Password", &o.Pass),
			check("Title", &o.Title),
		)
		opts := container.NewGridWithColumns(2,
			check("Match case", &o.Case), check("RegEx", &o.Regex),
			check("History", &o.History), check("Exact", &o.Exact),
		)
		l.adv.Add(container.New(layout.NewCustomPaddedLayout(0, 4, 12, 12), container.NewVBox(muted("Search in:"), grid, muted("Options:"), opts)))
	}
	l.adv.Refresh()
	l.header.Refresh()
}

// sortIcon draws the icon of a sort order: letters for the names, a clock for the dates.
func sortIcon(value string) fyne.CanvasObject {
	text := func(s string) fyne.CanvasObject {
		t := newCLabel(s, theme.ColorNamePlaceHolder)
		t.Natural = true
		t.SetStyle(fyne.TextStyle{Bold: true})
		t.SetSize(0.9)
		return t
	}
	switch value {
	case "title", "website", "user":
		return text("AZ")
	case "-title", "-website", "-user":
		return text("ZA")
	case "created", "updated":
		return widget.NewIcon(theme.HistoryIcon())
	case "-created", "-updated":
		return widget.NewIcon(theme.ViewRefreshIcon())
	case "-attachments":
		return widget.NewIcon(iconClip)
	}
	return widget.NewIcon(theme.ListIcon())
}

func (l *listView) sortMenu() {
	a := l.a
	var rows []popupRow
	for _, o := range sortOptions {
		o := o
		rows = append(rows, popupRow{Icon: sortIcon(o.Value), Text: o.Label, Checked: a.sortBy == o.Value, Action: func() {
			a.sortBy = o.Value
			a.fa.Preferences().SetString("sort", o.Value)
			l.refresh()
		}})
	}
	a.showDropdown(l.sortBtn, rows)
}

// createMenu is the dropdown of the + button, with the entry and the group like KeeWeb has them.
func (l *listView) createMenu() {
	a := l.a
	hint := ""
	if !a.isMobile() {
		hint = "(Alt+N)"
	}
	rows := []popupRow{
		{Icon: widget.NewIcon(iconFor("key", "")), Text: "Entry", Hint: hint, Action: func() { l.newEntry() }},
		{Icon: widget.NewIcon(iconFor("folder", "")), Text: "Group", Action: func() { l.newGroup() }},
	}
	// The entries of the Templates group are listed, and a click makes an entry from one, like in KeeWeb.
	for _, t := range a.templates() {
		t := t
		text := t.Title
		if len(a.vaults) > 1 {
			text = t.Vault.Name + " / " + t.Title
		}
		rows = append(rows, popupRow{Icon: widget.NewIcon(entryIconRes(t.IconID, "")), Text: text, Action: func() { l.newEntryFrom(t) }})
	}
	rows = append(rows, popupRow{Icon: widget.NewIcon(iconFor("doc", "")), Text: "Template", Action: func() { l.newTemplate() }})
	a.showDropdown(l.newBtn, rows)
}

// templates are the entries of the Templates groups, by title.
func (a *App) templates() []*Entry {
	var out []*Entry
	for _, v := range a.vaults {
		for _, g := range v.Root.Groups {
			if g.Name == "Templates" {
				out = append(out, g.Entries...)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out
}

// newTemplate adds an entry to the Templates group, which it creates when the file has none. The first time, it
// explains what templates are.
func (l *listView) newTemplate() {
	a := l.a
	if !a.hasVaults() || a.panel != "" || !a.main.Visible() {
		return
	}
	if !a.fa.Preferences().Bool("templateHelpShown") {
		dialog.NewCustomConfirm("Templates", "OK", "Cancel",
			wrapLabel("Templates allow you to create entries with one click. Add something to template entry and then click \"+\" again to use this template.\nYou can always find your templates in Templates group."), func(ok bool) {
				if ok {
					a.fa.Preferences().SetBool("templateHelpShown", true)
					l.newTemplate()
				}
			}, a.win).Show()
		return
	}
	v := a.vaults[0]
	if a.selected != nil {
		v = a.selected.Vault
	}
	var tpl *Group
	for _, g := range v.Root.Groups {
		if g.Name == "Templates" {
			tpl = g
		}
	}
	if tpl == nil {
		tpl = v.AddGroup(v.Root, "Templates")
	}
	e := v.AddEntry(tpl, "")
	a.query = ""
	l.search.SetText("")
	a.setFilter(Filter{Kind: filterGroup, Group: tpl, Vault: v})
	a.foot.refresh()
	a.selectEntry(e)
	a.det.editTitle()
}

// newGroup adds a group in the selected one and opens its panel to name it.
func (l *listView) newGroup() {
	a := l.a
	if !a.hasVaults() || a.panel != "" || !a.main.Visible() {
		return
	}
	parent := a.vaults[0].Root
	if a.filter.Kind == filterGroup && a.filter.Group != nil && !a.filter.Group.Trash {
		parent = a.filter.Group
	} else if a.selected != nil {
		parent = a.selected.Vault.Root
	}
	g := parent.Vault.AddGroup(parent, "")
	parent.Expanded = true
	a.setFilter(Filter{Kind: filterGroup, Group: g, Vault: g.Vault})
	a.foot.refresh()
	a.showGroupPanel(g)
}

// step selects the next or the previous entry of the list.
func (l *listView) step(delta int) {
	a := l.a
	if len(l.entries) == 0 {
		return
	}
	i := -1
	for n, e := range l.entries {
		if e == a.selected {
			i = n
		}
	}
	i += delta
	if i < 0 {
		i = 0
	}
	if i >= len(l.entries) {
		i = len(l.entries) - 1
	}
	a.selectEntry(l.entries[i])
	if l.tableMode() {
		l.table.ScrollTo(widget.TableCellID{Row: i, Col: 0})
		return
	}
	l.list.ScrollTo(i)
}

// newEntry creates an entry in the selected group, or the first group of the active file.
func (l *listView) newEntry() { l.newEntryFrom(nil) }

// newEntryFrom creates an entry like newEntry does, with the fields of a template entry when there is one.
func (l *listView) newEntryFrom(tpl *Entry) {
	a := l.a
	if !a.hasVaults() || a.panel != "" || !a.main.Visible() {
		return
	}
	f := a.filter
	var g *Group
	tag := ""
	switch f.Kind {
	case filterGroup:
		g = f.Group
	case filterTag:
		tag = f.Tag
	case filterTrash:
		return
	}
	if g == nil {
		g = a.vaults[0].Root
		if len(a.vaults) > 1 && a.selected != nil {
			g = a.selected.Vault.Root
		}
	}
	if g.Trash {
		return
	}
	e := g.Vault.AddEntry(g, tag)
	if a.fa.Preferences().Bool("useGroupIconForEntries") && g.IconID != 0 {
		e.IconID = g.IconID
	}
	if tpl != nil {
		e.User, e.Password, e.URL, e.Notes = tpl.User, tpl.Password, tpl.URL, tpl.Notes
		e.Tags = append([]string(nil), tpl.Tags...)
		e.Color, e.IconID = tpl.Color, tpl.IconID
		e.Custom = append([]Field(nil), tpl.Custom...)
		e.Title = ""
	}
	a.query = ""
	l.search.SetText("")
	if f.Kind != filterAll && f.Kind != filterGroup && f.Kind != filterTag {
		a.filter = Filter{Kind: filterAll}
		a.menu.refresh()
	}
	l.refresh()
	a.foot.refresh()
	a.selectEntry(e)
	a.det.editTitle()
}

// refresh rebuilds the list from the filter, search and sort order.
func (l *listView) refresh() {
	l.styleSearch()
	a := l.a
	l.entries = a.visibleEntries()
	table := l.tableMode()
	if len(l.entries) == 0 {
		l.list.Hide()
		l.table.Hide()
		l.empty.Show()
	} else {
		l.empty.Hide()
		if table {
			l.list.Hide()
			l.table.Show()
			l.layoutTable(a.listW)
		} else {
			l.table.Hide()
			l.list.Show()
		}
	}
	if a.filter.Kind == filterTrash {
		l.newBtn.Hide()
	} else {
		l.newBtn.Show()
	}
	if len(a.sortBy) > 0 && a.sortBy[0] == '-' {
		l.sortBtn.SetIcon(iconSortDesc)
	} else {
		l.sortBtn.SetIcon(iconSortAsc)
	}
	l.list.Refresh()
	l.table.Refresh()
	l.highlight()
}

func (l *listView) highlight() {
	if l.tableMode() {
		l.table.Refresh()
		for i, e := range l.entries {
			if e == l.a.selected {
				l.table.ScrollTo(widget.TableCellID{Row: i, Col: 0})
				break
			}
		}
		return
	}
	l.silent = true
	l.list.UnselectAll()
	l.silent = false
	l.list.Refresh()
	if a := l.a; a.selected != nil {
		for i, e := range l.entries {
			if e == a.selected {
				l.list.ScrollTo(i)
				return
			}
		}
	}
}

// noHighlight is the theme of the list. The rows draw their own selection, so the list does not paint its own.
type noHighlight struct{}

func (noHighlight) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (n noHighlight) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	if name == theme.ColorNameSelection || name == theme.ColorNameHover || name == theme.ColorNamePressed {
		return color.Transparent
	}
	return n.cur().Color(name, v)
}
func (n noHighlight) Font(s fyne.TextStyle) fyne.Resource     { return n.cur().Font(s) }
func (n noHighlight) Icon(i fyne.ThemeIconName) fyne.Resource { return n.cur().Icon(i) }
func (n noHighlight) Size(s fyne.ThemeSizeName) float32       { return n.cur().Size(s) }

// styleSearch draws the box of the search field: a border on a desktop, a filled rounded box on a phone.
func (l *listView) styleSearch() {
	l.searchPhone = l.a.win != nil && l.a.isMobile()
	if l.searchPhone {
		l.searchBorder.StrokeColor = color.Transparent
		l.searchBorder.FillColor = theme.Color(theme.ColorNameMenuBackground)
		l.searchBorder.CornerRadius = 7
	} else {
		l.searchBorder.StrokeColor = theme.Color(theme.ColorNameInputBorder)
		l.searchBorder.FillColor = theme.Color(theme.ColorNameInputBackground)
		l.searchBorder.CornerRadius = theme.InputRadiusSize()
	}
	l.searchBorder.Refresh()
}

// bareInput is the theme of an entry that sits in a box drawn by its parent, so it draws no border or background.
type bareInput struct{}

func (bareInput) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (b bareInput) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder, theme.ColorNameFocus:
		return color.Transparent
	case theme.ColorNamePrimary:
		// The entry draws its border in this color while it has the focus. The blinking caret takes its color from the
		// theme of the app, so the border can go. Without the blinking, the caret uses this color and has to stay.
		if fyne.CurrentApp().Settings().ShowAnimations() {
			return color.Transparent
		}
	}
	return b.cur().Color(name, v)
}
func (b bareInput) Font(s fyne.TextStyle) fyne.Resource     { return b.cur().Font(s) }
func (b bareInput) Icon(i fyne.ThemeIconName) fyne.Resource { return b.cur().Icon(i) }

// The size of the input border is the width of the caret, so it stays as the theme has it, and only the colors hide the box.
func (b bareInput) Size(s fyne.ThemeSizeName) float32 { return b.cur().Size(s) }

// rowPad pads the content of a row: 12 px from the left edge on a desktop, where the row has a margin of its own, and
// 25 px on a phone, where the row is as wide as the screen.
type rowPad struct{ a *App }

func (l rowPad) left() float32 {
	if l.a != nil && l.a.isMobile() {
		return 25
	}
	return 12
}

func (l rowPad) MinSize(objs []fyne.CanvasObject) fyne.Size {
	ms := objs[0].MinSize()
	return fyne.NewSize(ms.Width+l.left()+8, ms.Height+12.6)
}

func (l rowPad) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(l.left(), 6.3))
	objs[0].Resize(fyne.NewSize(size.Width-l.left()-8, size.Height-12.6))
}
