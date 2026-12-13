package main

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// tableColumn is a column of the table view of the list, like in KeeWeb.
type tableColumn struct {
	Val, Name string
	Default   bool
	// Sort is the sort order a click on the header gives, or "" when the column has none.
	Sort string
}

var tableColumns = []tableColumn{
	{"title", "Title", true, "title"},
	{"user", "User", true, "user"},
	{"url", "Website", true, "website"},
	{"tags", "Tags", true, ""},
	{"notes", "Notes", true, ""},
	{"groupName", "Group", false, ""},
	{"fileName", "File", false, ""},
}

// tableMode tells whether the list is a table: a setting that a phone ignores, like KeeWeb.
func (l *listView) tableMode() bool {
	return l.a.fa.Preferences().Bool("tableView") && !l.a.isMobile()
}

// enabledColumns are the columns that the user chose, in the order of the table.
func (a *App) enabledColumns() []tableColumn {
	prefs := a.fa.Preferences()
	chosen := map[string]bool{}
	if s := prefs.String("tableColumns"); s != "" {
		// "-" is the choice of no column at all, which differs from no choice yet.
		for _, v := range strings.Split(s, ",") {
			chosen[v] = true
		}
	} else {
		for _, c := range tableColumns {
			chosen[c.Val] = c.Default
		}
	}
	var out []tableColumn
	for _, c := range tableColumns {
		if chosen[c.Val] {
			out = append(out, c)
		}
	}
	return out
}

func (a *App) setColumn(val string, on bool) {
	chosen := map[string]bool{}
	for _, c := range a.enabledColumns() {
		chosen[c.Val] = true
	}
	chosen[val] = on
	var vals []string
	for _, c := range tableColumns {
		if chosen[c.Val] {
			vals = append(vals, c.Val)
		}
	}
	saved := strings.Join(vals, ",")
	if saved == "" {
		saved = "-"
	}
	a.fa.Preferences().SetString("tableColumns", saved)
}

// cellText is what a column shows for an entry.
func cellText(e *Entry, val string) string {
	switch val {
	case "title":
		if e.Title == "" {
			return "(no title)"
		}
		return e.Title
	case "user":
		return e.User
	case "url":
		return e.URL
	case "tags":
		return strings.Join(e.Tags, ", ")
	case "notes":
		return strings.Split(e.Notes, "\n")[0]
	case "groupName":
		return e.Group.Title()
	case "fileName":
		return e.Vault.Name
	}
	return ""
}

// buildTable makes the table of the table view and its header row.
func (l *listView) buildTable() {
	a := l.a
	l.table = widget.NewTableWithHeaders(
		func() (int, int) { return len(l.entries), 1 + len(a.enabledColumns()) },
		func() fyne.CanvasObject {
			bg := canvas.NewRectangle(color.Transparent)
			return container.NewStack(bg, newCLabel("", theme.ColorNameForeground), container.NewCenter(sized(14, 14, widget.NewIcon(entryIconRes(0, "")))))
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			st := o.(*fyne.Container)
			bg, label, iconBox := st.Objects[0].(*canvas.Rectangle), st.Objects[1].(*clabel), st.Objects[2].(*fyne.Container)
			icon := iconBox.Objects[0].(*fyne.Container).Objects[0].(*widget.Icon)
			if id.Row >= len(l.entries) {
				return
			}
			e := l.entries[id.Row]
			sel := a.selected == e
			bg.FillColor = color.Transparent
			label.SetColorName(theme.ColorNameForeground)
			if sel {
				bg.FillColor = theme.Color(ColorNameListSelected)
				label.SetColorName(theme.ColorNameForegroundOnPrimary)
			}
			bg.Refresh()
			if id.Col == 0 {
				iconBox.Show()
				label.Hide()
				icon.SetResource(entryIconRes(e.IconID, e.Color))
				return
			}
			iconBox.Hide()
			label.Show()
			cols := a.enabledColumns()
			if id.Col-1 < len(cols) {
				val := cols[id.Col-1].Val
				label.SetText(cellText(e, val))
				label.SetStyle(fyne.TextStyle{Strikethrough: val == "title" && e.Expired()})
			}
		})
	l.table.ShowHeaderColumn = false
	l.table.HideSeparators = true
	l.table.CreateHeader = func() fyne.CanvasObject {
		return newTapRow(newCLabel("", theme.ColorNameForeground), nil)
	}
	l.table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		row := o.(*tapRow)
		label := row.content.(*clabel)
		if id.Row != -1 {
			return
		}
		cols := a.enabledColumns()
		label.SetStyle(fyne.TextStyle{Bold: true})
		if id.Col == 0 {
			// The first header holds the menu of the columns.
			label.SetText("···")
			row.OnTap = func() { l.columnsMenu(row) }
			return
		}
		col := cols[id.Col-1]
		text := col.Name
		if col.Sort != "" && strings.TrimPrefix(a.sortBy, "-") == col.Sort {
			if strings.HasPrefix(a.sortBy, "-") {
				text += " ↓"
			} else {
				text += " ↑"
			}
		}
		label.SetText(text)
		row.OnTap = func() {
			if col.Sort == "" {
				return
			}
			if a.sortBy == col.Sort {
				a.sortBy = "-" + col.Sort
			} else {
				a.sortBy = col.Sort
			}
			a.fa.Preferences().SetString("sort", a.sortBy)
			l.refresh()
		}
	}
	l.table.OnSelected = func(id widget.TableCellID) {
		if l.silent || id.Row < 0 || id.Row >= len(l.entries) {
			return
		}
		l.a.selectEntry(l.entries[id.Row])
	}
}

// layoutTable sizes the columns to the width of the list.
func (l *listView) layoutTable(width float32) {
	cols := l.a.enabledColumns()
	if len(cols) == 0 {
		return
	}
	l.table.SetColumnWidth(0, 32)
	w := fyne.Max(90, (width-32)/float32(len(cols)))
	for i := range cols {
		l.table.SetColumnWidth(i+1, w)
	}
	l.table.SetRowHeight(-1, 30)
	for i := range l.entries {
		l.table.SetRowHeight(i, 30)
	}
}

// columnsMenu is the menu of the columns, from the header of the table.
func (l *listView) columnsMenu(anchor fyne.CanvasObject) {
	a := l.a
	on := map[string]bool{}
	for _, c := range a.enabledColumns() {
		on[c.Val] = true
	}
	var rows []popupRow
	for _, c := range tableColumns {
		c := c
		rows = append(rows, popupRow{Icon: widget.NewIcon(theme.ListIcon()), Text: c.Name, Checked: on[c.Val], Action: func() {
			a.setColumn(c.Val, !on[c.Val])
			l.refresh()
		}})
	}
	a.showDropdown(anchor, rows)
}
