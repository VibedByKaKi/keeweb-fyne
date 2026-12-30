package main

import (
	"bytes"
	"fmt"
	"image/color"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const dateLayout = "Jan 2, 2006"
const dateTimeLayout = "Jan 2, 2006, 3:04:05 PM"

// detailsView is the right column for the selected entry.
type detailsView struct {
	a      *App
	root   *fyne.Container
	empty  fyne.CanvasObject
	holder *fyne.Container
	entry  *Entry

	titleEdit *blurEntry
	titleText *clabel
	titleTap  *tapRow

	// pickingIcon shows the grid of icons in place of the fields.
	pickingIcon bool
	// reveal lists the empty fields that Hide empty fields shows for now, and pendingEdit is the field to edit next.
	reveal      map[string]bool
	pendingEdit string
	// shownSecrets lists the protected fields that were revealed with the menu of the field.
	shownSecrets map[string]bool
	// otpGen counts the one-time code fields, so that the timer of an old one stops.
	otpGen int
	// lastRefresh redraws the text of the value box that was built last.
	lastRefresh func()
	// suggestNext gives the next value box a list of suggestions for what is typed in it.
	suggestNext func(text string) []string
	// inlineNext is a button that the next value box shows at its end while it is edited, and lastEditor is the input
	// of the box that was made last.
	inlineNext fyne.CanvasObject
	lastEditor *blurEntry
	// holdNext tells the next value box to keep its edit going while it returns true.
	holdNext func() bool
	// wrapNext makes the next value box break its text into lines itself.
	wrapNext bool
	// markdownNext makes the next value box render its text as Markdown.
	markdownNext bool
}

func newDetailsView(a *App) *detailsView {
	d := &detailsView{a: a}
	empty := newCLabel("Your passwords will be displayed here", theme.ColorNamePlaceHolder)
	empty.Natural = true
	empty.Center = true
	empty.SetSize(2.0)
	empty.SetStyle(fyne.TextStyle{Bold: true})
	d.empty = container.NewCenter(empty)
	d.holder = container.NewStack()
	d.root = container.NewStack(d.empty, d.holder)
	return d
}

// fieldLayout puts the label column and the value side by side, like the KeeWeb flex row.
// fieldLayout puts the name of a field at the left and its value at the right. An editable value has a row of its own
// height, so with Aligned the name is centered on that row and its text is on the line of the first line of the value.
type fieldLayout struct{ Aligned bool }

// valueRowHeight is the height of the line of an editable value, which is the height of its input.
func valueRowHeight() float32 {
	if size := theme.TextSize(); valueRowFor != size {
		valueRowFor, valueRowH = size, container.NewThemeOverride(newBlurEntry(), compactTheme{}).MinSize().Height
	}
	return valueRowH
}

var valueRowFor, valueRowH float32

func (fieldLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	lm, vm := objs[0].MinSize(), objs[1].MinSize()
	h := lm.Height
	if vm.Height > h {
		h = vm.Height
	}
	return fyne.NewSize(fieldLabelW+vm.Width, h)
}

func (l fieldLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	var dy float32
	if l.Aligned {
		if d := (valueRowHeight() - objs[0].MinSize().Height) / 2; d > 0 {
			dy = d
		}
	}
	objs[0].Move(fyne.NewPos(0, dy))
	objs[0].Resize(fyne.NewSize(fieldLabelW, objs[0].MinSize().Height))
	objs[1].Move(fyne.NewPos(fieldLabelW, 0))
	objs[1].Resize(fyne.NewSize(size.Width-fieldLabelW, size.Height))
}

// bodyLayout shows the fields and the read-only aside side by side, or stacked on narrow windows.
type bodyLayout struct{}

func (bodyLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(200, objs[0].MinSize().Height+objs[1].MinSize().Height)
}

func (bodyLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	fields, aside := objs[0], objs[1]
	if size.Width >= 380+asideWidth {
		fw := size.Width - asideWidth - 12
		fields.Move(fyne.NewPos(0, 0))
		fields.Resize(fyne.NewSize(fw, fields.MinSize().Height))
		aside.Move(fyne.NewPos(fw+12, 0))
		aside.Resize(fyne.NewSize(asideWidth, aside.MinSize().Height))
		return
	}
	fh := fields.MinSize().Height
	fields.Move(fyne.NewPos(0, 0))
	fields.Resize(fyne.NewSize(size.Width, fh))
	aside.Move(fyne.NewPos(0, fh))
	aside.Resize(fyne.NewSize(size.Width, aside.MinSize().Height))
}

func (d *detailsView) show(e *Entry) {
	if e != d.entry {
		d.pickingIcon = false
		d.reveal = map[string]bool{}
		d.shownSecrets = map[string]bool{}
		d.pendingEdit = ""
	}
	d.entry = e
	defer d.a.syncNotification()
	d.holder.Objects = nil
	if e == nil {
		d.holder.Hide()
		d.empty.Show()
		d.root.Refresh()
		return
	}
	d.empty.Hide()
	d.holder.Show()
	d.holder.Objects = []fyne.CanvasObject{newSecondaryArea(d.build(e), func(pos fyne.Position) { d.contextMenu(e, pos) })}
	d.root.Refresh()
}

func (d *detailsView) touch(e *Entry) {
	e.pushHistory()
	e.Updated = time.Now()
	e.Vault.setModified()
	d.a.foot.refresh()
}

func (d *detailsView) build(e *Entry) fyne.CanvasObject {
	a := d.a

	// Mobile only: the back link above the header.
	back := newTapRow(container.NewHBox(widget.NewIcon(theme.NavigateBackIcon()), widget.NewLabel("back to list")), func() {
		a.showDetails = false
		a.main.Refresh()
	})
	back.MinHeight = 36

	inTrash := e.Group.Trash
	colorBtn := newIconButton(entryColorIcon(e.Color), nil)
	colorBtn.Pad = 4
	colorBtn.IconPx = 30
	colorBtn.OnTap = func() { d.colorMenu(e, colorBtn) }
	colorBtn.Tip = "Change color"

	d.titleText = newCLabel(titleOf(e), theme.ColorNameForeground)
	d.titleText.SetSize(2.0)
	d.titleText.SetStyle(fyne.TextStyle{Bold: true})
	d.titleTap = newTapRow(d.titleText, func() { d.editTitle() })
	d.titleTap.MinHeight = 42
	d.titleTap.NoHover = false
	d.titleTap.Pad = fyne.NewSize(6, 2)
	d.titleEdit = newBlurEntry()
	d.titleEdit.TextStyle = fyne.TextStyle{Bold: true}
	d.titleEdit.SetPlaceHolder("Title")
	d.titleEdit.Hide()
	if h := d.titleEdit.MinSize().Height; h > d.titleTap.MinHeight {
		d.titleTap.MinHeight = h
	}
	titleBox := container.NewStack(d.titleTap, d.titleEdit)
	commit := func() {
		if d.titleEdit.Hidden {
			return
		}
		if t := d.titleEdit.Text; t != e.Title {
			e.Title = t
			d.touch(e)
			a.list.refresh()
		}
		d.titleText.SetText(titleOf(e))
		d.titleEdit.Hide()
		d.titleTap.Show()
	}
	d.titleEdit.OnSubmitted = func(string) {
		commit()
		// A hidden entry that keeps the focus would swallow Ctrl+S and the other shortcuts.
		a.win.Canvas().Unfocus()
	}
	d.titleEdit.OnBlur = commit
	// Escape drops the edit, and removes an entry that was just added and has no title.
	d.titleEdit.OnKey = func(k *fyne.KeyEvent) bool {
		if k.Name != fyne.KeyEscape {
			return false
		}
		if e.NewEntry && e.Title == "" {
			e.Vault.Remove(e)
			a.selected = nil
			a.showDetails = false
			a.refreshAll()
			a.win.Canvas().Unfocus()
			return true
		}
		d.titleEdit.SetText(e.Title)
		commit()
		a.win.Canvas().Unfocus()
		return true
	}

	iconBtn := newIconButton(entryIconRes(e.IconID, ""), nil)
	iconBtn.OnTap = func() {
		d.pickingIcon = !d.pickingIcon
		d.show(e)
	}
	iconBtn.Tip = "Change icon"
	iconBtn.W, iconBtn.H = 48, 42
	iconBtn.IconPx = 30
	header := container.New(&rowLayout{Gap: 0, Stretch: 1}, colorBtn, titleBox, iconBtn)

	// Fields.
	gap := float32(6)
	if a.isMobile() {
		gap = 0
	}
	fields := container.New(layout.NewCustomPaddedVBoxLayout(gap))
	rows := func(box *fyne.Container, o fyne.CanvasObject) {
		if a.isMobile() {
			o = container.New(layout.NewCustomPaddedVBoxLayout(0), container.New(&middleLayout{H: 34}, o), widget.NewSeparator())
		}
		box.Add(o)
	}
	hide := a.fa.Preferences().Bool("hideEmptyFields")
	shows := func(name string, filled bool) bool { return !hide || filled || d.reveal[name] }
	if shows("User", e.User != "") {
		rows(fields, d.textField(e, "User", e.User, false, false, func(v string) { e.User = v }, "UserName"))
	}
	rows(fields, d.passwordField(e))
	if shows("Website", e.URL != "") {
		rows(fields, d.textField(e, "Website", e.URL, false, false, func(v string) { e.URL = v }, "URL"))
	}
	if shows("Notes", e.Notes != "") {
		rows(fields, d.textField(e, "Notes", e.Notes, true, false, func(v string) { e.Notes = v }, "Notes"))
	}
	if shows("Tags", len(e.Tags) > 0) {
		rows(fields, d.textField(e, "Tags", strings.Join(e.Tags, ", "), false, false, func(v string) { e.Tags = d.a.normalizeTags(splitTags(v)) }, "Tags"))
	}
	if shows("Expires", e.Expires) {
		rows(fields, d.expiresField(e))
	}
	for i := range e.Custom {
		i := i
		if isOTPKey(e.Custom[i].Key) {
			continue
		}
		rows(fields, d.customField(e, i))
	}
	for _, f := range e.Custom {
		if strings.EqualFold(f.Key, "otp") || f.Key == "TOTP Seed" {
			rows(fields, d.otpField(e, f.Key))
			break
		}
	}
	rows(fields, d.addField(e))

	aside := container.New(layout.NewCustomPaddedVBoxLayout(gap))
	for _, o := range []fyne.CanvasObject{
		d.readOnly("File", e.Vault.Name),
		d.readOnly("Group", e.Group.Title()),
		d.readOnly("Created", fmtTime(e.Created)),
		d.readOnly("Updated", fmtTime(e.Updated)),
		d.historyRow(e),
	} {
		rows(aside, o)
	}
	body := container.NewVScroll(container.New(bodyLayout{}, fields, aside))

	// Bottom row: delete and attachments.
	var del *iconButton
	if inTrash {
		del = newIconButton(iconMinus, func() { d.deleteForever(e) })
	} else {
		del = newIconButton(theme.DeleteIcon(), func() { d.moveToTrash(e) })
	}
	del.Tip = "Delete"
	if inTrash {
		del.Tip = "Delete permanently"
	}
	del.W, del.H = 39, 42
	att := container.NewHBox()
	addAtt := newIconButton(iconClip, func() { d.addAttachment(e) })
	// Like in KeeWeb the clip comes first, and then the attachments.
	if len(e.Attach) > 0 {
		att.Add(addAtt)
	}
	for i := range e.Attach {
		i := i
		att.Add(newTapRow(container.NewHBox(widget.NewIcon(theme.MailAttachmentIcon()), widget.NewLabel(e.Attach[i].Name)), func() { d.attachmentMenu(e, i) }))
	}
	if len(e.Attach) == 0 {
		// KeeWeb shows this hint only while the pointer is over the clip.
		hint := muted("drop attachments here")
		hint.Hide()
		att.Add(hint)
		addAtt.OnHover = func(h bool) {
			if h {
				hint.Show()
			} else {
				hint.Hide()
			}
			att.Refresh()
		}
		att.Add(addAtt)
	}
	buttons := container.NewBorder(nil, nil, del, nil, container.NewHBox(layout.NewSpacer(), att))

	top := container.NewVBox(container.New(mobileOnly{a: a}, back), container.New(layout.NewCustomPaddedLayout(0, 9, 0, 0), header))
	var pane fyne.CanvasObject = body
	if d.pickingIcon {
		pane = d.iconGrid(e)
	}
	// The password warning of KeeWeb is at the bottom, above the buttons.
	var bottom fyne.CanvasObject = buttons
	if issue := d.issueFor(e); issue != "" {
		bottom = container.NewVBox(d.issueBanner(e, issue), buttons)
	}
	inner := container.NewBorder(top, bottom, nil, nil, pane)
	pad := float32(18)
	if a.isMobile() {
		pad = 12
	}
	return container.New(layout.NewCustomPaddedLayout(pad, pad, pad, pad), inner)
}

func titleOf(e *Entry) string {
	if e.Title == "" {
		return "(no title)"
	}
	return e.Title
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(dateTimeLayout)
}

func splitTags(s string) []string {
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ':' }) {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func entryColorIcon(color string) fyne.Resource {
	if color == "" {
		return iconFor("bookmark-o", "")
	}
	return iconFor("bookmark", color)
}

func (d *detailsView) editTitle() {
	if d.entry == nil || d.titleEdit == nil {
		return
	}
	d.titleEdit.SetText(d.entry.Title)
	d.titleTap.Hide()
	d.titleEdit.Show()
	d.a.win.Canvas().Focus(d.titleEdit)
}

func (d *detailsView) colorMenu(e *Entry, anchor fyne.CanvasObject) {
	var items []*fyne.MenuItem
	for _, c := range colorNames {
		c := c
		it := fyne.NewMenuItemWithIcon(strings.ToUpper(c[:1])+c[1:], iconFor("bookmark", c), func() {
			if e.Color == c {
				e.Color = ""
			} else {
				e.Color = c
			}
			d.touch(e)
			d.a.menu.refresh()
			d.a.list.refresh()
			d.show(e)
		})
		it.Checked = e.Color == c
		items = append(items, it)
	}
	widget.ShowPopUpMenuAtRelativePosition(fyne.NewMenu("", items...), d.a.win.Canvas(), fyne.NewPos(0, anchor.Size().Height), anchor)
}

// iconGrid is the list of all icons that replaces the fields while the user picks one, like KeeWeb does.
func (d *detailsView) iconGrid(e *Entry) fyne.CanvasObject {
	grid := container.NewGridWrap(fyne.NewSize(45, 48))
	for _, id := range allIconIDs() {
		id := id
		b := newIconButton(entryIconRes(id, ""), func() {
			e.IconID = id
			d.pickingIcon = false
			d.touch(e)
			d.a.list.refresh()
			d.show(e)
		})
		b.IconPx = 24
		b.W, b.H = 45, 48
		b.Selected = e.IconID == id
		grid.Add(b)
	}
	return container.NewVScroll(container.New(layout.NewCustomPaddedLayout(8, 0, 0, 0), grid))
}

// label is the clickable field name, which copies the value like in KeeWeb.
//
// A custom field passes rename, which a long press on a phone, or a right click, runs to edit the name.
func (d *detailsView) label(text string, copyValue func() string, rename ...func()) fyne.CanvasObject {
	return d.labelWhile(text, copyValue, nil, rename...)
}

// labelWhile is a label that, while the value of its field is edited, renames the field when it is clicked. Pressing the
// label takes the focus from the value first, so editing counts as on for a moment after it ended.
func (d *detailsView) labelWhile(text string, copyValue func() string, editing func() bool, rename ...func()) fyne.CanvasObject {
	var content fyne.CanvasObject
	// On a phone a long name goes on a second line, as in KeeWeb, instead of being cut.
	if lines := wrapWords(text, fieldLabelW-10, theme.TextSize()); d.a.isMobile() && len(lines) > 1 {
		box := container.New(layout.NewCustomPaddedVBoxLayout(0))
		for _, ln := range lines {
			l := newCLabel(ln, theme.ColorNamePlaceHolder)
			l.TrailAlign = true
			box.Add(l)
		}
		content = box
	} else {
		l := newCLabel(text, theme.ColorNamePlaceHolder)
		l.TrailAlign = true
		content = l
	}
	r := newTapRow(content, func() {
		if editing != nil && editing() && len(rename) > 0 {
			rename[0]()
			return
		}
		if copyValue == nil {
			return
		}
		d.a.copyText(copyValue(), text)
	})
	r.NoHover = true
	r.Pad = fyne.NewSize(4, 0)
	r.DragText = copyValue
	if len(rename) > 0 {
		r.OnSecond = func(fyne.Position) { rename[0]() }
	}
	return r
}

// wrapLines breaks a text into lines of at most width, at the spaces and inside a word that does not fit.
func wrapLines(text string, width, size float32) []string {
	if width <= 0 {
		return []string{text}
	}
	measure := func(s string) float32 { return fyne.MeasureText(s, size, fyne.TextStyle{}).Width }
	var out []string
	cur := ""
	for _, word := range strings.SplitAfter(text, " ") {
		if cur != "" && measure(cur+word) > width {
			out = append(out, cur)
			cur = ""
		}
		for _, r := range word {
			if cur != "" && measure(cur+string(r)) > width {
				out = append(out, cur)
				cur = ""
			}
			cur += string(r)
		}
	}
	if cur != "" || len(out) == 0 {
		out = append(out, cur)
	}
	return out
}

// wrapLineWidths gives the width of each line that wrapLines makes.
func wrapLineWidths(text string, width, size float32) []float32 {
	var out []float32
	for _, l := range wrapLines(text, width, size) {
		out = append(out, fyne.MeasureText(l, size, fyne.TextStyle{}).Width)
	}
	return out
}

// wrapWords breaks a text into lines of at most width, at the spaces.
func wrapWords(text string, width, size float32) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(text) {
		try := w
		if cur != "" {
			try = cur + " " + w
		}
		if cur != "" && fyne.MeasureText(try, size, fyne.TextStyle{}).Width > width {
			lines = append(lines, cur)
			cur = w
			continue
		}
		cur = try
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func (d *detailsView) readOnly(label, value string) fyne.CanvasObject {
	v := newCLabel(value, theme.ColorNamePlaceHolder)
	return container.New(fieldLayout{}, d.label(label, func() string { return value }), container.New(layout.NewCustomPaddedLayout(0, 0, 2, 0), v))
}

// valueBox builds the display/editor pair of an editable field.
func (d *detailsView) valueBox(e *Entry, text string, multiline, password bool, shown func() string, set func(string), after func(), editing func(bool)) (fyne.CanvasObject, func(), *tapRow) {
	var displayObj fyne.CanvasObject
	var setDisplay func(string)
	lb := widget.NewLabel(shown())
	lb.Wrapping = fyne.TextWrapWord
	if password {
		lb.TextStyle = fyne.TextStyle{Monospace: true}
	}
	displayObj, setDisplay = lb, lb.SetText
	// A link breaks into lines of its own, so that the dotted line under each one is where the text is.
	if d.wrapNext {
		d.wrapNext = false
		wl := newURLLabel(shown())
		displayObj, setDisplay = wl, wl.SetText
	}
	// Notes show as Markdown when the setting is on, like in KeeWeb.
	if d.markdownNext {
		d.markdownNext = false
		if d.a.fa.Preferences().BoolWithFallback("useMarkdown", true) {
			rt := widget.NewRichTextFromMarkdown(shown())
			rt.Wrapping = fyne.TextWrapWord
			displayObj, setDisplay = rt, rt.ParseMarkdown
		}
	}
	row := newTapRow(displayObj, nil)
	row.Pad = fyne.NewSize(2, 0)
	var editor *blurEntry
	if password {
		editor = newBlurPassword()
		// The eye of Fyne is as small as its icon, and a fingertip often lands beside it and only moves the caret. This one
		// is as high as the field and wide enough to hit.
		eye := newIconButton(theme.VisibilityOffIcon(), nil)
		eye.W, eye.H = 36, valueRowHeight()
		eye.OnTap = func() {
			editor.Password = !editor.Password
			if editor.Password {
				eye.SetIcon(theme.VisibilityOffIcon())
			} else {
				eye.SetIcon(theme.VisibilityIcon())
			}
			editor.Refresh()
		}
		editor.ActionItem = eye
	} else {
		editor = newBlurEntry()
	}
	if multiline {
		row.TopLine = valueRowHeight()
		editor.MultiLine = true
		editor.Wrapping = fyne.TextWrapWord
		editor.SetMinRowsVisible(2)
	}
	editor.Hide()
	// The row is as high as the editor, so clicking a field does not move the fields below it.
	row.MinHeight = container.NewThemeOverride(newBlurEntry(), compactTheme{}).MinSize().Height
	if multiline {
		row.MinHeight = container.NewThemeOverride(editor, compactTheme{}).MinSize().Height
	}
	var cur = text
	commit := func() {
		if editor.Hidden {
			return
		}
		if editor.Text != cur {
			cur = editor.Text
			set(cur)
			d.touch(e)
			d.a.list.refresh()
			if after != nil {
				after()
			}
		}
		setDisplay(shown())
		editor.Hide()
		row.Show()
		if editing != nil {
			editing(false)
		}
	}
	editor.OnSubmitted = func(string) {
		if !multiline {
			commit()
			d.a.win.Canvas().Unfocus()
		}
	}
	editor.OnBlur = commit
	// Escape drops the edit, like in KeeWeb.
	editor.OnKey = func(k *fyne.KeyEvent) bool {
		if k.Name != fyne.KeyEscape {
			return false
		}
		editor.SetText(cur)
		commit()
		d.a.win.Canvas().Unfocus()
		return true
	}
	// On a phone there is no Escape, so KeeWeb puts a cancel and an apply button over the field while it is edited.
	cancel := newIconButton(theme.CancelIcon(), func() {
		editor.SetText(cur)
		commit()
		d.a.win.Canvas().Unfocus()
	})
	apply := newIconButton(iconCheck, func() {
		commit()
		d.a.win.Canvas().Unfocus()
	})
	// The buttons sit at the end of the field, on the same line as the text, apart from the other buttons of the field.
	cancel.W, cancel.H = 36, valueRowHeight()
	apply.W, apply.H = 36, valueRowHeight()
	bar := container.NewHBox(sized(6, 0, canvas.NewRectangle(color.Transparent)), cancel, apply)
	bar.Hide()
	hold := d.holdNext
	d.holdNext = nil
	tail := container.NewHBox()
	if d.inlineNext != nil {
		tail.Add(d.inlineNext)
	}
	tail.Add(bar)
	d.inlineNext = nil
	d.lastEditor = editor
	// While a field is edited, the user names or the tags that fit what was typed are listed under it. A click takes one.
	suggestBox := container.New(layout.NewCustomPaddedVBoxLayout(0))
	suggestBox.Hide()
	if suggest := d.suggestNext; suggest != nil {
		d.suggestNext = nil
		editor.OnChanged = func(t string) {
			suggestBox.Objects = nil
			for _, opt := range suggest(t) {
				opt := opt
				r := newTapRow(newCLabel(opt, theme.ColorNameForeground), func() {
					editor.SetText(opt)
					commit()
					d.a.win.Canvas().Unfocus()
				})
				r.Pad = fyne.NewSize(6, 2)
				suggestBox.Add(r)
			}
			setVisible(suggestBox, len(suggestBox.Objects) > 0)
			suggestBox.Refresh()
		}
	}
	baseCommit := commit
	commit = func() {
		baseCommit()
		bar.Hide()
		suggestBox.Hide()
	}
	editor.OnBlur = func() {
		if !d.a.isMobile() {
			commit()
			return
		}
		// A press on a button takes the focus from the field first. The buttons have to be there when the finger lifts,
		// or the tap goes nowhere, so the edit ends a moment later, unless the field has the focus again.
		time.AfterFunc(700*time.Millisecond, func() {
			fyne.Do(func() {
				if !editor.Hidden && d.a.win.Canvas().Focused() != fyne.Focusable(editor) && (hold == nil || !hold()) {
					commit()
				}
			})
		})
	}
	editor.OnSubmitted = func(string) {
		if !multiline {
			commit()
			d.a.win.Canvas().Unfocus()
		}
	}
	start := func() {
		editor.SetText(cur)
		row.Hide()
		editor.Show()
		if d.a.isMobile() {
			bar.Show()
		}
		d.a.win.Canvas().Focus(editor)
		if editing != nil {
			editing(true)
		}
	}
	row.OnTap = start
	d.lastRefresh = func() {
		if editor.Hidden {
			setDisplay(shown())
		}
	}
	return container.NewThemeOverride(container.NewVBox(container.NewBorder(nil, nil, nil, tail, container.NewStack(row, editor)), suggestBox), compactTheme{}), start, row
}

func (d *detailsView) textField(e *Entry, label, value string, multiline, password bool, set func(string), key string) fyne.CanvasObject {
	shown := func() string {
		v := currentValue(e, key, value)
		if key == "URL" {
			return displayURL(v)
		}
		return v
	}
	d.markdownNext = key == "Notes"
	d.wrapNext = key == "URL"
	switch key {
	case "UserName":
		d.suggestNext = func(t string) []string { return d.a.userSuggestions(t) }
	case "Tags":
		d.suggestNext = func(t string) []string { return d.a.tagSuggestions(t) }
	}
	box, start, valueRow := d.valueBox(e, value, multiline, password, shown, set, func() {
		if key == "Tags" {
			d.a.menu.refresh()
		}
	}, nil)
	var right fyne.CanvasObject = box
	if d.pendingEdit == label {
		d.pendingEdit = ""
		later(start)
	}
	if key == "URL" {
		// Like KeeWeb, a click on the address opens it and a click on the empty part of the row edits it.
		if link := valueRow; link != nil {
			link.Link = func() (string, float32) {
				if e.URL == "" {
					return "", 0
				}
				if !linkable(e.URL) {
					return "", 0
				}
				return addScheme(e.URL), link.Pad.Width*2 + 6 + fyne.MeasureText(displayURL(e.URL), theme.TextSize(), fyne.TextStyle{}).Width
			}
			link.LinkLines = func(avail float32) []float32 { return wrapLineWidths(displayURL(e.URL), avail, theme.TextSize()) }
			link.OnTapAt = func(pos fyne.Position) {
				text := fyne.MeasureText(displayURL(e.URL), theme.TextSize(), fyne.TextStyle{}).Width
				onText := pos.X <= link.Pad.Width+text
				if lines := wrapLineWidths(displayURL(e.URL), link.Size().Width-2*link.Pad.Width-6, theme.TextSize()); len(lines) > 1 {
					// The text wraps: the tap has to be on one of its lines.
					th := fyne.MeasureText("Hg", theme.TextSize(), fyne.TextStyle{}).Height
					idx := int((pos.Y - 3) / th)
					onText = idx >= 0 && idx < len(lines) && pos.X <= link.Pad.Width+lines[idx]
				}
				if e.URL != "" && linkable(e.URL) && onText {
					if u, err := url.Parse(addScheme(e.URL)); err == nil {
						_ = d.a.fa.OpenURL(u)
						return
					}
				}
				start()
			}
		}
	}
	field := container.New(fieldLayout{Aligned: true}, d.label(label, func() string { return currentValue(e, key, value) }), right)
	return field
}

// displayURL drops the scheme, like the Website field of KeeWeb.
func displayURL(u string) string {
	if strings.HasPrefix(strings.ToLower(u), "https://") {
		return u[len("https://"):]
	}
	return u
}

// urlScheme is the protocol of a website field: "" for a text with none, like "apple.com", which KeeWeb opens as
// https, and the lower case protocol otherwise.
func urlScheme(u string) (string, bool) {
	p, err := url.Parse(u)
	if err != nil {
		// something like "example.com:8080": the part before the colon reads as a protocol that is not allowed
		return "?", true
	}
	return strings.ToLower(p.Scheme), true
}

// linkable reports whether KeeWeb makes a link of the text: it has no protocol, or http, https, ftp, ftps or mailto.
func linkable(u string) bool {
	sch, _ := urlScheme(u)
	switch sch {
	case "", "http", "https", "ftp", "ftps", "mailto":
		return true
	}
	return false
}

// addScheme puts https in front of an address that has no protocol.
func addScheme(u string) string {
	if sch, _ := urlScheme(u); sch == "" {
		return "https://" + u
	}
	return u
}

func currentValue(e *Entry, key, fallback string) string {
	switch key {
	case "UserName":
		return e.User
	case "Password":
		return e.Password
	case "URL":
		return e.URL
	case "Notes":
		return e.Notes
	case "Tags":
		return strings.Join(e.Tags, ", ")
	}
	return fallback
}

func (d *detailsView) passwordField(e *Entry) fyne.CanvasObject {
	shown := func() string {
		if d.shownSecrets["Password"] {
			return e.Password
		}
		return strings.Repeat("•", len([]rune(e.Password)))
	}
	gen := newIconButton(iconBolt, nil)
	gen.Pad = 2
	gen.W, gen.H = 36, valueRowHeight()
	gen.Hide()
	genOpen := false
	d.inlineNext = gen
	d.holdNext = func() bool { return genOpen }
	box, _, valueRow := d.valueBox(e, e.Password, false, true, shown, func(v string) {
		before := d.issueFor(e)
		e.Password = v
		if d.issueFor(e) != before {
			// The warning changes, so draw the entry again once the field has finished.
			go func() {
				time.Sleep(60 * time.Millisecond)
				fyne.Do(d.refresh)
			}()
		}
	}, nil, func(on bool) {
		if on {
			gen.Show()
			return
		}
		// Pressing the button takes the focus from the field before the press ends, so the button stays a moment to
		// receive it. It also stays while the generator is open.
		time.AfterFunc(700*time.Millisecond, func() {
			fyne.Do(func() {
				if !genOpen {
					gen.Hide()
				}
			})
		})
	})
	editor := d.lastEditor
	gen.OnTap = func() {
		genOpen = true
		var watch func()
		watch = func() {
			time.AfterFunc(400*time.Millisecond, func() {
				fyne.Do(func() {
					if d.a.win.Canvas().Overlays().Top() != nil {
						watch()
						return
					}
					genOpen = false
					// The edit goes on after the generator closes, with the keyboard.
					if editor.Hidden {
						gen.Hide()
					} else {
						d.a.win.Canvas().Focus(editor)
					}
				})
			})
		}
		watch()
		d.a.generatorFor(gen, editor.Text, func(p string) {
			editor.SetText(p)
			editor.CursorColumn = len([]rune(p))
			editor.Refresh()
		})
	}
	opts := d.optionsButton("Password", func() string { return e.Password }, true, valueRow)
	return container.New(fieldLayout{Aligned: true}, d.label("Password", func() string { return e.Password }), container.NewBorder(nil, nil, nil, container.NewCenter(opts), box))
}

func (d *detailsView) expiresField(e *Entry) fyne.CanvasObject {
	shown := func() string {
		if !e.Expires {
			return ""
		}
		s := e.Expiry.Local().Format(dateLayout)
		if e.Expired() {
			s += " (expired)"
		}
		return s
	}
	set := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			e.Expires = false
			return
		}
		for _, layout := range []string{"2006-01-02", dateLayout, "1/2/2006"} {
			if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
				e.Expires, e.Expiry = true, t
				return
			}
		}
	}
	initial := ""
	if e.Expires {
		initial = e.Expiry.Local().Format("2006-01-02")
	}
	box, _, valueRow := d.valueBox(e, initial, false, false, shown, set, func() { d.show(e) }, nil)
	// The calendar button opens a date picker, in place of the one that a browser gives the date input of KeeWeb.
	cal := newIconButton(iconCalendar, func() { d.pickDate(e) })
	cal.Tip = "Pick a date"
	cal.Pad, cal.IconPx = 1, 16
	cal.Hide()
	if !d.a.isMobile() && valueRow != nil {
		prev := valueRow.OnHover
		valueRow.OnHover = func(in bool) {
			if prev != nil {
				prev(in)
			}
			if in {
				cal.Show()
			} else {
				time.AfterFunc(500*time.Millisecond, func() {
					fyne.Do(func() {
						if !cal.hovered && !valueRow.hovered {
							cal.Hide()
						}
					})
				})
			}
		}
	} else {
		cal.Show()
	}
	return container.New(fieldLayout{Aligned: true}, d.label("Expires", func() string { return shown() }), container.NewBorder(nil, nil, nil, cal, box))
}

func (d *detailsView) customField(e *Entry, i int) fyne.CanvasObject {
	f := e.Custom[i]
	shown := func() string {
		if i >= len(e.Custom) || e.Custom[i].Key != f.Key {
			return ""
		}
		if e.Custom[i].Protected && !d.shownSecrets[f.Key] {
			return strings.Repeat("•", len([]rune(e.Custom[i].Value)))
		}
		return e.Custom[i].Value
	}
	var editNow bool
	var editEnd time.Time
	// While the value is edited, a lock at the end of it says whether the field is a password or a plain text.
	lockIcon := func() fyne.Resource {
		if f.Protected {
			return iconLock
		}
		return iconUnlock
	}
	lock := newIconButton(lockIcon(), nil)
	lock.W, lock.H = 36, valueRowHeight()
	lock.Pad = 2
	lock.KeepFocus = true
	lock.Tip = "Password field. Press to make it a plain text"
	if !f.Protected {
		lock.Tip = "Plain text field. Press to make it a password"
	}
	lock.Hide()
	d.inlineNext = lock
	// Like in KeeWeb, a custom field takes several lines, and emptying it removes it.
	box, start, valueRow := d.valueBox(e, f.Value, !f.Protected, f.Protected, shown, func(v string) {
		if i >= len(e.Custom) || e.Custom[i].Key != f.Key {
			return
		}
		if v == "" {
			e.Custom = append(e.Custom[:i:i], e.Custom[i+1:]...)
			later(func() { d.show(e) })
			return
		}
		e.Custom[i].Value = v
	}, nil, func(on bool) {
		editNow = on
		if on {
			lock.Show()
			return
		}
		editEnd = time.Now()
		// A press on the lock takes the focus from the value first, so the lock stays a moment.
		time.AfterFunc(700*time.Millisecond, func() { fyne.Do(lock.Hide) })
	})
	editor := d.lastEditor
	lock.OnTap = func() {
		if i >= len(e.Custom) || e.Custom[i].Key != f.Key {
			return
		}
		// What was typed is kept, the field changes its kind, and the edit goes on in the new kind of input.
		if editor.Text != "" {
			e.Custom[i].Value = editor.Text
		}
		e.Custom[i].Protected = !e.Custom[i].Protected
		d.pendingEdit = f.Key
		d.touch(e)
		d.show(e)
	}
	if d.pendingEdit == f.Key {
		d.pendingEdit = ""
		later(start)
	}
	current := func() string {
		if i >= len(e.Custom) {
			return ""
		}
		return e.Custom[i].Value
	}
	rename := func() {
		if i >= len(e.Custom) {
			return
		}
		d.a.promptText("Rename field", "Name", e.Custom[i].Key, func(name string) {
			name = strings.TrimSpace(name)
			if name == "" || name == e.Custom[i].Key {
				return
			}
			e.Custom[i].Key = nextFieldName(e, name)
			d.touch(e)
			d.show(e)
		})
	}
	custom := func() []popupRow {
		if i >= len(e.Custom) {
			return nil
		}
		lock, icon := "Lock this field", theme.VisibilityOffIcon()
		if e.Custom[i].Protected {
			lock, icon = "Unlock this field", theme.VisibilityIcon()
		}
		return []popupRow{
			{Icon: widget.NewIcon(icon), Text: lock, Action: func() {
				e.Custom[i].Protected = !e.Custom[i].Protected
				d.touch(e)
				d.show(e)
			}},
			{Icon: widget.NewIcon(theme.DocumentCreateIcon()), Text: "Rename", Action: rename},
		}
	}
	opts := d.optionsButton(f.Key, current, f.Protected, valueRow, custom)
	return container.New(fieldLayout{Aligned: true}, d.labelWhile(f.Key, current, func() bool { return editNow || time.Since(editEnd) < 500*time.Millisecond }, rename), container.NewBorder(nil, nil, nil, opts, box))
}

func (d *detailsView) addField(e *Entry) fyne.CanvasObject {
	hint := newCLabel("", theme.ColorNamePlaceHolder)
	row := newTapRow(hint, func() { d.addNewField(e, "New Field") })
	row.Pad = fyne.NewSize(2, 0)
	// KeeWeb shows the hint only while the pointer is over the row.
	row.OnHover = func(in bool) {
		if in {
			hint.SetText("click to add a new field")
		} else {
			hint.SetText("")
		}
	}
	if d.a.isMobile() {
		hint.SetText("")
	}
	more := newCLabel("more…", theme.ColorNamePlaceHolder)
	more.TrailAlign = true
	moreRow := newTapRow(more, nil)
	moreRow.Pad = fyne.NewSize(4, 0)
	moreRow.OnTap = func() { d.moreMenu(e, moreRow) }
	return container.New(fieldLayout{}, moreRow, row)
}

func newTapRowStatic(o fyne.CanvasObject) fyne.CanvasObject {
	r := newTapRow(o, nil)
	r.NoHover = true
	r.Pad = fyne.NewSize(4, 0)
	return r
}

func (d *detailsView) historyRow(e *Entry) fyne.CanvasObject {
	text := fmt.Sprintf("%d records", e.History)
	switch e.History {
	case 0:
		text = "empty"
	case 1:
		text = "1 record"
	}
	if e.histPushed && e.History > 0 {
		text += " (modified)"
	}
	var v fyne.CanvasObject
	if e.History > 0 {
		v = container.New(layout.NewCustomPaddedLayout(0, 0, 2, 0), newKWLink(text, theme.ColorNamePlaceHolder, func() { d.showHistory(e) }))
	} else {
		v = container.New(layout.NewCustomPaddedLayout(0, 0, 2, 0), newCLabel(text, theme.ColorNameForeground))
	}
	return container.New(fieldLayout{}, newTapRowStatic(mutedRight("History")), v)
}

func mutedRight(text string) *clabel {
	l := newCLabel(text, theme.ColorNamePlaceHolder)
	l.TrailAlign = true
	return l
}

// showHistory lists the saved states of an entry and lets the user revert to one or delete it, like KeeWeb.
func (d *detailsView) showHistory(e *Entry) {
	a := d.a
	var dlg *dialog.CustomDialog
	box := container.NewVBox(muted("Click entry history timeline point to view state"))
	for _, h := range e.states() {
		h := h
		when := fmtTime(timeOf(h.Times.LastModificationTime))
		fields := []string{h.GetTitle()}
		if u := h.GetContent("UserName"); u != "" {
			fields = append(fields, u)
		}
		revert := widget.NewButton("Revert to state", func() {
			dialog.NewCustomConfirm("Revert to this history state?", "Yes", "No", wrapLabel("Your current state will be saved to history."), func(ok bool) {
				if !ok {
					return
				}
				e.revertTo(h)
				dlg.Hide()
				a.foot.refresh()
				a.list.refresh()
				d.show(e)
			}, a.win).Show()
		})
		del := widget.NewButton("Delete state", func() {
			dialog.NewCustomConfirm("Delete this history state?", "Yes", "No", wrapLabel("You will not be able to restore it."), func(ok bool) {
				if !ok {
					return
				}
				e.deleteState(h)
				dlg.Hide()
				a.foot.refresh()
				d.show(e)
				d.showHistory(e)
			}, a.win).Show()
		})
		box.Add(container.NewVBox(widget.NewLabelWithStyle(when, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), wrapLabel(strings.Join(fields, " / ")), container.NewHBox(revert, del), widget.NewSeparator()))
	}
	sc := container.NewVScroll(box)
	sc.SetMinSize(fyne.NewSize(fyne.Min(360, a.win.Canvas().Size().Width-60), fyne.Min(360, a.win.Canvas().Size().Height-200)))
	dlg = dialog.NewCustom("History", "Close", sc, a.win)
	dlg.Show()
}

func (d *detailsView) moveToTrash(e *Entry) {
	a := d.a
	e.Vault.Delete(e)
	a.selected = nil
	a.showDetails = false
	a.refreshAll()
}

func (d *detailsView) deleteForever(e *Entry) {
	a := d.a
	dialog.NewConfirm("Delete from trash?", "You will not be able to put it back.\n\nTo quickly remove all items from trash, click Empty icon in Trash menu.", func(ok bool) {
		if !ok {
			return
		}
		e.Vault.Remove(e)
		a.selected = nil
		a.showDetails = false
		a.refreshAll()
	}, a.win).Show()
}

func (d *detailsView) addAttachment(e *Entry) {
	if e.Group.Trash {
		return
	}
	dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		name := r.URI().Name()
		data, err := readAll(r)
		if err != nil {
			d.a.showError("Error reading file", err)
			return
		}
		e.Attach = append(e.Attach, Attachment{Name: name, Data: data})
		d.touch(e)
		d.show(e)
	}, d.a.win).Show()
}

// attachmentMenu previews an attachment, like KeeWeb: an image or text is shown, and any file can be saved or deleted.
func (d *detailsView) attachmentMenu(e *Entry, i int) {
	a := d.a
	att := e.Attach[i]
	var dlg *dialog.CustomDialog
	var preview fyne.CanvasObject
	lower := strings.ToLower(att.Name)
	switch {
	case strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") || strings.HasSuffix(lower, ".gif"):
		img := canvas.NewImageFromReader(bytes.NewReader(att.Data), att.Name)
		img.FillMode = canvas.ImageFillContain
		img.SetMinSize(fyne.NewSize(240, 200))
		preview = img
	case utf8.Valid(att.Data) && len(att.Data) <= 200*1024:
		text := widget.NewLabel(string(att.Data))
		text.Wrapping = fyne.TextWrapBreak
		text.TextStyle = fyne.TextStyle{Monospace: true}
		text.Selectable = true
		sc := container.NewVScroll(text)
		sc.SetMinSize(fyne.NewSize(280, 200))
		preview = sc
	default:
		preview = container.NewCenter(sized(96, 96, widget.NewIcon(theme.NewDisabledResource(theme.FileIcon()))))
	}
	save := widget.NewButton("Save as…", func() {
		s := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
			if err != nil || w == nil {
				return
			}
			defer w.Close()
			_, _ = w.Write(att.Data)
		}, a.win)
		s.SetFileName(att.Name)
		s.Show()
	})
	del := widget.NewButton("Delete", func() {
		dlg.Hide()
		if i < len(e.Attach) {
			e.Attach = append(e.Attach[:i:i], e.Attach[i+1:]...)
			d.touch(e)
			d.show(e)
		}
	})
	del.Importance = widget.DangerImportance
	body := container.NewBorder(wrapLabel(att.Name), container.NewHBox(save, del), nil, nil, preview)
	dlg = dialog.NewCustom("Attachment", "Return to entry", body, a.win)
	size := a.win.Canvas().Size()
	dlg.Resize(fyne.NewSize(fyne.Min(520, size.Width-24), fyne.Min(420, size.Height-120)))
	dlg.Show()
}

// otpField shows the current one-time code, which refreshes every second. Clicking the name copies the code, and
// clicking the code edits the secret, like in KeeWeb.
func (d *detailsView) otpField(e *Entry, key string) fyne.CanvasObject {
	index := func() int {
		for i, f := range e.Custom {
			if f.Key == key {
				return i
			}
		}
		return -1
	}
	spec := func() string {
		if i := index(); i >= 0 {
			return e.Custom[i].Value
		}
		return ""
	}
	shown := func() string {
		c, err := totpCode(spec(), time.Now())
		if err != nil {
			return "invalid"
		}
		return c[:len(c)/2] + " " + c[len(c)/2:]
	}
	box, _, _ := d.valueBox(e, spec(), false, true, shown, func(v string) {
		if i := index(); i >= 0 && v != "" {
			e.Custom[i].Value = v
		}
	}, nil, nil)
	// The code changes every 30 seconds, so the field draws it again each second while it is on the screen.
	redraw := d.lastRefresh
	d.otpGen++
	gen := d.otpGen
	var tick func()
	tick = func() {
		if d.otpGen != gen || d.entry != e || index() < 0 || fyne.CurrentApp() != d.a.fa {
			return
		}
		redraw()
		time.AfterFunc(time.Second, func() { fyne.Do(tick) })
	}
	time.AfterFunc(time.Second, func() { fyne.Do(tick) })
	// The stopwatch next to the code runs smoothly, so it has its own faster loop.
	clock := newOtpClock()
	var run func()
	run = func() {
		if d.otpGen != gen || d.entry != e || index() < 0 || fyne.CurrentApp() != d.a.fa {
			return
		}
		s := spec()
		clock.set(totpLeft(s, time.Now()), time.Duration(totpPeriod(s))*time.Second)
		time.AfterFunc(80*time.Millisecond, func() { fyne.Do(run) })
	}
	run()
	return container.New(fieldLayout{Aligned: true}, d.label("One-time code", func() string {
		c, _ := totpCode(spec(), time.Now())
		return c
	}), container.NewBorder(nil, nil, nil, container.NewCenter(clock.Container), box))
}

// middleLayout gives its child at least H of height and centers it, like the 35 px field rows of KeeWeb on a phone.
type middleLayout struct{ H float32 }

func (l *middleLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	ms := objs[0].MinSize()
	if ms.Height < l.H {
		ms.Height = l.H
	}
	return ms
}

func (l *middleLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	h := objs[0].MinSize().Height
	objs[0].Move(fyne.NewPos(0, (size.Height-h)/2))
	objs[0].Resize(fyne.NewSize(size.Width, h))
}

// compactTheme gives the fields the thin padding of the KeeWeb fields.
type compactTheme struct{}

func (compactTheme) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (c compactTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return c.cur().Color(n, v)
}
func (c compactTheme) Font(s fyne.TextStyle) fyne.Resource     { return c.cur().Font(s) }
func (c compactTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return c.cur().Icon(n) }
func (c compactTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameInnerPadding {
		return 3
	}
	return c.cur().Size(n)
}
