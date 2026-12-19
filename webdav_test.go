package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
)

// These tests need a WebDAV server, for example: docker run -p 18080:80 -e AUTH_TYPE=Basic -e USERNAME=kw
// -e PASSWORD=secret bytemark/webdav. CI starts one and sets KW_WEBDAV, KW_WEBDAV_USER and KW_WEBDAV_PASS.
func davFile(t *testing.T) WebDAV {
	t.Helper()
	base := os.Getenv("KW_WEBDAV")
	if base == "" {
		t.Skip("KW_WEBDAV is not set")
	}
	return WebDAV{
		URL:      strings.TrimSuffix(base, "/") + fmt.Sprintf("/shared-%d.kdbx", time.Now().UnixNano()),
		User:     os.Getenv("KW_WEBDAV_USER"),
		Password: os.Getenv("KW_WEBDAV_PASS"),
	}
}

func entryByTitle(v *Vault, title string) *Entry {
	for _, e := range v.AllEntries() {
		if e.Title == title {
			return e
		}
	}
	return nil
}

func edit(e *Entry, f func(*Entry)) {
	f(e)
	e.Updated = time.Now()
	e.Vault.setModified()
}

func openCopy(t *testing.T, w WebDAV) *Vault {
	t.Helper()
	data, rev, err := w.Load()
	if err != nil {
		t.Fatal(err)
	}
	v, err := OpenVault("Shared", "", data, "pw", nil)
	if err != nil {
		t.Fatal(err)
	}
	v.Remote, v.Rev = &w, rev
	return v
}

func TestWebDAVStorage(t *testing.T) {
	w := davFile(t)
	if _, err := w.Stat(); err != errNotFound {
		t.Fatalf("a new file should not exist, got %v", err)
	}
	rev, err := w.Save([]byte("one"), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Save([]byte("two"), ""); err != errRevConflict {
		t.Fatalf("creating over an existing file must conflict, got %v", err)
	}
	rev2, err := w.Save([]byte("two"), rev)
	if err != nil || rev2 == rev {
		t.Fatalf("save with the current revision: %v, %q to %q", err, rev, rev2)
	}
	if _, err := w.Save([]byte("three"), rev); err != errRevConflict {
		t.Fatalf("a stale revision must conflict, got %v", err)
	}
	data, _, err := w.Load()
	if err != nil || string(data) != "two" {
		t.Fatalf("loaded %q, %v", data, err)
	}
	bad := w
	bad.Password = "wrong"
	if _, err := bad.Stat(); err == nil {
		t.Fatal("a wrong password must fail")
	}
}

// Two copies of the same file make changes, and every change survives.
func TestWebDAVTwoCopies(t *testing.T) {
	w := davFile(t)
	a := NewVault("Shared")
	a.Password = "pw"
	for _, title := range []string{"One", "Two", "Three"} {
		e := a.AddEntry(a.Root, "")
		e.Title, e.User = title, "start"
	}
	a.Remote = &w
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	b := openCopy(t, w)
	if len(b.AllEntries()) != 3 {
		t.Fatalf("the second copy has %d entries", len(b.AllEntries()))
	}

	time.Sleep(1100 * time.Millisecond)
	edit(entryByTitle(a, "One"), func(e *Entry) { e.User = "alice" })
	extra := a.AddEntry(a.Root, "")
	extra.Title = "FromA"
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}

	// The second copy is stale. Its save finds the change of the first copy and merges it.
	edit(entryByTitle(b, "Two"), func(e *Entry) { e.User = "bob" })
	fromB := b.AddEntry(b.Root, "")
	fromB.Title = "FromB"
	if err := b.Sync(); err != nil {
		t.Fatal(err)
	}
	for title, user := range map[string]string{"One": "alice", "Two": "bob", "Three": "start"} {
		if e := entryByTitle(b, title); e == nil || e.User != user {
			t.Errorf("second copy: %s has the wrong user", title)
		}
	}
	if entryByTitle(b, "FromA") == nil || entryByTitle(b, "FromB") == nil {
		t.Error("second copy lost an entry that was added")
	}

	// The first copy has no changes, so a sync pulls what the second one saved.
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if e := entryByTitle(a, "Two"); e == nil || e.User != "bob" || entryByTitle(a, "FromB") == nil {
		t.Error("first copy did not pull the changes of the second copy")
	}

	// A deletion travels to the other copy and the entry does not come back.
	time.Sleep(1100 * time.Millisecond)
	a.Delete(entryByTitle(a, "Three"))
	a.Remove(entryByTitle(a, "Three"))
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := b.Sync(); err != nil {
		t.Fatal(err)
	}
	if entryByTitle(b, "Three") != nil {
		t.Error("the deleted entry is still in the second copy")
	}
	edit(entryByTitle(b, "One"), func(e *Entry) { e.Notes = "from b" })
	if err := b.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if entryByTitle(a, "Three") != nil || entryByTitle(b, "Three") != nil {
		t.Error("the deleted entry came back")
	}

	// Both copies edit the same entry. The later edit wins in both.
	time.Sleep(1100 * time.Millisecond)
	edit(entryByTitle(a, "One"), func(e *Entry) { e.Notes = "first edit" })
	time.Sleep(1100 * time.Millisecond)
	edit(entryByTitle(b, "One"), func(e *Entry) { e.Notes = "later edit" })
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := b.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]*Vault{"first": a, "second": b} {
		if e := entryByTitle(v, "One"); e == nil || e.Notes != "later edit" {
			t.Errorf("%s copy has notes %q", name, e.Notes)
		}
	}

	// The saved file opens on its own.
	c := openCopy(t, w)
	if entryByTitle(c, "FromA") == nil || entryByTitle(c, "FromB") == nil || entryByTitle(c, "Three") != nil {
		t.Error("the file on the server does not hold the merged result")
	}
}

// waitSync runs the background sync of the app and waits for it.
func waitSync(t *testing.T, a *App, v *Vault) {
	t.Helper()
	done := make(chan error, 1)
	a.syncVault(v, func(err error) { done <- err })
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the sync did not finish")
	}
}

// Two instances of the app open the same server file. Changes made in one show up in the other.
func TestWebDAVTwoApps(t *testing.T) {
	w := davFile(t)
	fa := test.NewApp()
	defer fa.Quit()
	newInstance := func() *App {
		win := fa.NewWindow("KeeWeb")
		a := newApp(fa, win)
		win.SetPadded(false)
		win.SetContent(a.build())
		return a
	}
	first, second := newInstance(), newInstance()

	v := NewVault("Shared")
	v.Password = "pw"
	e := v.AddEntry(v.Root, "")
	e.Title, e.User = "Mail", "me"
	v.Remote = &w
	first.addVault(v)
	waitSync(t, first, v)
	if v.Modified || v.Rev == "" {
		t.Fatal("the first instance did not upload the new file")
	}

	copyOf := openCopy(t, w)
	second.addVault(copyOf)
	if len(second.list.entries) != 1 {
		t.Fatalf("the second instance lists %d entries", len(second.list.entries))
	}

	time.Sleep(1100 * time.Millisecond)
	edit(entryByTitle(v, "Mail"), func(e *Entry) { e.User = "changed in first" })
	added := v.AddEntry(v.Root, "")
	added.Title = "Bank"
	first.refreshAll()
	waitSync(t, first, v)

	waitSync(t, second, copyOf)
	if len(second.list.entries) != 2 {
		t.Fatalf("the second instance lists %d entries after the sync", len(second.list.entries))
	}
	if m := entryByTitle(copyOf, "Mail"); m == nil || m.User != "changed in first" {
		t.Error("the second instance did not get the change")
	}

	// Both change something before they sync.
	time.Sleep(1100 * time.Millisecond)
	edit(entryByTitle(v, "Bank"), func(e *Entry) { e.User = "from first" })
	edit(entryByTitle(copyOf, "Mail"), func(e *Entry) { e.Notes = "from second" })
	waitSync(t, first, v)
	waitSync(t, second, copyOf)
	waitSync(t, first, v)
	for name, vault := range map[string]*Vault{"first": v, "second": copyOf} {
		if b := entryByTitle(vault, "Bank"); b == nil || b.User != "from first" {
			t.Errorf("%s instance lost the change of the first one", name)
		}
		if m := entryByTitle(vault, "Mail"); m == nil || m.Notes != "from second" {
			t.Errorf("%s instance lost the change of the second one", name)
		}
	}
	if len(first.list.entries) != 2 || len(second.list.entries) != 2 {
		t.Errorf("lists show %d and %d entries", len(first.list.entries), len(second.list.entries))
	}
}

// Ctrl+S must save while an entry has the focus, like the search field or an open field editor.
func TestShortcutWorksInAnEntry(t *testing.T) {
	w := davFile(t)
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	a.installShortcuts()

	v := NewVault("Shared")
	v.Password = "pw"
	v.Remote = &w
	a.addVault(v)
	waitSync(t, a, v)

	edit(v.AddEntry(v.Root, ""), func(e *Entry) { e.Title = "Typed" })
	if !v.Modified {
		t.Fatal("the vault should have changes")
	}
	win.Canvas().Focus(a.list.search)
	if win.Canvas().Focused() == nil {
		t.Fatal("the search field should have the focus")
	}
	// What Fyne does for Ctrl+S: the focused entry gets the shortcut, not the window.
	a.list.search.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyS, Modifier: fyne.KeyModifierShortcutDefault})
	deadline := time.Now().Add(30 * time.Second)
	for v.Modified && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if v.Modified {
		t.Fatal("Ctrl+S in the search field did not save")
	}
	data, _, err := w.Load()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := OpenVault("Shared", "", data, "pw", nil)
	if err != nil || entryByTitle(saved, "Typed") == nil {
		t.Fatalf("the server file does not hold the entry: %v", err)
	}
}

// The server password of a file in the list is kept, so that opening it again does not ask for it.
func TestServerPasswordIsKept(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	w := WebDAV{URL: "https://example.org/a.kdbx", User: "kw", Password: "secret"}
	a.rememberRemote("a", w)
	if got := a.davPassword(w.URL, w.User); got != "secret" {
		t.Fatalf("kept %q", got)
	}
	a.forgetLast(lastFile{Name: "a", URL: w.URL, User: w.User})
	if got := a.davPassword(w.URL, w.User); got != "" {
		t.Fatalf("still kept %q", got)
	}
}

// The app keeps a copy of a server file, so that the file opens when the server cannot be reached.
func TestServerFileCopyIsKept(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	w := WebDAV{URL: "https://example.org/b.kdbx", User: "kw"}
	if _, ok := a.remoteCopy(w); ok {
		t.Fatal("a copy that was never stored")
	}
	a.cacheRemote(w, []byte("kdbx bytes"), "rev1", true)
	c, ok := a.remoteCopy(w)
	if !ok || string(c.data) != "kdbx bytes" || c.Rev != "rev1" || !c.Pending {
		t.Fatalf("copy %+v %v", c, ok)
	}
	a.forgetLast(lastFile{Name: "b", URL: w.URL, User: w.User})
	if _, ok := a.remoteCopy(w); ok {
		t.Fatal("the copy outlived its entry")
	}
}
