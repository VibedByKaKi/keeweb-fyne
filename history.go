package main

import (
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

// entryState is what the history of an entry keeps of it.
type entryState struct {
	Title, User, Password, URL, Notes string
	Tags                              []string
	Color                             string
	IconID                            int
	Custom                            []Field
	Updated                           time.Time
	Expires                           bool
	Expiry                            time.Time
}

func (e *Entry) state() entryState {
	return entryState{
		Title: e.Title, User: e.User, Password: e.Password, URL: e.URL, Notes: e.Notes,
		Tags: append([]string(nil), e.Tags...), Color: e.Color, IconID: e.IconID,
		Custom: append([]Field(nil), e.Custom...), Updated: e.Updated, Expires: e.Expires, Expiry: e.Expiry,
	}
}

// captureState remembers the state that history will keep when the entry is next changed.
func (e *Entry) captureState() {
	s := e.state()
	e.snap = &s
	e.histPushed = false
}

// saved marks the vault as saved, and its entries start a new history.
func (v *Vault) saved() {
	v.Modified = false
	for _, e := range v.AllEntries() {
		e.NewEntry = false
		e.captureState()
	}
}

// maxHistory is the number of states to keep for an entry: 0 keeps none, and a negative number keeps all of them.
func (v *Vault) maxHistory() int {
	if v.db.Content.Meta == nil {
		return 10
	}
	return int(v.db.Content.Meta.HistoryMaxItems)
}

// stateEntry makes the entry of a state, the way it is stored in a file.
func (e *Entry) stateEntry(s entryState) gokeepasslib.Entry {
	h := e.raw.Clone()
	h.Histories = nil
	h.UUID = e.uuid
	var keep []gokeepasslib.ValueData
	for _, kv := range h.Values {
		if builtinKeys[kv.Key] {
			keep = append(keep, kv)
		}
	}
	h.Values = keep
	e.setValue(&h, "Title", s.Title, false)
	e.setValue(&h, "UserName", s.User, false)
	e.setValue(&h, "Password", s.Password, true)
	e.setValue(&h, "URL", s.URL, false)
	e.setValue(&h, "Notes", s.Notes, false)
	for _, f := range s.Custom {
		v := gokeepasslib.V{Content: f.Value}
		if f.Protected {
			v.Protected = w.NewBoolWrapper(true)
		}
		h.Values = append(h.Values, gokeepasslib.ValueData{Key: f.Key, Value: v})
	}
	h.Tags = ""
	for i, t := range s.Tags {
		if i > 0 {
			h.Tags += ";"
		}
		h.Tags += t
	}
	h.IconID = int64(s.IconID)
	mod := w.Now()
	mod.Time = s.Updated
	h.Times.LastModificationTime = &mod
	h.Times.Expires = w.NewBoolWrapper(s.Expires)
	if s.Expires {
		t := w.Now()
		t.Time = s.Expiry
		h.Times.ExpiryTime = &t
	}
	return h
}

// appendHistory adds a state to the history, within the limit of the file.
func (e *Entry) appendHistory(s entryState) {
	limit := e.Vault.maxHistory()
	if limit == 0 {
		return
	}
	if len(e.raw.Histories) == 0 {
		e.raw.Histories = append(e.raw.Histories, gokeepasslib.History{})
	}
	h := &e.raw.Histories[0]
	h.Entries = append(h.Entries, e.stateEntry(s))
	if limit > 0 && len(h.Entries) > limit {
		h.Entries = h.Entries[len(h.Entries)-limit:]
	}
	// The size limit of the file counts the text of the fields.
	if max := e.Vault.maxHistorySize(); max > 0 {
		for len(h.Entries) > 1 && entriesSize(h.Entries) > max {
			h.Entries = h.Entries[1:]
		}
	}
	e.History = historyCount(e.raw)
}

// pushHistory adds the state from before the first change to the history, like KeeWeb does once per save.
func (e *Entry) pushHistory() {
	if e.histPushed || e.snap == nil {
		return
	}
	e.histPushed = true
	e.appendHistory(*e.snap)
}

// states lists the saved states, newest first.
func (e *Entry) states() []gokeepasslib.Entry {
	var out []gokeepasslib.Entry
	for i := len(e.raw.Histories) - 1; i >= 0; i-- {
		for j := len(e.raw.Histories[i].Entries) - 1; j >= 0; j-- {
			out = append(out, e.raw.Histories[i].Entries[j])
		}
	}
	return out
}

// deleteState removes one of the saved states.
func (e *Entry) deleteState(h gokeepasslib.Entry) {
	gone := false
	for i := range e.raw.Histories {
		var keep []gokeepasslib.Entry
		for _, x := range e.raw.Histories[i].Entries {
			// Only one state goes, even when another one looks the same.
			if !gone && timeOf(x.Times.LastModificationTime).Equal(timeOf(h.Times.LastModificationTime)) && x.GetTitle() == h.GetTitle() && x.GetPassword() == h.GetPassword() {
				gone = true
				continue
			}
			keep = append(keep, x)
		}
		e.raw.Histories[i].Entries = keep
	}
	e.History = historyCount(e.raw)
	e.Vault.setModified()
}

// revertTo makes the entry like a saved state. The current state goes to the history first.
func (e *Entry) revertTo(h gokeepasslib.Entry) {
	e.appendHistory(e.state())
	e.histPushed = true
	e.Title, e.User, e.Password, e.URL, e.Notes = h.GetTitle(), h.GetContent("UserName"), h.GetPassword(), h.GetContent("URL"), h.GetContent("Notes")
	e.Tags = splitTags(h.Tags)
	e.IconID = int(h.IconID)
	e.Custom = nil
	for _, kv := range h.Values {
		if !builtinKeys[kv.Key] {
			e.Custom = append(e.Custom, Field{Key: kv.Key, Value: kv.Value.Content, Protected: kv.Value.Protected.Bool})
		}
	}
	e.Expires, e.Expiry = h.Times.Expires.Bool, timeOf(h.Times.ExpiryTime)
	e.Updated = time.Now()
	e.Vault.setModified()
}

// maxHistorySize is the size in bytes that the history of an entry may take, or 0 for no limit.
func (v *Vault) maxHistorySize() int {
	if v.db.Content.Meta == nil || v.db.Content.Meta.HistoryMaxSize <= 0 {
		return 0
	}
	return int(v.db.Content.Meta.HistoryMaxSize)
}

func entriesSize(list []gokeepasslib.Entry) int {
	n := 0
	for _, e := range list {
		for _, kv := range e.Values {
			n += len(kv.Key) + len(kv.Value.Content)
		}
	}
	return n
}

// SetHistory sets how many states an entry keeps (0 for none, -1 for all of them) and how many megabytes they may take.
func (v *Vault) SetHistory(items int, megabytes int) {
	if v.db.Content.Meta == nil {
		return
	}
	v.db.Content.Meta.HistoryMaxItems = int64(items)
	v.db.Content.Meta.HistoryMaxSize = int64(megabytes) * 1024 * 1024
	v.setModified()
}
