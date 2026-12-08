package main

import (
	"errors"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

// deletedAt remembers entries and groups that were removed for good, so a merge does not bring them back.
func (v *Vault) forget(id gokeepasslib.UUID) {
	if v.deleted == nil {
		v.deleted = map[gokeepasslib.UUID]time.Time{}
	}
	v.deleted[id] = time.Now()
}

func (v *Vault) deletedObjects() []gokeepasslib.DeletedObjectData {
	var out []gokeepasslib.DeletedObjectData
	for id, at := range v.deleted {
		t := w.Now()
		t.Time = at
		out = append(out, gokeepasslib.DeletedObjectData{UUID: id, DeletionTime: &t})
	}
	return out
}

func (v *Vault) readDeleted() {
	v.deleted = map[gokeepasslib.UUID]time.Time{}
	for _, d := range v.db.Content.Root.DeletedObjects {
		v.deleted[d.UUID] = timeOf(d.DeletionTime)
	}
}

func (v *Vault) index() (map[gokeepasslib.UUID]*Group, map[gokeepasslib.UUID]*Entry) {
	groups := map[gokeepasslib.UUID]*Group{}
	entries := map[gokeepasslib.UUID]*Entry{}
	var walk func(g *Group)
	walk = func(g *Group) {
		groups[g.uuid] = g
		for _, e := range g.Entries {
			entries[e.uuid] = e
		}
		for _, c := range g.Groups {
			walk(c)
		}
	}
	walk(v.Root)
	return groups, entries
}

func removeEntry(e *Entry) {
	g := e.Group
	for i, x := range g.Entries {
		if x == e {
			g.Entries = append(g.Entries[:i:i], g.Entries[i+1:]...)
			return
		}
	}
}

func removeGroup(g *Group) {
	p := g.Parent
	if p == nil {
		return
	}
	for i, x := range p.Groups {
		if x == g {
			p.Groups = append(p.Groups[:i:i], p.Groups[i+1:]...)
			return
		}
	}
}

// Merge brings the changes of another copy of the same file into v, as KeeWeb does when a sync finds that the
// file changed on the server. The newer change of an entry wins, entries that exist on one side only are kept
// unless the other side deleted them, and deletions are applied when the entry was not edited after them.
// It reports whether v changed.
func (v *Vault) Merge(remote *Vault) bool {
	changed := false
	lg, le := v.index()
	rg, re := remote.index()

	for id, at := range remote.deleted {
		if v.deleted == nil {
			v.deleted = map[gokeepasslib.UUID]time.Time{}
		}
		if _, ok := v.deleted[id]; !ok {
			v.deleted[id] = at
		}
		if e, ok := le[id]; ok && !e.Updated.After(at) {
			removeEntry(e)
			delete(le, id)
			changed = true
		}
	}

	// Groups of the remote copy that are missing here, parents first.
	var addGroups func(g *Group)
	addGroups = func(g *Group) {
		for _, c := range g.Groups {
			if _, gone := v.deleted[c.uuid]; !gone {
				if lgrp, ok := lg[c.uuid]; ok {
					if c.Modified.After(lgrp.Modified) && lgrp.Name != c.Name {
						lgrp.Name, lgrp.Modified = c.Name, c.Modified
						changed = true
					}
				} else if parent, ok := lg[g.uuid]; ok {
					n := &Group{raw: c.raw, uuid: c.uuid, Vault: v, Parent: parent, Name: c.Name, IconID: c.IconID,
						Created: c.Created, Modified: c.Modified, Expanded: c.Expanded, Trash: c.Trash}
					parent.Groups = append(parent.Groups, n)
					lg[n.uuid] = n
					changed = true
				}
			}
			addGroups(c)
		}
	}
	addGroups(remote.Root)
	if remote.Trash != nil && v.Trash == nil {
		if g, ok := lg[remote.Trash.uuid]; ok {
			v.Trash = g
			markTrash(g)
		}
	}

	for id, r := range re {
		target, ok := lg[r.Group.uuid]
		if !ok {
			target = v.Root
		}
		if l, ok := le[id]; ok {
			if r.Updated.After(l.Updated) {
				moved := l.Group != target
				copyEntry(l, r)
				if moved {
					removeEntry(l)
					l.Group = target
					target.Entries = append(target.Entries, l)
				}
				changed = true
			}
			continue
		}
		if _, gone := v.deleted[id]; gone {
			continue
		}
		n := &Entry{}
		copyEntry(n, r)
		n.Vault, n.Group = v, target
		target.Entries = append(target.Entries, n)
		le[id] = n
		changed = true
	}
	_ = rg
	return changed
}

func copyEntry(dst, src *Entry) {
	vault, group := dst.Vault, dst.Group
	*dst = *src
	dst.Tags = append([]string(nil), src.Tags...)
	dst.Custom = append([]Field(nil), src.Custom...)
	dst.Attach = append([]Attachment(nil), src.Attach...)
	dst.Vault, dst.Group = vault, group
	dst.NewEntry = false
}

// replaceFrom takes the whole content of another copy, when this copy has no changes of its own.
func (v *Vault) replaceFrom(o *Vault) {
	v.db = o.db
	v.Root = o.Root
	v.Trash = o.Trash
	v.deleted = o.deleted
	var rebind func(g *Group)
	rebind = func(g *Group) {
		g.Vault = v
		for _, e := range g.Entries {
			e.Vault = v
		}
		for _, c := range g.Groups {
			rebind(c)
		}
	}
	rebind(v.Root)
	v.Name = o.Name
}

// Sync uploads the file, merging first when it changed on the server. With nothing to upload it only pulls.
func (v *Vault) Sync() error {
	if v.Remote == nil {
		return errors.New("the file has no server")
	}
	for attempt := 0; attempt < 4; attempt++ {
		if !v.Modified && v.Rev != "" {
			cur, err := v.Remote.Stat()
			if err != nil {
				return err
			}
			if cur == v.Rev {
				return nil
			}
			return v.pull()
		}
		data, err := v.Encode()
		if err != nil {
			return err
		}
		rev, err := v.Remote.Save(data, v.Rev)
		if err == nil {
			v.Rev, v.Modified, v.Created = rev, false, false
			return nil
		}
		if !errors.Is(err, errRevConflict) {
			return err
		}
		if err := v.mergeRemote(); err != nil {
			return err
		}
	}
	return errRevConflict
}

func (v *Vault) fetch() (*Vault, string, error) {
	data, rev, err := v.Remote.Load()
	if err != nil {
		return nil, "", err
	}
	remote, err := OpenVault(v.Name, v.Path, data, v.Password, v.KeyFile)
	return remote, rev, err
}

// mergeRemote merges the server copy into this one and adopts its revision, so the next upload can succeed.
func (v *Vault) mergeRemote() error {
	remote, rev, err := v.fetch()
	if err != nil {
		return err
	}
	v.Merge(remote)
	v.Rev = rev
	v.Modified = true
	return nil
}

// pull replaces this copy with the server copy, when it has no changes of its own.
func (v *Vault) pull() error {
	remote, rev, err := v.fetch()
	if err != nil {
		return err
	}
	v.replaceFrom(remote)
	v.Rev = rev
	return nil
}
