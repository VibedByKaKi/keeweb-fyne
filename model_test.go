package main

import (
	"os"
	"strings"
	"testing"
	"time"

	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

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

func TestFilters(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	count := func(f Filter) int {
		n := 0
		for _, e := range v.AllEntries() {
			if f.Matches(e) {
				n++
			}
		}
		return n
	}
	all := count(Filter{Kind: filterAll})
	if all == 0 {
		t.Fatal("All Items is empty")
	}
	tags := v.Tags()
	if len(tags) == 0 {
		t.Fatal("the demo has no tags")
	}
	for _, tag := range tags {
		if n := count(Filter{Kind: filterTag, Tag: tag}); n == 0 || n > all {
			t.Errorf("tag %q matches %d of %d entries", tag, n, all)
		}
	}
	if n := count(Filter{Kind: filterGroup, Group: v.Root}); n < all {
		t.Errorf("the root group matches %d entries, All Items %d", n, all)
	}
	colored := count(Filter{Kind: filterColor, Color: "*"})
	var perColor int
	for _, c := range colorNames {
		perColor += count(Filter{Kind: filterColor, Color: c})
	}
	if colored != perColor {
		t.Errorf("colored entries: %d, per color: %d", colored, perColor)
	}
}

func TestSort(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	list := v.AllEntries()
	sortEntries(list, "title", "", false)
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1].Title) > strings.ToLower(list[i].Title) {
			t.Fatalf("%q before %q", list[i-1].Title, list[i].Title)
		}
	}
	sortEntries(list, "-title", "", false)
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1].Title) < strings.ToLower(list[i].Title) {
			t.Fatalf("%q before %q", list[i-1].Title, list[i].Title)
		}
	}
}

func TestSearchOptions(t *testing.T) {
	e := &Entry{Title: "Apple ID", User: "smith", Password: "hunter2", Notes: "private"}
	o := defaultSearch()
	if !o.match(e, "apple") || o.match(e, "hunter2") {
		t.Error("the password must only match when the Password box is checked")
	}
	o.Pass = true
	if !o.match(e, "hunter2") {
		t.Error("the password did not match")
	}
	o = defaultSearch()
	o.Case = true
	if o.match(e, "apple") || !o.match(e, "Apple") {
		t.Error("case sensitive search is wrong")
	}
	o = defaultSearch()
	o.Regex = true
	if !o.match(e, "^App.e") {
		t.Error("regular expression did not match")
	}
	o = defaultSearch()
	if !o.match(e, "smith apple") {
		t.Error("words should match in any order")
	}
	o.Exact = true
	if o.match(e, "smith apple") {
		t.Error("exact search must not split words")
	}
}

func TestDeleteFlow(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	var e *Entry
	for _, x := range v.AllEntries() {
		if x.Title == "Apple ID" {
			e = x
		}
	}
	live := Filter{Kind: filterAll}
	if !live.Matches(e) {
		t.Fatal("Apple ID should be in All Items")
	}
	v.Delete(e)
	if live.Matches(e) || !(Filter{Kind: filterTrash}).Matches(e) {
		t.Fatal("a deleted entry moves from All Items to Trash")
	}
	if !v.Modified {
		t.Fatal("deleting marks the file as modified")
	}
	v.EmptyTrash()
	for _, x := range v.AllEntries() {
		if x == e {
			t.Fatal("empty trash removes the entry")
		}
	}
}

func TestDemoGroupsAreExpanded(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	var walk func(g *Group)
	walk = func(g *Group) {
		if len(g.Groups) > 0 && !g.Expanded && !g.Trash {
			t.Errorf("group %q is collapsed in the file, KeeWeb shows the demo expanded", g.Name)
		}
		for _, c := range g.Groups {
			walk(c)
		}
	}
	walk(v.Root)
}

func TestTOTP(t *testing.T) {
	// RFC 6238 test vector: the secret "12345678901234567890" at 59 seconds gives 94287082 with 8 digits.
	code, err := totpCode("otpauth://totp/x?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&digits=8", time.Unix(59, 0))
	if err != nil || code != "94287082" {
		t.Fatalf("got %q, %v", code, err)
	}
}

func TestDemoHistoryCount(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range v.AllEntries() {
		if e.Title == "Apple ID" && e.History != 4 {
			t.Errorf("Apple ID has %d history records, KeeWeb shows 4", e.History)
		}
	}
}

func TestEmptyTimesOpen(t *testing.T) {
	var tw w.TimeWrapper
	for _, in := range []string{"", "  ", "AAAA", "2020-05-01T10:00:00"} {
		if err := tw.UnmarshalText([]byte(in)); err != nil {
			t.Errorf("time %q: %v", in, err)
		}
	}
}

// testdata/keepassxc.kdbx was made with KeePassXC 2.7.12: nested groups, notes and an attachment.
func TestOpenKeePassXCFile(t *testing.T) {
	data, err := os.ReadFile("testdata/keepassxc.kdbx")
	if err != nil {
		t.Fatal(err)
	}
	check := func(v *Vault) {
		t.Helper()
		e := entryByTitle(v, "Example")
		if e == nil || e.User != "bob" || e.Password != "secret1" || e.URL != "https://example.com" {
			t.Fatalf("Example is wrong: %+v", e)
		}
		if e.Notes != "multi\nline" {
			t.Errorf("notes are %q", e.Notes)
		}
		if len(e.Attach) != 1 || e.Attach[0].Name != "att.txt" || strings.TrimSpace(string(e.Attach[0].Data)) != "attached text" {
			t.Errorf("attachments are %+v", e.Attach)
		}
		if d := entryByTitle(v, "Deep"); d == nil || d.Group.Name != "Sub" || d.Group.Parent.Name != "Work" {
			t.Errorf("Deep is in the wrong group")
		}
		if entryByTitle(v, "NoPass") == nil {
			t.Error("NoPass is missing")
		}
	}
	v, err := OpenVault("keepassxc", "", data, "pw123", nil)
	if err != nil {
		t.Fatal(err)
	}
	check(v)
	out, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	w, err := OpenVault("keepassxc", "", out, "pw123", nil)
	if err != nil {
		t.Fatal(err)
	}
	check(w)
	if _, err := OpenVault("keepassxc", "", data, "wrong", nil); err == nil {
		t.Error("a wrong password must fail")
	}
}

func TestDemoColors(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"j.smith@john-international.com": "yellow", "MasterCard Gold": "yellow", "My MacBook": "yellow", "Security Forum": "red"}
	for title, color := range want {
		if e := entryByTitle(v, title); e == nil || e.Color != color {
			t.Errorf("%s should be %s, it is %+v", title, color, e)
		}
	}
	if e := entryByTitle(v, "Facebook"); e == nil || e.Color != "" {
		t.Errorf("Facebook has no color")
	}
}
