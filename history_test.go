package main

import "testing"

// The first change of an entry puts its previous state in the history, and the file keeps it.
func TestHistoryKeepsThePreviousState(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	e := v.AllEntries()[0]
	before, oldTitle, oldPass := e.History, e.Title, e.Password
	e.pushHistory()
	e.Title, e.Password = "Changed", "new password"
	e.pushHistory() // the second change before a save adds nothing
	if e.History != before+1 {
		t.Fatalf("history has %d states, want %d", e.History, before+1)
	}
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := OpenVault("Demo", "", data, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	var back *Entry
	for _, x := range again.AllEntries() {
		if x.ID() == e.ID() {
			back = x
		}
	}
	if back == nil || back.History != before+1 || back.Title != "Changed" {
		t.Fatalf("reopened entry is %+v", back)
	}
	newest := back.states()[0]
	if newest.GetTitle() != oldTitle || newest.GetPassword() != oldPass {
		t.Errorf("newest state is %q / %q, want %q / %q", newest.GetTitle(), newest.GetPassword(), oldTitle, oldPass)
	}
	back.revertTo(newest)
	if back.Title != oldTitle || back.Password != oldPass || back.History != before+2 {
		t.Errorf("after the revert: %q, %q, %d states", back.Title, back.Password, back.History)
	}
	n := back.History
	back.deleteState(back.states()[0])
	if back.History != n-1 {
		t.Errorf("deleting a state leaves %d, want %d", back.History, n-1)
	}
}

func TestHistoryLimit(t *testing.T) {
	v := NewVault("Test")
	e := v.AddEntry(v.Root, "")
	e.Title = "one"
	v.saved()
	v.db.Content.Meta.HistoryMaxItems = 2
	for i := 0; i < 5; i++ {
		e.Title += "x"
		e.pushHistory()
		v.saved()
	}
	if e.History != 2 {
		t.Errorf("history has %d states, want 2", e.History)
	}
}
