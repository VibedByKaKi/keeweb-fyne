package main

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// groupPanel is the Group page that KeeWeb shows from the cog of the selected group: the name, the search flag, the
// icon and the button that deletes the group with its entries.
type groupPanel struct {
	a         *App
	root      *fyne.Container
	g         *Group
	showIcons bool
	// tag is the tag that the page shows in place of a group.
	tag string
}

func newGroupPanel(a *App) *groupPanel {
	p := &groupPanel{a: a, root: container.NewStack()}
	p.root.Hide()
	return p
}

// groupIcons are the icons the panel offers, as KeePass icon ids: all of them, like KeeWeb.
var groupIcons = allIconIDs()

func (a *App) showGroupPanel(g *Group) {
	a.group.g, a.group.tag = g, ""
	a.panel = "group"
	a.group.refresh()
	a.menu.refresh()
	a.updateScreens()
}

func (p *groupPanel) close() {
	p.a.panel = ""
	p.a.refreshAll()
	p.a.main.Refresh()
}

func (p *groupPanel) refresh() {
	a, g := p.a, p.g
	if p.tag != "" {
		p.refreshTag()
		return
	}
	if g == nil {
		return
	}
	readonly := g.Trash
	back := newTapRow(container.NewHBox(widget.NewLabel("return to app"), widget.NewIcon(iconBackCircle)), p.close)

	name := newBlurEntry()
	name.SetText(g.Title())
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
	// The top group is the file itself, so its name is the name of the file and is changed in the file settings.
	if readonly || g.Parent == nil {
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

	var iconPart fyne.CanvasObject
	current := newIconButton(entryIconRes(g.IconID, ""), func() {
		p.showIcons = !p.showIcons
		p.refresh()
	})
	current.IconPx = 40
	current.W, current.H = 56, 56
	if p.showIcons && !readonly {
		icons := container.NewGridWrap(fyne.NewSize(44, 44))
		for _, id := range groupIcons {
			id := id
			b := newIconButton(entryIconRes(id, ""), func() {
				g.IconID, g.Modified = id, time.Now()
				g.Vault.setModified()
				p.showIcons = false
				a.menu.refresh()
				a.foot.refresh()
				p.refresh()
			})
			b.IconPx = 24
			b.W, b.H = 44, 44
			b.Selected = g.IconID == id
			icons.Add(b)
		}
		iconPart = container.NewVBox(container.NewHBox(current), icons)
	} else {
		iconPart = container.NewHBox(current)
	}

	title := newCLabel("Group", theme.ColorNameForeground)
	title.SetSize(2.0)
	title.SetStyle(fyne.TextStyle{Bold: true})
	title.Natural = true
	head := container.NewBorder(nil, nil, title, back, nil)
	bold := func(s string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	form := container.NewVBox(bold("Name:"), a.sixty(name), search, bold("Icon:"), iconPart)
	if g.Parent == nil {
		form = container.NewVBox(bold("Name:"), a.sixty(name), bold("Icon:"), iconPart)
	}
	content := container.New(layout.NewCustomPaddedLayout(0, 12, 18, 18), container.NewVScroll(form))
	var bottom fyne.CanvasObject = layout.NewSpacer()
	if !readonly && g.Parent != nil {
		del := newIconButton(theme.DeleteIcon(), func() { p.deleteGroup() })
		del.W, del.H = 39, 42
		bottom = container.NewHBox(del)
	}
	p.root.Objects = []fyne.CanvasObject{container.NewBorder(container.New(layout.NewCustomPaddedLayout(10, 10, 18, 18), head), container.New(layout.NewCustomPaddedLayout(0, 6, 18, 0), bottom), nil, nil, content)}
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
	v := g.Vault
	for i, c := range parent.Groups {
		if c == g {
			parent.Groups = append(parent.Groups[:i:i], parent.Groups[i+1:]...)
			break
		}
	}
	if v.TrashEnabled() && !g.Trash {
		// KeeWeb moves the group with its entries into the recycle bin.
		t := v.ensureTrash()
		g.Parent = t
		t.Groups = append(t.Groups, g)
		markTrash(g)
		g.Modified = time.Now()
	} else {
		v.forgetGroup(g)
	}
	v.setModified()
	a.panel = ""
	a.setFilter(Filter{Kind: filterGroup, Group: parent, Vault: parent.Vault})
	a.refreshAll()
}

// allIconIDs lists the ids of every icon of the set.
func allIconIDs() []int {
	ids := make([]int, len(entryIconSet))
	for i := range ids {
		ids[i] = i
	}
	return ids
}

// showTagPanel opens the Tag page: the name of a tag, which can be changed, and a button that removes the tag.
func (a *App) showTagPanel(tag string) {
	a.group.g, a.group.tag = nil, tag
	a.panel = "group"
	a.group.refresh()
	a.updateScreens()
}

func (p *groupPanel) refreshTag() {
	tag := p.tag
	back := newTapRow(container.NewHBox(widget.NewLabel("return to app"), widget.NewIcon(iconBackCircle)), p.close)
	name := newBlurEntry()
	name.SetText(tag)
	rename := widget.NewButton("Rename", func() { p.renameTag(strings.TrimSpace(name.Text)) })
	name.OnSubmitted = func(string) { p.renameTag(strings.TrimSpace(name.Text)) }
	title := newCLabel("Tag", theme.ColorNameForeground)
	title.SetSize(2.0)
	title.SetStyle(fyne.TextStyle{Bold: true})
	title.Natural = true
	head := container.NewBorder(nil, nil, title, back, nil)
	form := container.NewVBox(widget.NewLabelWithStyle("Name:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), p.a.sixty(name), rename)
	content := container.New(layout.NewCustomPaddedLayout(0, 12, 18, 18), container.NewVScroll(form))
	del := newIconButton(theme.DeleteIcon(), func() { p.removeTag() })
	del.W, del.H = 39, 42
	p.root.Objects = []fyne.CanvasObject{container.NewBorder(container.New(layout.NewCustomPaddedLayout(10, 10, 18, 18), head), container.New(layout.NewCustomPaddedLayout(0, 6, 18, 0), container.NewHBox(del)), nil, nil, content)}
	p.root.Refresh()
}

// renameTag gives the tag a new name on every entry.
func (p *groupPanel) renameTag(name string) {
	a, old := p.a, p.tag
	if name == "" || name == old {
		return
	}
	if strings.ContainsAny(name, ",;:") {
		dialog.NewInformation("Bad name", "Tag name cannot contain characters `,`, `;`, `:`. Please remove them.", a.win).Show()
		return
	}
	for _, v := range a.vaults {
		for _, t := range v.Tags() {
			if t == name {
				dialog.NewInformation("Tag already exists", "Tag with this name already exists. Please choose another name.", a.win).Show()
				return
			}
		}
	}
	for _, v := range a.vaults {
		changed := false
		for _, e := range v.AllEntries() {
			for i, t := range e.Tags {
				if t == old {
					e.pushHistory()
					e.Tags[i] = name
					e.Updated = time.Now()
					changed = true
				}
			}
		}
		if changed {
			v.setModified()
		}
	}
	p.tag = name
	a.filter = Filter{Kind: filterTag, Tag: name}
	a.refreshAll()
	p.refresh()
}

// removeTag takes the tag off every entry, after a question.
func (p *groupPanel) removeTag() {
	a, tag := p.a, p.tag
	dialog.NewCustomConfirm("Remove tag from all entries?", "Yes", "No",
		wrapLabel("This tag will be removed from all entries. There will be no easy way to put it back."), func(ok bool) {
			if !ok {
				return
			}
			for _, v := range a.vaults {
				changed := false
				for _, e := range v.AllEntries() {
					var keep []string
					for _, t := range e.Tags {
						if t != tag {
							keep = append(keep, t)
						}
					}
					if len(keep) != len(e.Tags) {
						e.pushHistory()
						e.Tags = keep
						e.Updated = time.Now()
						changed = true
					}
				}
				if changed {
					v.setModified()
				}
			}
			a.panel = ""
			a.setFilter(Filter{Kind: filterAll})
			a.refreshAll()
		}, a.win).Show()
}
