package main

import (
	"time"

	"image/color"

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
			tags.Add(inset(m.item(iconTag, t, f.Kind == filterTag && f.Tag == t, 0, func() { a.setFilter(Filter{Kind: filterTag, Tag: t}) })))
		}
	}
	var tagBox fyne.CanvasObject
	if len(seen) > 0 {
		sc := container.NewVScroll(tags)
		h := float32(len(seen)) * menuItemHeight
		if h > 216 {
			h = 216
		}
		sc.SetMinSize(fyne.NewSize(0, h))
		tagBox = container.NewVBox(sc, widget.NewSeparator())
	} else {
		tagBox = container.NewVBox()
	}

	groups := container.NewVBox()
	for _, v := range a.vaults {
		m.addGroup(groups, v.Root, 0)
	}

	var trashRow fyne.CanvasObject
	trash := m.item(iconFor("trash", ""), "Trash", f.Kind == filterTrash, 0, func() { a.setFilter(Filter{Kind: filterTrash}) })
	if f.Kind == filterTrash {
		empty := newIconButton(iconMinus, func() { m.confirmEmptyTrash() })
		trash.content = container.NewBorder(nil, nil, nil, empty, trash.content)
	}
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
	row := m.item(icon, g.Name, sel, float32(depth)*12, func() {
		a.setFilter(Filter{Kind: filterGroup, Group: g, Vault: g.Vault})
	})
	row.OnDouble = func() {
		if len(g.Groups) > 0 {
			g.Expanded = !g.Expanded
			m.refresh()
		}
	}
	if sel {
		cog := newIconButton(theme.SettingsIcon(), nil)
		cog.OnTap = func() { m.groupMenu(g, cog) }
		row.content = container.NewBorder(nil, nil, nil, cog, row.content)
	}
	box.Add(inset(row))
	if !g.Expanded {
		return
	}
	for _, c := range g.Groups {
		m.addGroup(box, c, depth+1)
	}
}

func (m *menuView) groupMenu(g *Group, anchor fyne.CanvasObject) {
	a := m.a
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("Add group", func() {
			a.promptText("Add group", "Name", "", func(name string) {
				if name == "" {
					return
				}
				n := g.Vault.AddGroup(g, name)
				a.setFilter(Filter{Kind: filterGroup, Group: n, Vault: g.Vault})
				a.foot.refresh()
			})
		}),
		fyne.NewMenuItem("Rename", func() {
			a.promptText("Rename group", "Name", g.Name, func(name string) {
				if name == "" {
					return
				}
				g.Name = name
				g.Modified = time.Now()
				g.Vault.setModified()
				if g.Parent == nil {
					g.Vault.Name = name
				}
				a.refreshAll()
			})
		}),
	}
	if g.Parent != nil {
		items = append(items, fyne.NewMenuItem("Delete", func() {
			parent := g.Parent
			for i, c := range parent.Groups {
				if c == g {
					parent.Groups = append(parent.Groups[:i:i], parent.Groups[i+1:]...)
					break
				}
			}
			moveEntriesToTrash(g)
			g.Vault.forgetGroupIDs(g)
			g.Vault.setModified()
			a.setFilter(Filter{Kind: filterGroup, Group: parent, Vault: parent.Vault})
			a.foot.refresh()
		}))
	}
	widget.ShowPopUpMenuAtRelativePosition(fyne.NewMenu("", items...), a.win.Canvas(), fyne.NewPos(0, anchor.Size().Height), anchor)
}

func moveEntriesToTrash(g *Group) {
	for _, e := range append([]*Entry(nil), g.Entries...) {
		g.Vault.Delete(e)
	}
	for _, c := range g.Groups {
		moveEntriesToTrash(c)
	}
}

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
	title := m.item(iconFor("bookmark-o", ""), "Colors", a.filter.Kind == filterColor && a.filter.Color == "*", 0, nil)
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
