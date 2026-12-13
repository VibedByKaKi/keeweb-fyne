package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// dropTarget is a line of the menu that something can be dropped on: a group, or the trash.
type dropTarget struct {
	obj   fyne.CanvasObject
	group *Group
	trash bool
}

// dragState is what the pointer is carrying: an entry of the list or a group of the menu.
type dragState struct {
	entry *Entry
	group *Group
	pos   fyne.Position
	pop   *widget.PopUp
}

// dragging follows the pointer with a small label of what is dragged, like KeeWeb shows while an entry or a group is
// dragged to another group or to the trash.
func (a *App) dragging(entry *Entry, group *Group, title string, e *fyne.DragEvent) {
	if a.isMobile() {
		return
	}
	if a.drag == nil {
		bg := canvas.NewRectangle(theme.Color(theme.ColorNameMenuBackground))
		bg.StrokeColor = theme.Color(ColorNameMenuSelected)
		bg.StrokeWidth = 1
		bg.CornerRadius = 3
		label := newCLabel(title, theme.ColorNameForeground)
		label.Natural = true
		body := container.NewStack(bg, container.NewPadded(label))
		pop := widget.NewPopUp(body, a.win.Canvas())
		pop.Resize(body.MinSize())
		a.drag = &dragState{entry: entry, group: group, pop: pop}
		pop.ShowAtPosition(e.AbsolutePosition.Add(fyne.NewPos(12, 12)))
	}
	a.drag.pos = e.AbsolutePosition
	a.drag.pop.Move(e.AbsolutePosition.Add(fyne.NewPos(12, 12)))
}

// dropAt ends a drag: what was carried goes to the line of the menu under the pointer, if there is one.
func (a *App) dropAt() {
	st := a.drag
	a.drag = nil
	if st == nil {
		return
	}
	st.pop.Hide()
	for _, t := range a.menu.targets {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(t.obj)
		size := t.obj.Size()
		if st.pos.X < pos.X || st.pos.X > pos.X+size.Width || st.pos.Y < pos.Y || st.pos.Y > pos.Y+size.Height {
			continue
		}
		switch {
		case st.entry != nil && t.trash:
			if !st.entry.Group.Trash {
				st.entry.Vault.Delete(st.entry)
				if a.selected == st.entry {
					a.selected, a.showDetails = nil, false
				}
			}
		case st.entry != nil && t.group != nil && st.entry.Vault != t.group.Vault:
			moved := MoveEntryToFile(st.entry, t.group)
			if a.selected == st.entry {
				a.selected, a.showDetails = moved, moved != nil
			}
		case st.entry != nil && t.group != nil:
			st.entry.Vault.MoveEntry(st.entry, t.group)
		case st.group != nil && t.trash:
			if !st.group.Trash {
				st.group.Vault.TrashGroup(st.group)
			}
		case st.group != nil && t.group != nil:
			st.group.Vault.MoveGroup(st.group, t.group)
		}
		a.refreshAll()
		return
	}
}
