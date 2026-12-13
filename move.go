package main

import (
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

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

// MoveEntryToFile moves an entry into a group of another open file, like dragging it there in KeeWeb. The target file
// gets a copy of the entry and the source file forgets the original.
func MoveEntryToFile(e *Entry, g *Group) *Entry {
	if g == nil || e.Vault == g.Vault {
		return nil
	}
	c := g.Vault.AddEntry(g, "")
	c.Title, c.User, c.Password, c.URL, c.Notes = e.Title, e.User, e.Password, e.URL, e.Notes
	c.Tags = append([]string(nil), e.Tags...)
	c.Color, c.IconID = e.Color, e.IconID
	c.Created, c.Updated = e.Created, time.Now()
	c.Expires, c.Expiry = e.Expires, e.Expiry
	c.IgnoreIssues = e.IgnoreIssues
	c.Custom = append([]Field(nil), e.Custom...)
	c.Attach = append([]Attachment(nil), e.Attach...)
	// The fields that the app does not model and the history come along. The entry keeps the new id, because the old one
	// stays in the deleted objects of the first file. The history states point at the binaries of the first file, so they
	// lose those references.
	c.raw = e.raw.Clone()
	c.raw.UUID = c.uuid
	c.raw.PreviousParentGroup, c.raw.CustomIconUUID = nil, gokeepasslib.UUID{}
	for i := range c.raw.Histories {
		for j := range c.raw.Histories[i].Entries {
			c.raw.Histories[i].Entries[j].Binaries = nil
			c.raw.Histories[i].Entries[j].UUID = c.uuid
			c.raw.Histories[i].Entries[j].PreviousParentGroup = nil
			c.raw.Histories[i].Entries[j].CustomIconUUID = gokeepasslib.UUID{}
		}
	}
	c.History = e.History
	c.NewEntry = false
	c.captureState()
	e.Vault.Remove(e)
	g.Vault.setModified()
	return c
}
