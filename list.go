package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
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
}

func newEntryRow(a *App) *entryRow {
	r := &entryRow{icon: widget.NewIcon(entryIconRes(0, "")), title: newCLabel("title", theme.ColorNameForeground), descr: newCLabel("description", theme.ColorNamePlaceHolder)}
	r.descr.SetSize(0.85)
	r.app = a
	r.box = container.NewBorder(nil, nil, container.New(layout.NewCustomPaddedLayout(0, 0, 4, 0), sized(20, 20, r.icon)),
		nil, container.New(layout.NewCustomPaddedLayout(6.3, 6.3, 4, 4), container.New(layout.NewCustomPaddedVBoxLayout(0), r.title, r.descr)))
	r.ExtendBaseWidget(r)
	return r
}

func (r *entryRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.New(rowHeight{a: r.app}, r.box))
}

// rowHeight makes the row 48 px high, or 57 px at phone width like KeeWeb.
type rowHeight struct{ a *App }

func (l rowHeight) MinSize(objs []fyne.CanvasObject) fyne.Size {
	ms := objs[0].MinSize()
	if l.a != nil && l.a.isMobile() {
		ms.Height += 9
	}
	return ms
}

func (l rowHeight) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(size)
}

func (r *entryRow) set(e *Entry) {
	r.icon.SetResource(entryIconRes(e.IconID, e.Color))
	title := e.Title
	if title == "" {
		title = "(no title)"
	}
	r.title.SetText(title)
	r.title.SetStyle(fyne.TextStyle{Strikethrough: e.Expired()})
	d := e.User
	if d == "" {
		d = " "
	}
	r.descr.SetText(d)
}

// listView is the middle column: the search header and the list of entries.
type listView struct {
	a       *App
	root    *fyne.Container
	search  *widget.Entry
	clear   *iconButton
	adv     *fyne.Container
	list    *widget.List
	empty   fyne.CanvasObject
	header  *fyne.Container
	entries []*Entry
	silent  bool
	menuBtn *iconButton
	newBtn  *iconButton
	sortBtn *iconButton
	stack   *fyne.Container
}

func newListView(a *App) *listView {
	l := &listView{a: a}
	l.search = widget.NewEntry()
	l.search.OnChanged = func(s string) {
		a.query = s
		if s == "" {
			l.clear.Hide()
		} else {
			l.clear.Show()
		}
		l.refresh()
	}
	l.clear = newIconButton(theme.CancelIcon(), func() { l.search.SetText("") })
	l.clear.Hide()
	l.search.ActionItem = l.clear

	advBtn := newIconButton(theme.SearchIcon(), func() {
		a.opts.Advanced = !a.opts.Advanced
		l.buildAdvanced()
	})
	l.menuBtn = newIconButton(theme.MenuIcon(), func() {
		a.showMenu = !a.showMenu
		a.main.Refresh()
	})
	l.newBtn = newIconButton(theme.ContentAddIcon(), func() { l.newEntry() })
	l.sortBtn = newIconButton(iconSortAsc, func() { l.sortMenu() })

	l.adv = container.NewVBox()
	field := container.NewBorder(nil, nil, advBtn, nil, l.search)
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

	empty := container.NewVBox(
		container.NewCenter(sized(64, 64, widget.NewIcon(iconKey))),
		widget.NewLabelWithStyle("Empty", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		widget.NewLabelWithStyle("add with + button above", fyne.TextAlignCenter, fyne.TextStyle{}),
	)
	l.empty = container.NewCenter(empty)
	l.stack = container.NewStack(l.list, l.empty)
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
			check("User", &o.User), check("Other", &o.Other),
			check("Website", &o.URL), check("Protected", &o.Protect),
			check("Notes", &o.Notes), check("Password", &o.Pass),
			check("Title", &o.Title),
		)
		opts := container.NewGridWithColumns(2,
			check("Case sensitive", &o.Case), check("Regular expression", &o.Regex),
			check("History", &o.History), check("Exact match", &o.Exact),
		)
		l.adv.Add(container.New(layout.NewCustomPaddedLayout(0, 4, 12, 12), container.NewVBox(muted("Search in:"), grid, muted("Options:"), opts)))
	}
	l.adv.Refresh()
	l.header.Refresh()
}

func (l *listView) sortMenu() {
	a := l.a
	var items []*fyne.MenuItem
	for _, o := range sortOptions {
		o := o
		it := fyne.NewMenuItem(o.Label, func() {
			a.sortBy = o.Value
			a.fa.Preferences().SetString("sort", o.Value)
			l.refresh()
		})
		it.Checked = a.sortBy == o.Value
		items = append(items, it)
	}
	widget.ShowPopUpMenuAtRelativePosition(fyne.NewMenu("", items...), a.win.Canvas(), fyne.NewPos(0, l.sortBtn.Size().Height), l.sortBtn)
}

// newEntry creates an entry in the selected group, or the first group of the active file.
func (l *listView) newEntry() {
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
	a := l.a
	l.entries = a.visibleEntries()
	if len(l.entries) == 0 {
		l.list.Hide()
		l.empty.Show()
	} else {
		l.empty.Hide()
		l.list.Show()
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
	l.highlight()
}

func (l *listView) highlight() {
	l.silent = true
	defer func() { l.silent = false }()
	l.list.UnselectAll()
	a := l.a
	if a.selected == nil {
		return
	}
	for i, e := range l.entries {
		if e == a.selected {
			l.list.Select(i)
			return
		}
	}
}
