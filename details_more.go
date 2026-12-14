package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// extraURLField is the name that KeePass2Android and KeeWeb give to the additional websites of an entry.
const extraURLField = "KP2A_URL"

// later runs f once the widgets that were just built are on the screen.
func later(f func()) {
	time.AfterFunc(80*time.Millisecond, func() { fyne.Do(f) })
}

func isOTPKey(k string) bool { return k == "otp" || k == "TOTP Seed" }

// nextFieldName gives name, or name with a number when the entry has a field of that name.
func nextFieldName(e *Entry, name string) string {
	taken := func(n string) bool {
		if builtinKeys[n] {
			return true
		}
		for _, f := range e.Custom {
			if f.Key == n {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for i := 1; ; i++ {
		if n := fmt.Sprintf("%s%d", name, i); !taken(n) {
			return n
		}
	}
}

// nextURLFieldName is the name of the next additional website: KP2A_URL, KP2A_URL_1 and so on.
func nextURLFieldName(e *Entry) string {
	for i := 0; ; i++ {
		name := extraURLField
		if i > 0 {
			name = fmt.Sprintf("%s_%d", extraURLField, i)
		}
		free := true
		for _, f := range e.Custom {
			if f.Key == name {
				free = false
			}
		}
		if free {
			return name
		}
	}
}

// addNewField adds an empty custom field and starts editing its value.
func (d *detailsView) addNewField(e *Entry, name string) {
	name = nextFieldName(e, name)
	e.Custom = append(e.Custom, Field{Key: name})
	d.touch(e)
	d.pendingEdit = name
	d.show(e)
}

// moreMenu is the dropdown of "more…" in KeeWeb.
func (d *detailsView) moreMenu(e *Entry, anchor fyne.CanvasObject) {
	prefs := d.a.fa.Preferences()
	hide := prefs.Bool("hideEmptyFields")
	var rows []popupRow
	row := func(icon fyne.Resource, text string, action func()) {
		rows = append(rows, popupRow{Icon: widget.NewIcon(icon), Text: text, Action: action})
	}
	if hide {
		for _, f := range d.hiddenFields(e) {
			f := f
			row(theme.DocumentCreateIcon(), "Add "+f, func() {
				d.reveal[f] = true
				d.pendingEdit = f
				d.show(e)
			})
		}
	}
	row(theme.ContentAddIcon(), "Add a new field", func() { d.addNewField(e, "New Field") })
	if e.URL != "" {
		row(theme.ContentAddIcon(), "Add another website", func() { d.addNewField(e, nextURLFieldName(e)) })
	}
	if hide {
		row(theme.VisibilityIcon(), "Show empty fields", func() {
			prefs.SetBool("hideEmptyFields", false)
			d.show(e)
		})
	} else {
		row(theme.VisibilityOffIcon(), "Hide empty fields", func() {
			prefs.SetBool("hideEmptyFields", true)
			d.show(e)
		})
	}
	row(theme.HistoryIcon(), "One-time codes", func() { d.setupOTP(e) })
	row(theme.ContentCopyIcon(), "Make a copy", func() { d.cloneEntry(e) })
	row(theme.ContentCopyIcon(), "Copy all fields", func() { d.copyAll(e) })
	d.a.showDropdown(anchor, rows)
}

// hiddenFields are the names of the empty fields that the Hide empty fields setting hides.
func (d *detailsView) hiddenFields(e *Entry) []string {
	var out []string
	for _, f := range []struct {
		name  string
		empty bool
	}{{"User", e.User == ""}, {"Website", e.URL == ""}, {"Notes", e.Notes == ""}, {"Tags", len(e.Tags) == 0}, {"Expires", !e.Expires}} {
		if f.empty && !d.reveal[f.name] {
			out = append(out, f.name)
		}
	}
	return out
}

// setupOTP asks for the secret of one-time codes, as KeeWeb does when the QR code cannot be scanned.
func (d *detailsView) setupOTP(e *Entry) {
	secret := newBlurEntry()
	secret.SetPlaceHolder("otpauth:// link or secret key")
	body := widget.NewForm(widget.NewFormItem("Enter code manually", secret))
	dlg := dialog.NewCustomConfirm("One-time codes", "OK", "Cancel", body, func(ok bool) {
		v := strings.TrimSpace(secret.Text)
		if !ok || v == "" {
			return
		}
		if _, err := totpCode(v, time.Now()); err != nil {
			d.a.showError("One-time codes", fmt.Errorf("the code is not valid: %w", err))
			return
		}
		for i := range e.Custom {
			if isOTPKey(e.Custom[i].Key) {
				e.Custom[i].Value = v
				d.touch(e)
				d.show(e)
				return
			}
		}
		e.Custom = append(e.Custom, Field{Key: "otp", Value: v, Protected: true})
		d.touch(e)
		d.show(e)
	}, d.a.win)
	secret.OnSubmitted = func(string) { dlg.Confirm() }
	dlg.Show()
	d.a.win.Canvas().Focus(secret)
}

// cloneEntry adds a copy of the entry to its group.
func (d *detailsView) cloneEntry(e *Entry) {
	a := d.a
	c := e.Vault.AddEntry(e.Group, "")
	c.Title = e.Title + " Copy"
	c.User, c.Password, c.URL, c.Notes = e.User, e.Password, e.URL, e.Notes
	c.Tags = append([]string(nil), e.Tags...)
	c.Color, c.IconID = e.Color, e.IconID
	c.Expires, c.Expiry = e.Expires, e.Expiry
	c.Custom = append([]Field(nil), e.Custom...)
	c.Attach = append([]Attachment(nil), e.Attach...)
	c.NewEntry = false
	a.list.refresh()
	a.selectEntry(c)
}

// copyAll puts every field of the entry on the clipboard as text.
func (d *detailsView) copyAll(e *Entry) {
	var b strings.Builder
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", name, value)
		}
	}
	b.WriteString(titleOf(e) + "\n")
	line("User", e.User)
	line("Password", e.Password)
	line("Website", e.URL)
	line("Notes", e.Notes)
	line("Tags", strings.Join(e.Tags, ", "))
	for _, f := range e.Custom {
		if isOTPKey(f.Key) {
			continue
		}
		line(f.Key, f.Value)
	}
	d.a.fa.Clipboard().SetContent(strings.TrimRight(b.String(), "\n"))
	d.a.toast("Copied")
}

// contextMenu is the menu of a right click on the details, like in KeeWeb.
func (d *detailsView) contextMenu(e *Entry, pos fyne.Position) {
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Copy password", func() { d.a.copyText(e.Password, "Password") }),
		fyne.NewMenuItem("Copy user", func() { d.a.copyText(e.User, "User") }),
		fyne.NewMenuItem("Add a new field", func() { d.addNewField(e, "New Field") }),
		fyne.NewMenuItem("Make a copy", func() { d.cloneEntry(e) }),
		fyne.NewMenuItem("Copy all fields", func() { d.copyAll(e) }),
	)
	widget.ShowPopUpMenuAtPosition(menu, d.a.win.Canvas(), pos)
}

// normalizeTags drops the repeated tags and writes a tag the way the files already have it, like KeeWeb does.
func (a *App) normalizeTags(in []string) []string {
	known := map[string]string{}
	for _, v := range a.vaults {
		for _, t := range v.Tags() {
			known[strings.ToLower(t)] = t
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, t := range in {
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		if old, ok := known[k]; ok {
			t = old
		}
		out = append(out, t)
	}
	return out
}

// optionsButton is the chevron at the end of a field that opens its menu: Copy, and Reveal or Hide for a protected
// value. It shows while the pointer is over the field, on a desktop, like in KeeWeb.
func (d *detailsView) optionsButton(key string, value func() string, protected bool, row *tapRow, extra ...func() []popupRow) *iconButton {
	b := newIconButton(theme.MenuDropDownIcon(), nil)
	// It is no taller than a field, so that it does not move the fields below when it shows.
	b.Pad, b.IconPx = 1, 16
	b.Hide()
	b.OnTap = func() {
		rows := []popupRow{{Icon: widget.NewIcon(theme.ContentCopyIcon()), Text: "Copy", Action: func() { d.a.copyText(value(), key) }}}
		if protected {
			text, icon := "Reveal", fyne.Resource(theme.VisibilityIcon())
			if d.shownSecrets[key] {
				text, icon = "Hide", theme.VisibilityOffIcon()
			}
			rows = append(rows, popupRow{Icon: widget.NewIcon(icon), Text: text, Action: func() {
				d.shownSecrets[key] = !d.shownSecrets[key]
				d.show(d.entry)
			}})
		}
		for _, x := range extra {
			rows = append(rows, x()...)
		}
		d.a.showDropdown(b, rows)
	}
	if row != nil && !d.a.isMobile() {
		prev := row.OnHover
		row.OnHover = func(in bool) {
			if prev != nil {
				prev(in)
			}
			if in {
				b.Show()
				return
			}
			// The pointer may be on its way to the chevron, so it stays for a moment.
			time.AfterFunc(500*time.Millisecond, func() {
				fyne.Do(func() {
					if !b.hovered && !row.hovered {
						b.Hide()
					}
				})
			})
		}
	}
	return b
}

// pickDate opens a calendar to set when the entry expires.
func (d *detailsView) pickDate(e *Entry) {
	start := time.Now()
	if e.Expires {
		start = e.Expiry.Local()
	}
	chosen := start
	cal := widget.NewCalendar(start, func(t time.Time) { chosen = t })
	var dlg *dialog.CustomDialog
	ok := widget.NewButton("OK", func() {
		dlg.Hide()
		e.Expires = true
		e.Expiry = time.Date(chosen.Year(), chosen.Month(), chosen.Day(), 0, 0, 0, 0, time.Local)
		d.touch(e)
		d.show(e)
	})
	ok.Importance = widget.HighImportance
	clear := widget.NewButton("Clear", func() {
		dlg.Hide()
		e.Expires = false
		d.touch(e)
		d.show(e)
	})
	cancel := widget.NewButton("Cancel", func() { dlg.Hide() })
	dlg = dialog.NewCustomWithoutButtons("Expires", container.NewVBox(cal, container.NewHBox(ok, clear, cancel)), d.a.win)
	dlg.Show()
}

// userSuggestions are the user names of the files that start with what was typed, the most used first.
func (a *App) userSuggestions(part string) []string {
	part = strings.ToLower(strings.TrimSpace(part))
	if part == "" {
		return nil
	}
	count := map[string]int{}
	for _, v := range a.vaults {
		for _, e := range v.AllEntries() {
			if e.User != "" && strings.HasPrefix(strings.ToLower(e.User), part) && !strings.EqualFold(e.User, part) {
				count[e.User]++
			}
		}
	}
	var out []string
	for u := range count {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		if count[out[i]] != count[out[j]] {
			return count[out[i]] > count[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// tagSuggestions are the whole texts of the Tags field, with its last tag completed to a tag that the files have.
func (a *App) tagSuggestions(text string) []string {
	cut := strings.LastIndexAny(text, ",;:")
	head, last := text[:cut+1], strings.ToLower(strings.TrimSpace(text[cut+1:]))
	if last == "" {
		return nil
	}
	have := map[string]bool{}
	for _, t := range splitTags(text[:cut+1]) {
		have[strings.ToLower(t)] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, v := range a.vaults {
		for _, t := range v.Tags() {
			k := strings.ToLower(t)
			if seen[k] || have[k] || !strings.HasPrefix(k, last) || k == last {
				continue
			}
			seen[k] = true
			out = append(out, strings.TrimSpace(head+" "+t))
		}
	}
	sort.Strings(out)
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}
