package main

import "testing"

func titles(v *Vault) map[string]string {
	out := map[string]string{}
	for _, e := range v.AllEntries() {
		out[e.Title] = e.User + "|" + e.Password + "|" + e.URL
	}
	return out
}

func TestDemoRoundTrip(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	if len(v.AllEntries()) < 10 {
		t.Fatalf("demo has %d entries", len(v.AllEntries()))
	}
	apple := titles(v)["Apple ID"]
	if apple == "" || apple[:len("smith@icloud.com")] != "smith@icloud.com" {
		t.Fatalf("unexpected Apple ID entry %q", apple)
	}
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenVault("Demo", "", data, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := titles(v), titles(w)
	if len(a) != len(b) {
		t.Fatalf("entry count changed: %d to %d", len(a), len(b))
	}
	for k, x := range a {
		if b[k] != x {
			t.Errorf("entry %q changed: %q to %q", k, x, b[k])
		}
	}
	if len(w.Tags()) != len(v.Tags()) {
		t.Errorf("tags changed")
	}
}

func TestNewVaultEdit(t *testing.T) {
	v := NewVault("New")
	e := v.AddEntry(v.Root, "work")
	e.Title, e.User, e.Password, e.URL = "Site", "me", "secret", "example.com"
	e.Color = "red"
	e.Custom = append(e.Custom, Field{Key: "Pin", Value: "1234", Protected: true})
	e.Attach = append(e.Attach, Attachment{Name: "a.txt", Data: []byte("hello")})
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenVault("New", "", data, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	all := w.AllEntries()
	if len(all) != 1 {
		t.Fatalf("got %d entries", len(all))
	}
	g := all[0]
	if g.Title != "Site" || g.User != "me" || g.Password != "secret" || g.Color != "red" || len(g.Tags) != 1 || g.Tags[0] != "work" {
		t.Errorf("entry changed: %+v", g)
	}
	if len(g.Custom) != 1 || g.Custom[0].Value != "1234" || !g.Custom[0].Protected {
		t.Errorf("custom field changed: %+v", g.Custom)
	}
	if len(g.Attach) != 1 || string(g.Attach[0].Data) != "hello" {
		t.Errorf("attachment changed: %+v", g.Attach)
	}
}

func TestTrash(t *testing.T) {
	v := NewVault("New")
	e := v.AddEntry(v.Root, "")
	e.Title = "Gone"
	v.Delete(e)
	if !e.Group.Trash || v.Trash == nil {
		t.Fatal("entry is not in the trash")
	}
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenVault("New", "", data, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.Trash == nil || len(w.Trash.Entries) != 1 {
		t.Fatal("trash did not survive a save")
	}
}

func TestSearch(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	o := defaultSearch()
	n := 0
	for _, e := range v.AllEntries() {
		if o.match(e, "apple") {
			n++
		}
	}
	if n == 0 {
		t.Fatal("search found nothing")
	}
}
