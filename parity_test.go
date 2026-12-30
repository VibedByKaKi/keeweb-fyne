package main

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func newTestApp(t *testing.T, w, h float32) *App {
	t.Helper()
	fa := test.NewApp()
	t.Cleanup(fa.Quit)
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	win.Resize(fyne.NewSize(w, h))
	return a
}

// KeeWeb hides the footer until a file is open.
func TestFooterShowsWhenAFileIsOpen(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	if a.foot.root.Visible() {
		t.Error("the footer shows with no file open")
	}
	a.openScreen.openDemo()
	if !a.foot.root.Visible() {
		t.Error("the footer is hidden with a file open")
	}
}

// KeeWeb selects the first entry when the list changes, on a desktop. A phone shows the list first.
func TestFirstEntryIsSelected(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	if a.selected == nil || a.selected != a.visibleEntries()[0] {
		t.Errorf("selected %v, want the first entry", a.selected)
	}
	phone := newTestApp(t, 412, 915)
	phone.openScreen.openDemo()
	if phone.selected != nil {
		t.Error("a phone selects an entry on its own")
	}
}

// KeeWeb moves the Demo icon under More once the demo was opened.
func TestDemoIconMovesUnderMore(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	if !a.openScreen.demoTop.Visible() || a.openScreen.demoLow.Visible() {
		t.Fatal("the Demo icon belongs in the first row before the demo is opened")
	}
	a.openScreen.openDemo()
	if a.openScreen.demoTop.Visible() || !a.openScreen.demoLow.Visible() {
		t.Error("the Demo icon belongs under More after the demo is opened")
	}
}

func TestTrashSettingAndDefaultUser(t *testing.T) {
	v := NewVault("Test")
	if !v.TrashEnabled() {
		t.Fatal("a new file has a recycle bin")
	}
	v.SetDefaultUser("smith")
	e := v.AddEntry(v.Root, "")
	if e.User != "smith" {
		t.Errorf("user is %q, want the default user", e.User)
	}
	v.SetTrashEnabled(false)
	v.Delete(e)
	if v.Trash != nil && len(v.Trash.Entries) > 0 {
		t.Error("the entry went to the trash of a file that has none")
	}
	for _, x := range v.AllEntries() {
		if x == e {
			t.Error("the entry is still in the file")
		}
	}
}

// KeeWeb has 69 icons for entries and groups, in the order of the KeePass ids.
func TestIconSet(t *testing.T) {
	if len(entryIconSet) != 69 {
		t.Fatalf("%d icons, want 69", len(entryIconSet))
	}
	for i, ic := range entryIconSet {
		if ic.Name == "" || len(ic.Path) < 20 {
			t.Errorf("icon %d has no path", i)
		}
		if entryIconRes(i, "") == nil {
			t.Errorf("icon %d has no resource", i)
		}
	}
	if entryIconName(500) != "i0" || entryIconName(-1) != "i0" {
		t.Error("an unknown id shows the key icon")
	}
	v := NewVault("Test")
	if g := v.AddGroup(v.Root, "Sub"); g.IconID != 48 || v.Root.IconID != 48 {
		t.Errorf("new groups use the folder icon 48, got %d and %d", g.IconID, v.Root.IconID)
	}
}

func TestAppStorageKeepsFiles(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.cacheData("Work", []byte("kdbx bytes"))
	a.cacheData("Home", []byte("other"))
	if got, ok := a.cachedData("Work"); !ok || string(got) != "kdbx bytes" {
		t.Errorf("stored copy is %q, %v", got, ok)
	}
	if len(a.last) != 2 || a.last[0].Name != "Home" || !a.last[0].Cached {
		t.Errorf("the open screen lists %v, want the last stored file first", a.last)
	}
	a.forgetLast(a.last[1])
	if _, ok := a.cachedData("Work"); ok {
		t.Error("deleting a listed file keeps its copy")
	}
}

func TestGeneratorPresets(t *testing.T) {
	for _, p := range genPresets {
		for i := 0; i < 50; i++ {
			pw := p.generate()
			if n := len([]rune(pw)); n != p.Length {
				t.Fatalf("%s made %q with %d characters, want %d", p.Name, pw, n, p.Length)
			}
		}
	}
	pin := genPresets[4].generate()
	for _, r := range pin {
		if r < '0' || r > '9' {
			t.Errorf("PIN %q has %q", pin, r)
		}
	}
	mac := genPresets[5].generate()
	for i, r := range mac {
		if i%3 == 2 && r != '-' {
			t.Errorf("MAC address %q has %q at %d, want a dash", mac, r, i)
		}
	}
	// Every selected range is used.
	o := genOptions{Length: 6, Upper: true, Lower: true, Digits: true, Special: true}
	for i := 0; i < 200; i++ {
		pw := o.generate()
		for _, set := range []string{rangeUpper, rangeLower, rangeDigits, rangeSpecial} {
			if !strings.ContainsAny(pw, set) {
				t.Fatalf("%q misses a range", pw)
			}
		}
	}
	if d := derivedGen("Ab1!"); !d.Upper || !d.Lower || !d.Digits || !d.Special || d.Brackets || d.Length != 4 {
		t.Errorf("derived options are %+v", d)
	}
}

func TestRenameTag(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	a.showTagPanel("Internet")
	n := 0
	for _, e := range a.vaults[0].AllEntries() {
		for _, tag := range e.Tags {
			if tag == "Internet" {
				n++
			}
		}
	}
	if n == 0 {
		t.Fatal("the demo has no Internet tag")
	}
	a.group.renameTag("Web")
	back := 0
	for _, e := range a.vaults[0].AllEntries() {
		for _, tag := range e.Tags {
			if tag == "Internet" {
				t.Error("the old tag is still there")
			}
			if tag == "Web" {
				back++
			}
		}
	}
	if back != n {
		t.Errorf("%d entries have the new tag, want %d", back, n)
	}
	if a.filter.Kind != filterTag || a.filter.Tag != "Web" {
		t.Errorf("the filter is %+v", a.filter)
	}
}

func TestRememberedKeyFile(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	p := a.fa.Preferences()
	p.SetString("rememberKeyFiles", "data")
	a.rememberKey("Work", "work.key", []byte("secret key"), "/tmp/work.key")
	a.openScreen.applyRememberedKey("Work")
	if string(a.openScreen.keyData) != "secret key" || a.openScreen.keyName != "work.key" {
		t.Errorf("key is %q named %q", a.openScreen.keyData, a.openScreen.keyName)
	}
	p.SetString("rememberKeyFiles", "")
	a.rememberKey("Work", "work.key", []byte("secret key"), "/tmp/work.key")
	a.openScreen.reset()
	a.openScreen.applyRememberedKey("Work")
	if len(a.openScreen.keyData) != 0 {
		t.Error("a key file is remembered with the setting off")
	}
}

func TestDraggingTheDividers(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	menuSep := a.main.Objects[1].(*dragSep)
	listSep := a.main.Objects[3].(*dragSep)
	menuSep.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 30}})
	listSep.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: -50}})
	r := layoutReport(a)
	near(t, "menu width", r["menu"].(rect).W, 210, 1)
	near(t, "list width", r["list"].(rect).W, 250, 1)
	menuSep.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 500}})
	if a.menuW != 300 {
		t.Errorf("the menu is %v wide, want at most 300", a.menuW)
	}
	menuSep.DragEnd()
	if a.fa.Preferences().Int("menuViewWidth") != 300 {
		t.Error("the width is not kept")
	}
}

func TestTableView(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	if a.list.table.Visible() {
		t.Fatal("the table shows before the setting is on")
	}
	a.fa.Preferences().SetBool("tableView", true)
	a.list.refresh()
	if !a.list.table.Visible() || a.list.list.Visible() {
		t.Fatal("the table view shows the table and not the list")
	}
	if n := len(a.enabledColumns()); n != 5 {
		t.Errorf("%d columns by default, want 5", n)
	}
	a.setColumn("groupName", true)
	if n := len(a.enabledColumns()); n != 6 {
		t.Errorf("%d columns after adding one, want 6", n)
	}
	rows, cols := a.list.table.Length()
	if rows != len(a.list.entries) || cols != 7 {
		t.Errorf("the table is %d by %d", rows, cols)
	}
	phone := newTestApp(t, 412, 915)
	phone.fa.Preferences().SetBool("tableView", true)
	phone.openScreen.openDemo()
	if phone.list.table.Visible() {
		t.Error("a phone shows the list, not the table")
	}
}

func TestReviewFixes(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	// A name that is kept in the app storage is taken.
	a.cacheData("Work", []byte("x"))
	if !a.hasName("Work") || a.freeName("Work") != "Work (2)" {
		t.Errorf("free name is %q", a.freeName("Work"))
	}
	// Files that the app keeps stay on the list, however many files are opened from the disk.
	for i := 0; i < 12; i++ {
		a.rememberFile("F"+itoa(i), "/tmp/f"+itoa(i)+".kdbx")
	}
	kept := false
	for _, f := range a.last {
		kept = kept || (f.Cached && f.Name == "Work")
	}
	if !kept {
		t.Error("a stored file left the list")
	}
	// Renaming a file moves its stored copy.
	a.renameStored("Work", "Job")
	if _, ok := a.cachedData("Job"); !ok {
		t.Error("the stored copy did not follow the new name")
	}
	if _, ok := a.cachedData("Work"); ok {
		t.Error("the old name still has a copy")
	}
	// No column at all is a choice of its own.
	a.setColumn("title", false)
	for _, c := range tableColumns {
		a.setColumn(c.Val, false)
	}
	if n := len(a.enabledColumns()); n != 0 {
		t.Errorf("%d columns after removing them all", n)
	}
	// Deleting a state removes one of two identical states.
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	e := v.AllEntries()[0]
	e.appendHistory(e.state())
	e.appendHistory(e.state())
	n := e.History
	e.deleteState(e.states()[0])
	if e.History != n-1 {
		t.Errorf("history went from %d to %d, want one state less", n, e.History)
	}
}

func TestStoredFileOrigin(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.cacheDataFrom("Work", "/tmp/work.kdbx", []byte("one"))
	if a.storedFrom("/tmp/work.kdbx") != "Work" || a.storedFrom("/tmp/other.kdbx") != "" || a.storedFrom("") != "" {
		t.Error("the stored file is not found by where it came from")
	}
	// Storing it again from the same place keeps one entry that still knows its origin.
	a.cacheData("Work", []byte("two"))
	n := 0
	for _, f := range a.last {
		if f.Cached && f.Name == "Work" {
			n++
			if f.Origin != "/tmp/work.kdbx" {
				t.Errorf("origin is %q after storing again", f.Origin)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d entries for one file", n)
	}
	// A name that is not stored moves nothing.
	a.renameStored("Missing", "Other")
	if _, ok := a.cachedData("Other"); ok {
		t.Error("renaming a file that is not stored made a copy")
	}
}

func TestSuggestions(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	if got := a.userSuggestions("sm"); len(got) == 0 || got[0] != "smith" {
		t.Errorf("user suggestions for sm are %v, want smith first", got)
	}
	if got := a.userSuggestions("smith@icloud.com"); len(got) != 0 {
		t.Errorf("a full name suggests %v", got)
	}
	got := a.tagSuggestions("Work, Int")
	if len(got) == 0 || got[0] != "Work, Internet" {
		t.Errorf("tag suggestions are %v, want Work, Internet", got)
	}
	if got := a.tagSuggestions("Internet, Int"); len(got) != 0 {
		t.Errorf("a tag that is already in the list is suggested: %v", got)
	}
}

func TestMovingEntriesAndGroups(t *testing.T) {
	v := NewVault("Test")
	a := v.AddGroup(v.Root, "A")
	b := v.AddGroup(v.Root, "B")
	sub := v.AddGroup(a, "Sub")
	e := v.AddEntry(a, "")
	if !v.MoveEntry(e, b) || e.Group != b || len(a.Entries) != 0 || len(b.Entries) != 1 {
		t.Fatal("the entry did not move to B")
	}
	if v.MoveEntry(e, b) {
		t.Error("moving an entry to the group it is in reports a move")
	}
	if v.MoveGroup(a, sub) {
		t.Error("a group went into a group under it")
	}
	if v.MoveGroup(v.Root, a) {
		t.Error("the top group moved")
	}
	if !v.MoveGroup(sub, b) || sub.Parent != b || len(a.Groups) != 0 {
		t.Fatal("Sub did not move under B")
	}
	// Into the trash and out of it.
	v.TrashGroup(b)
	if !b.Trash || !sub.Trash || !e.Group.Trash || b.Parent != v.Trash {
		t.Fatal("B did not go to the trash with what is in it")
	}
	if !v.MoveGroup(b, v.Root) || b.Trash || sub.Trash || e.Group.Trash {
		t.Fatal("B did not come back from the trash")
	}
}

func TestDropOnTheMenu(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	if len(a.menu.targets) == 0 {
		t.Fatal("the menu has no line to drop on")
	}
	e := a.vaults[0].AllEntries()[0]
	var target dropTarget
	for _, tg := range a.menu.targets {
		if tg.group != nil && tg.group != e.Group {
			target = tg
			break
		}
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(target.obj)
	size := target.obj.Size()
	a.drag = &dragState{entry: e, pos: pos.Add(fyne.NewPos(size.Width/2, size.Height/2)), pop: widget.NewPopUp(widget.NewLabel("x"), a.win.Canvas())}
	a.dropAt()
	if e.Group != target.group {
		t.Errorf("the entry is in %q, want %q", e.Group.Name, target.group.Name)
	}
}

// An entry dragged to a group of another file moves there with its fields and leaves the first file.
func TestMovingAnEntryToAnotherFile(t *testing.T) {
	from, to := NewVault("From"), NewVault("To")
	e := from.AddEntry(from.Root, "")
	e.Title, e.Password, e.Tags = "Mail", "secret", []string{"work"}
	e.Attach = []Attachment{{Name: "a.txt", Data: []byte("x")}}
	e.NewEntry = false
	e.captureState()
	e.pushHistory()
	e.Title = "Mail 2"
	if e.History == 0 {
		t.Fatal("the test entry has no history")
	}
	c := MoveEntryToFile(e, to.Root)
	if c == nil || c.Vault != to || c.Title != "Mail 2" || c.Password != "secret" || len(c.Attach) != 1 || c.Tags[0] != "work" {
		t.Fatalf("copy is wrong: %+v", c)
	}
	if c.History != e.History {
		t.Fatalf("history has %d states, want %d", c.History, e.History)
	}
	if len(from.Root.Entries) != 0 || len(to.Root.Entries) != 1 || !to.Modified || !from.Modified {
		t.Fatal("the entry is not in the target file only")
	}
	if MoveEntryToFile(c, to.Root) != nil {
		t.Error("a move inside one file went through the file move")
	}
}

// Return to app on the Group page leaves nothing of the page on top of the list and the details.
func TestReturnFromTheGroupPageHidesIt(t *testing.T) {
	for _, width := range []float32{1280, 400} {
		a := newTestApp(t, width, 800)
		a.openScreen.openDemo()
		a.showGroupPanel(a.vaults[0].Root.Groups[0])
		if !a.group.root.Visible() || a.list.root.Visible() {
			t.Fatalf("width %v: the group page does not replace the list", width)
		}
		a.group.close()
		if a.group.root.Visible() {
			t.Fatalf("width %v: the group page stays on top after Return to app", width)
		}
		if width > mobileWidth && (!a.list.root.Visible() || !a.det.root.Visible()) {
			t.Fatalf("width %v: the list and details did not come back", width)
		}
	}
}

// The setting "Enable searching entries in this group" works like in KeeWeb: a group takes the setting of its parent
// unless it has its own, the checkbox shows what applies, and the entries of a group that is off stay out of All Items.
func TestEnableSearchingInAGroup(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	v := a.vaults[0]
	var parent *Group
	for _, g := range v.Root.Groups {
		if len(g.Entries) > 0 && !g.Trash {
			parent = g
			break
		}
	}
	if parent == nil {
		t.Fatal("no group with entries")
	}
	count := func() int { return len(a.visibleEntries()) }
	before := count()
	// The whole branch goes out, which is what KeeWeb does.
	inBranch := 0
	for _, e := range v.AllEntries() {
		for g := e.Group; g != nil; g = g.Parent {
			if g == parent {
				inBranch++
			}
		}
	}
	parent.setSearching(false)
	if parent.Searching == nil || *parent.Searching {
		t.Fatal("the group does not keep its own setting")
	}
	a.list.refresh()
	if count() != before-inBranch {
		t.Fatalf("%d entries listed after the group went off, %d before, %d in the branch", count(), before, inBranch)
	}
	a.setFilter(Filter{Kind: filterGroup, Group: parent, Vault: v})
	if got := len(a.visibleEntries()); got < len(parent.Entries) {
		t.Fatalf("the group that is shown lists %d of its %d entries", got, len(parent.Entries))
	}
	child := &Group{Parent: parent, Vault: v}
	if child.searchEnabled() || !child.searchOff(nil) {
		t.Fatal("a child of a group that is off is on")
	}
	child.setSearching(false)
	if child.Searching != nil {
		t.Fatal("a value that the parent gives was written")
	}
	child.setSearching(true)
	if child.Searching == nil || !*child.Searching {
		t.Fatal("a value that differs from the parent was not written")
	}
	parent.setSearching(true)
	if parent.Searching != nil {
		t.Fatal("turning it on again did not go back to inheriting")
	}
}

// A popup keeps its place when the window is resized, so it goes instead of eating the next click.
func TestResizeClosesPopups(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	a.generatorFor(nil, "", func(string) {})
	if len(a.win.Canvas().Overlays().List()) == 0 {
		t.Fatal("the generator did not open")
	}
	a.win.Resize(fyne.NewSize(700, 600))
	deadline := time.Now().Add(2 * time.Second)
	for len(a.win.Canvas().Overlays().List()) > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := len(a.win.Canvas().Overlays().List()); n != 0 {
		t.Fatalf("%d popups after the resize", n)
	}
}

// Resizing from a desktop to a phone size gives the details the "back to list" link.
func TestBackToListAfterResizingToAPhone(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	a.selectEntry(a.vaults[0].AllEntries()[0])
	found := func() bool {
		var seen bool
		var walk func(o fyne.CanvasObject)
		walk = func(o fyne.CanvasObject) {
			if !o.Visible() {
				return
			}
			if r, ok := o.(*tapRow); ok && r.MinHeight == 36 && r.Size().Width > 0 {
				seen = true
			}
			if c, ok := o.(*fyne.Container); ok {
				for _, x := range c.Objects {
					walk(x)
				}
			}
			if r, ok := o.(*tapRow); ok {
				walk(r.content)
			}
			if sc, ok := o.(*container.Scroll); ok {
				walk(sc.Content)
			}
			if sa, ok := o.(*secondaryArea); ok {
				walk(sa.content)
			}
		}
		walk(a.det.holder)
		return seen
	}
	if found() {
		t.Fatal("back to list on a desktop")
	}
	a.win.Resize(fyne.NewSize(400, 800))
	if !found() {
		t.Fatal("no back to list after the resize")
	}
}

// While the value of a custom field is edited, a click on its name renames the field instead of copying the value.
func TestClickingTheNameWhileEditingRenames(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	renamed, editing := 0, true
	lab := a.det.labelWhile("Field", func() string { return "value" }, func() bool { return editing }, func() { renamed++ }).(*tapRow)
	lab.Tapped(&fyne.PointEvent{})
	if renamed != 1 {
		t.Fatalf("renamed %d times while editing", renamed)
	}
	editing = false
	a.fa.Clipboard().SetContent("")
	lab.Tapped(&fyne.PointEvent{})
	if renamed != 1 || a.fa.Clipboard().Content() != "value" {
		t.Fatalf("not editing: renamed %d, clipboard %q", renamed, a.fa.Clipboard().Content())
	}
}

// While a file opens, a turning wheel shows in place of the arrow.
func TestOpenScreenShowsAWheelWhileOpening(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	s := a.openScreen
	s.setEnter(iconSpinner)
	for _, sp := range s.spin {
		if !sp.Visible() {
			t.Fatal("no wheel while a file opens")
		}
	}
	s.setEnter(iconEnter)
	for _, sp := range s.spin {
		if sp.Visible() {
			t.Fatal("the wheel stays after the file is open")
		}
	}
}

// A link that wraps has a line under each of its lines, and none under the space below them.
func TestWrappedLinkLines(t *testing.T) {
	a := newTestApp(t, 400, 800)
	a.openScreen.openDemo()
	e := a.vaults[0].AllEntries()[0]
	e.URL = "https://www.almerys.com/auth/realms/ALS/protocol/openid-connect/auth?client_id=ALS_MOBILIJEUNE_FRONT&redirect_uri=https%3A%2F%2Fmobilijeune.actionlogement.fr"
	a.selectEntry(e)
	text := displayURL(e.URL)
	lines := wrapLines(text, 200, theme.TextSize())
	if len(lines) < 3 || strings.Join(lines, "") != text {
		t.Fatalf("lines %q", lines)
	}
	for _, w := range wrapLineWidths(text, 200, theme.TextSize()) {
		if w > 200 {
			t.Fatalf("a line is %v wide", w)
		}
	}
}

// A password is shown in a font in which every character has the same width.
func TestPasswordsAreMonospace(t *testing.T) {
	if !newBlurPassword().TextStyle.Monospace {
		t.Fatal("the input of a password is not monospace")
	}
}
