package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// groupPanel is the Group page that KeeWeb shows from the cog of the selected group: the name, the search flag, the
// icon and the button that deletes the group with its entries.
type groupPanel struct {
	a    *App
	root *fyne.Container
	g    *Group
}

func newGroupPanel(a *App) *groupPanel {
	p := &groupPanel{a: a, root: container.NewStack()}
	p.root.Hide()
	return p
}

// groupIcons are the icons the panel offers, as KeePass icon ids.
var groupIcons = []int{48, 0, 1, 2, 3, 23, 19, 18, 33, 62, 43}

func (a *App) showGroupPanel(g *Group) {
	a.group.g = g
	a.panel = "group"
	a.group.refresh()
	a.updateScreens()
}

func (p *groupPanel) close() {
	p.a.panel = ""
	p.a.refreshAll()
}

func (p *groupPanel) refresh() {
	a, g := p.a, p.g
	if g == nil {
		return
	}
	readonly := g.Trash
	back := newTapRow(container.NewHBox(widget.NewLabel("return to app"), widget.NewIcon(theme.NavigateBackIcon())), p.close)
	back.MinHeight = 36

	name := newBlurEntry()
	name.SetText(g.Name)
	name.OnChanged = func(s string) {
		if g.Name == s {
			return
		}
		g.Name, g.Modified = s, time.Now()
		if g.Parent == nil {
			g.Vault.Name = s
		}
		g.Vault.setModified()
		a.menu.refresh()
		a.foot.refresh()
	}
	name.OnSubmitted = func(string) { p.close() }
	if readonly {
		name.Disable()
	}
	search := widget.NewCheck("Enable searching entries in this group", func(v bool) {
		g.NoSearch = !v
		g.Vault.setModified()
		g.Modified = time.Now()
		a.foot.refresh()
	})
	search.SetChecked(!g.NoSearch)
	if readonly {
		search.Disable()
	}

	icons := container.NewGridWrap(fyne.NewSize(40, 40))
	for _, id := range groupIcons {
		id := id
		b := newIconButton(entryIconRes(id, ""), func() {
			g.IconID, g.Modified = id, time.Now()
			g.Vault.setModified()
			a.menu.refresh()
			a.foot.refresh()
			p.refresh()
		})
		b.IconPx = 22
		b.W, b.H = 40, 40
		if g.IconID == id || (g.IconID == 0 && id == 48) {
			b.Selected = true
		}
		icons.Add(b)
	}

	form := container.NewVBox(
		widget.NewLabelWithStyle("Group", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Name:"), name,
		search,
		widget.NewLabel("Icon:"), icons,
	)
	content := container.New(layout.NewCustomPaddedLayout(12, 12, 18, 18), container.NewVScroll(form))
	var bottom fyne.CanvasObject = layout.NewSpacer()
	if !readonly && g.Parent != nil {
		del := newIconButton(theme.DeleteIcon(), func() { p.deleteGroup() })
		del.W, del.H = 39, 42
		bottom = container.NewHBox(del, muted("Delete group with all entries"))
	}
	p.root.Objects = []fyne.CanvasObject{container.NewBorder(container.NewVBox(back, widget.NewSeparator()), container.New(layout.NewCustomPaddedLayout(0, 6, 18, 0), bottom), nil, nil, content)}
	p.root.Refresh()
	if g.Name == "" {
		a.win.Canvas().Focus(name)
	}
}

func (p *groupPanel) deleteGroup() {
	a, g := p.a, p.g
	if g == nil || g.Parent == nil {
		return
	}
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
	a.panel = ""
	a.setFilter(Filter{Kind: filterGroup, Group: parent, Vault: parent.Vault})
	a.refreshAll()
}
