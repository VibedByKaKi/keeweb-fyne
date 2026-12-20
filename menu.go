package main

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// menuView is the left column: All Items, Colors, Tags, groups and Trash.
type menuView struct {
	a      *App
	root   *fyne.Container
	bg     *canvas.Rectangle
	inner  *fyne.Container
	colors bool
	// lastGroup and lastTap tell two quick taps on a group.
	lastGroup *Group
	lastTap   time.Time
	// targets are the lines that something can be dropped on.
	targets []dropTarget
}

func newMenuView(a *App) *menuView {
	m := &menuView{a: a, bg: canvas.NewRectangle(theme.Color(theme.ColorNameHeaderBackground))}
	m.inner = container.NewStack()
	m.root = container.NewStack(m.bg, m.inner)
	return m
}

func (m *menuView) item(icon fyne.Resource, title string, selected bool, indent float32, tap func()) *tapRow {
	label := newCLabel(title, theme.ColorNameForeground)
	var content fyne.CanvasObject = container.NewBorder(nil, nil, container.NewHBox(sized(indent, 1, canvas.NewRectangle(color.Transparent)), widget.NewIcon(icon)), nil, label)
	r := newTapRow(content, tap)
	r.Selected = selected
	r.SelName = ColorNameMenuSelected
	r.MinHeight = menuItemHeight
	r.Pad = fyne.NewSize(9, 2)
	return r
}

func inset(o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(0, 0, 9, 9), o)
}

func (m *menuView) refresh() {
	a := m.a
	m.targets = nil
	m.bg.FillColor = theme.Color(theme.ColorNameHeaderBackground)
	m.bg.Refresh()
	if !a.hasVaults() {
		m.inner.Objects = nil
		m.inner.Refresh()
		return
	}
	f := a.filter

	all := m.item(theme.GridIcon(), "All Items", f.Kind == filterAll, 0, func() { a.setFilter(Filter{Kind: filterAll}) })

	colorsRow := m.colorsRow()
	top := container.NewVBox(inset(all), widget.NewSeparator(), inset(colorsRow), widget.NewSeparator())

	tags := container.NewVBox()
	seen := map[string]bool{}
	for _, v := range a.vaults {
		for _, t := range v.Tags() {
			if seen[t] {
				continue
			}
			seen[t] = true
			t := t
			sel := f.Kind == filterTag && f.Tag == t
			row := m.item(iconTag, t, sel, 0, func() { a.setFilter(Filter{Kind: filterTag, Tag: t}) })
			if sel {
				// The selected tag has a cog that opens its page, like a group has.
				cog := newIconButton(theme.SettingsIcon(), func() { a.showTagPanel(t) })
				row.content = container.NewBorder(nil, nil, nil, cog, row.content)
			}
			tags.Add(inset(row))
		}
	}
	var tagBox fyne.CanvasObject
	if len(seen) > 0 {
		sc := container.NewVScroll(tags)
		h := tags.MinSize().Height
		if h > 216 {
			h = 216
		}
		sc.SetMinSize(fyne.NewSize(0, h))
		tagBox = container.NewVBox(sc, widget.NewSeparator())
	} else {
		// With no tags KeeWeb still lists Tags, and a click explains how to add one.
		info := m.item(iconTag, "Tags", false, 0, func() {
			dialog.NewInformation("No tags", "You can add new tags while editing fields, in the Tags section.", a.win).Show()
		})
		tagBox = container.NewVBox(inset(info), widget.NewSeparator())
	}

	groups := container.NewVBox()
	for _, v := range a.vaults {
		m.addGroup(groups, v.Root, 0)
	}

	var trashRow fyne.CanvasObject
	trash := m.item(iconFor("trash", ""), "Trash", f.Kind == filterTrash, 0, func() { a.setFilter(Filter{Kind: filterTrash}) })
	if f.Kind == filterTrash {
		empty := newIconButton(iconMinus, func() { m.confirmEmptyTrash() })
		empty.Tip = "Empty Trash"
		trash.content = container.NewBorder(nil, nil, nil, empty, trash.content)
	}
	m.targets = append(m.targets, dropTarget{obj: trash, trash: true})
	trashRow = container.NewVBox(widget.NewSeparator(), inset(trash))

	m.inner.Objects = []fyne.CanvasObject{container.NewBorder(container.NewVBox(top, tagBox), trashRow, nil, nil, container.NewVScroll(groups))}
	m.inner.Refresh()
}

func (m *menuView) addGroup(box *fyne.Container, g *Group, depth int) {
	if g.Trash {
		return
	}
	a := m.a
	sel := a.filter.Kind == filterGroup && a.filter.Group == g
	icon := iconFor("folder-o", "")
	if !g.Expanded && len(g.Groups) > 0 {
		icon = iconFor("folder", "")
	}
	// A group with its own icon shows it, and the folder is the default, like in KeeWeb.
	if g.IconID != 48 && g.IconID != 49 {
		icon = entryIconRes(g.IconID, "")
	}
	row := m.item(icon, g.Title(), sel, float32(depth)*12, func() {
		// Two quick taps on a group open or close it. The rows are made again after a tap, so the menu keeps the time.
		now := time.Now()
		if m.lastGroup == g && now.Sub(m.lastTap) < 400*time.Millisecond && len(g.Groups) > 0 {
			m.lastGroup = nil
			g.Expanded = !g.Expanded
			m.refresh()
			return
		}
		m.lastGroup, m.lastTap = g, now
		a.setFilter(Filter{Kind: filterGroup, Group: g, Vault: g.Vault})
	})
	if sel {
		cog := newIconButton(theme.SettingsIcon(), nil)
		cog.OnTap = func() { m.groupMenu(g, cog) }
		row.content = container.NewBorder(nil, nil, nil, cog, row.content)
	}
	m.targets = append(m.targets, dropTarget{obj: row, group: g})
	if g.Parent != nil {
		row.OnDrag = func(e *fyne.DragEvent) { a.dragging(nil, g, g.Title(), e) }
		row.OnDragEnd = a.dropAt
	}
	box.Add(inset(row))
	if !g.Expanded {
		return
	}
	for _, c := range g.Groups {
		m.addGroup(box, c, depth+1)
	}
}

func (m *menuView) groupMenu(g *Group, anchor fyne.CanvasObject) { m.a.showGroupPanel(g) }

func (m *menuView) confirmEmptyTrash() {
	a := m.a
	d := dialog.NewConfirm("Empty Trash?", "You will not be able to put items back", func(ok bool) {
		if !ok {
			return
		}
		for _, v := range a.vaults {
			v.EmptyTrash()
		}
		a.selected = nil
		a.showDetails = false
		a.refreshAll()
	}, a.win)
	d.Show()
}

// colorsRow shows the Colors item, which swaps its title for the six color bookmarks on hover.
func (m *menuView) colorsRow() *tapRow {
	a := m.a
	// The Colors item stays active while one of the colors is chosen, with its icon in that color.
	colorsIcon := iconFor("bookmark-o", "")
	if a.filter.Kind == filterColor && a.filter.Color != "*" {
		colorsIcon = iconFor("bookmark", a.filter.Color)
	}
	title := m.item(colorsIcon, "Colors", a.filter.Kind == filterColor, 0, nil)
	opts := container.NewHBox(widget.NewIcon(iconFor("bookmark-o", "")))
	for _, c := range colorNames {
		c := c
		b := newIconButton(iconFor("bookmark-o", c), func() { a.setFilter(Filter{Kind: filterColor, Color: c}) })
		b.Pad = 2
		opts.Add(b)
	}
	opts.Hide()
	row := newTapRow(container.NewStack(title.content, opts), nil)
	row.MinHeight = menuItemHeight
	row.Pad = fyne.NewSize(9, 2)
	row.Selected = title.Selected
	row.SelName = ColorNameMenuSelected
	row.OnHover = func(in bool) {
		if a.isMobile() {
			return
		}
		if in {
			title.content.Hide()
			opts.Show()
		} else {
			title.content.Show()
			opts.Hide()
		}
	}
	row.OnTap = func() {
		if a.isMobile() {
			if opts.Visible() {
				title.content.Show()
				opts.Hide()
				a.setFilter(Filter{Kind: filterColor, Color: "*"})
			} else {
				title.content.Hide()
				opts.Show()
			}
			return
		}
		a.setFilter(Filter{Kind: filterColor, Color: "*"})
	}
	return row
}

// step selects the next or the previous item of the menu: All Items, Colors, the tags, the groups and Trash.
func (m *menuView) step(delta int) {
	a := m.a
	if !a.hasVaults() || a.panel != "" || !a.main.Visible() {
		return
	}
	items := []Filter{{Kind: filterAll}, {Kind: filterColor, Color: "*"}}
	seen := map[string]bool{}
	for _, v := range a.vaults {
		for _, t := range v.Tags() {
			if !seen[t] {
				seen[t] = true
				items = append(items, Filter{Kind: filterTag, Tag: t})
			}
		}
	}
	var walk func(g *Group)
	walk = func(g *Group) {
		if g.Trash {
			return
		}
		items = append(items, Filter{Kind: filterGroup, Group: g, Vault: g.Vault})
		if g.Expanded {
			for _, c := range g.Groups {
				walk(c)
			}
		}
	}
	for _, v := range a.vaults {
		walk(v.Root)
	}
	items = append(items, Filter{Kind: filterTrash})
	cur := 0
	for i, f := range items {
		if f == a.filter {
			cur = i
		}
	}
	next := cur + delta
	if next < 0 || next >= len(items) {
		return
	}
	a.setFilter(items[next])
}
