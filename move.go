package main

import "time"

// MoveEntry puts an entry into another group of its file. A group in the trash is a place like any other, so an entry
// that is dropped there stays in the file and one that is dropped out of it is restored.
func (v *Vault) MoveEntry(e *Entry, g *Group) bool {
	if g == nil || g.Vault != v || e.Vault != v || e.Group == g {
		return false
	}
	removeEntry(e)
	e.Group = g
	e.Updated = time.Now()
	g.Entries = append(g.Entries, e)
	v.setModified()
	return true
}

// within tells whether g is the group or one of the groups under it.
func (g *Group) within(top *Group) bool {
	for x := g; x != nil; x = x.Parent {
		if x == top {
			return true
		}
	}
	return false
}

// MoveGroup puts a group, with what is in it, under another group. The top group does not move, and a group cannot go
// into itself.
func (v *Vault) MoveGroup(g, parent *Group) bool {
	if g == nil || parent == nil || g.Parent == nil || g.Vault != v || parent.Vault != v || parent.within(g) || g.Parent == parent {
		return false
	}
	old := g.Parent
	for i, c := range old.Groups {
		if c == g {
			old.Groups = append(old.Groups[:i:i], old.Groups[i+1:]...)
			break
		}
	}
	g.Parent = parent
	parent.Groups = append(parent.Groups, g)
	setTrash(g, parent.Trash)
	g.Modified = time.Now()
	v.setModified()
	return true
}

// setTrash marks a group and what is under it as being in the trash, or not.
func setTrash(g *Group, in bool) {
	g.Trash = in
	for _, c := range g.Groups {
		setTrash(c, in)
	}
}

// TrashGroup moves a group with its entries into the recycle bin, or removes it when the file has none or the group is
// already there.
func (v *Vault) TrashGroup(g *Group) {
	if g.Parent == nil {
		return
	}
	if v.TrashEnabled() && !g.Trash {
		t := v.ensureTrash()
		v.MoveGroup(g, t)
		return
	}
	old := g.Parent
	for i, c := range old.Groups {
		if c == g {
			old.Groups = append(old.Groups[:i:i], old.Groups[i+1:]...)
			break
		}
	}
	v.forgetGroup(g)
	v.setModified()
}
