package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// rect is a position and size in device independent pixels.
type rect struct{ X, Y, W, H float32 }

func rectOf(a *App, o fyne.CanvasObject) rect {
	p := fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
	s := o.Size()
	return rect{p.X, p.Y, s.Width, s.Height}
}

// layoutReport lists the pane rectangles and row heights, to compare them with the numbers measured in KeeWeb.
func layoutReport(a *App) map[string]any {
	out := map[string]any{
		"window":  rect{0, 0, a.win.Canvas().Size().Width, a.win.Canvas().Size().Height},
		"mobile":  a.isMobile(),
		"vaults":  len(a.vaults),
		"entries": len(a.list.entries),
	}
	if a.main.Visible() {
		out["menu"] = rectOf(a, a.menu.root)
		out["list"] = rectOf(a, a.list.root)
		out["details"] = rectOf(a, a.det.root)
	}
	out["footer"] = rectOf(a, a.foot.root)
	// The pitch of the rows: their height and the padding that the list puts between them.
	out["listItemHeight"] = a.list.list.CreateItem().MinSize().Height + theme.Padding()
	out["menuItemHeight"] = a.menu.item(iconTag, "Tag", false, 0, nil).MinSize().Height
	if a.selected != nil {
		out["selected"] = a.selected.Title
	}
	var titles []string
	users := map[string]string{}
	for _, e := range a.list.entries {
		titles = append(titles, e.Title)
		users[e.Title] = e.User
	}
	out["titles"] = titles
	out["users"] = users
	var files []map[string]any
	for _, v := range a.vaults {
		files = append(files, map[string]any{"name": v.Name, "modified": v.Modified, "syncing": v.syncing, "remote": v.Remote != nil, "rev": v.Rev})
	}
	out["files"] = files
	return out
}
