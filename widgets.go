package main

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Sizes taken from the KeeWeb stylesheet, where 1em is 12px.
const (
	menuWidth      = 180
	listWidth      = 300
	footerHeight   = 46
	searchHeight   = 57
	listItemHeight = 48
	menuItemHeight = 33
	mobileWidth    = 620
	fieldLabelW    = 98
	asideWidth     = 310
	headerHeight   = 57
)

// tapRow is a row that highlights on hover and selection and reports taps.
type tapRow struct {
	widget.BaseWidget
	content  fyne.CanvasObject
	bg       *canvas.Rectangle
	OnTap    func()
	OnSecond func(pos fyne.Position)
	OnHover  func(in bool)
	// OnDrag and OnDragEnd are called while the row is dragged, on a desktop.
	OnDrag    func(*fyne.DragEvent)
	OnDragEnd func()
	OnTapAt   func(pos fyne.Position)
	Selected  bool
	Pad       fyne.Size
	MinHeight float32
	hovered   bool
	NoHover   bool
	SelName   fyne.ThemeColorName
	// Link, when set, gives the address and the width of a link that this row shows. The web build overlays it.
	Link func() (string, float32)
	// LinkLines gives the width of each line of a link that wraps, for a text that has room for avail.
	LinkLines func(avail float32) []float32
	// DragText, when set, is the text that a drag of this row carries to another page of the browser.
	DragText func() string
	// TopLine, when set, puts the content at the top, with its first line where a single line is in a row this high.
	TopLine float32
	line    underline
}

func newTapRow(content fyne.CanvasObject, onTap func()) *tapRow {
	r := &tapRow{content: content, OnTap: onTap, bg: canvas.NewRectangle(color.Transparent), Pad: fyne.NewSize(9, 4), line: newUnderline()}
	r.bg.CornerRadius = theme.InputRadiusSize()
	r.ExtendBaseWidget(r)
	return r
}

func (r *tapRow) CreateRenderer() fyne.WidgetRenderer { return &tapRowRenderer{r: r} }

func (r *tapRow) Tapped(e *fyne.PointEvent) {
	markActive()
	if r.OnTapAt != nil {
		r.OnTapAt(e.Position)
		return
	}
	if r.OnTap != nil {
		r.OnTap()
	}
}

// The row is not DoubleTappable on purpose. On a phone Fyne holds every tap on such a widget back for 300 ms, and drops
// a tap on another widget that comes in that time, so the second of two quick copies did nothing.

func (r *tapRow) TappedSecondary(e *fyne.PointEvent) {
	markActive()
	if r.OnSecond != nil {
		r.OnSecond(e.AbsolutePosition)
	}
}

func (r *tapRow) MouseIn(*desktop.MouseEvent) {
	r.hovered = true
	if r.OnHover != nil {
		r.OnHover(true)
	}
	r.Refresh()
}
func (r *tapRow) MouseMoved(*desktop.MouseEvent) { markActive() }
func (r *tapRow) MouseOut() {
	r.hovered = false
	if r.OnHover != nil {
		r.OnHover(false)
	}
	r.Refresh()
}
func (r *tapRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (r *tapRow) SetSelected(v bool) {
	if r.Selected != v {
		r.Selected = v
		r.Refresh()
	}
}

type tapRowRenderer struct{ r *tapRow }

func (t *tapRowRenderer) Layout(s fyne.Size) {
	t.r.bg.Move(fyne.NewPos(0, 0))
	t.r.bg.Resize(s)
	ms := t.r.content.MinSize()
	h := ms.Height
	if h > s.Height-2*t.r.Pad.Height {
		h = s.Height - 2*t.r.Pad.Height
	}
	top := (s.Height - h) / 2
	if t.r.TopLine > 0 {
		// A text of several lines starts where a single line is centered, so the name of the field is level with it.
		top = (t.r.TopLine - (fyne.MeasureText("Hg", theme.TextSize(), fyne.TextStyle{}).Height + 2*3)) / 2
		if top < 0 {
			top = 0
		}
	}
	t.r.content.Move(fyne.NewPos(t.r.Pad.Width, top))
	t.r.content.Resize(fyne.NewSize(s.Width-2*t.r.Pad.Width, h))
	// A link has the dotted underline of the a of KeeWeb.
	var lineW float32
	if t.r.Link != nil {
		if u, w := t.r.Link(); u != "" {
			lineW = w - 2*t.r.Pad.Width - 6
		}
	}
	th := fyne.MeasureText("Hg", theme.TextSize(), fyne.TextStyle{}).Height
	c := theme.Color(theme.ColorNameForeground)
	if t.r.LinkLines != nil && lineW > 0 {
		if lines := t.r.LinkLines(s.Width - 2*t.r.Pad.Width - 6); len(lines) > 1 {
			t.r.line.layoutLines(t.r.Pad.Width, top+th+1, th, lines, c)
			return
		}
	}
	t.r.line.layout(t.r.Pad.Width, top+th+1, lineW, c, t.r.hovered)
}

func (t *tapRowRenderer) MinSize() fyne.Size {
	ms := t.r.content.MinSize()
	h := ms.Height + 2*t.r.Pad.Height
	if h < t.r.MinHeight {
		h = t.r.MinHeight
	}
	return fyne.NewSize(ms.Width+2*t.r.Pad.Width, h)
}

func (t *tapRowRenderer) Refresh() {
	switch {
	case t.r.Selected:
		name := t.r.SelName
		if name == "" {
			name = theme.ColorNameSelection
		}
		t.r.bg.FillColor = theme.Color(name)
	case t.r.hovered && !t.r.NoHover:
		t.r.bg.FillColor = theme.Color(theme.ColorNameHover)
	default:
		t.r.bg.FillColor = color.Transparent
	}
	t.r.bg.Refresh()
	t.r.content.Refresh()
	t.Layout(t.r.Size())
	t.r.line.refresh()
}

func (t *tapRowRenderer) Objects() []fyne.CanvasObject {
	return append([]fyne.CanvasObject{t.r.bg, t.r.content}, t.r.line.objects()...)
}
func (t *tapRowRenderer) Destroy() {}

// iconButton is a flat icon that reports taps.
type iconButton struct {
	widget.BaseWidget
	icon    *widget.Icon
	OnTap   func()
	hovered bool
	// KeepFocus makes a press on the button leave the focus where it is.
	KeepFocus bool
	// OnHover is called when the pointer enters or leaves the button.
	OnHover func(bool)
	// Tip is the text that shows under the button while the pointer is over it.
	Tip    string
	tip    tipState
	Pad    float32
	bg     *canvas.Rectangle
	W, H   float32
	IconPx float32
	// Selected draws the button with the selection color.
	Selected bool
}

func newIconButton(res fyne.Resource, onTap func()) *iconButton {
	b := &iconButton{icon: widget.NewIcon(res), OnTap: onTap, Pad: 8, bg: canvas.NewRectangle(color.Transparent)}
	b.bg.CornerRadius = theme.InputRadiusSize()
	b.ExtendBaseWidget(b)
	return b
}

func (b *iconButton) SetIcon(res fyne.Resource) { b.icon.SetResource(res) }

// KeepsFocus tells the Android driver that a press on this button leaves the focus where it is, so that the keyboard of
// an input stays up while the button works.
func (b *iconButton) KeepsFocus() bool { return b.KeepFocus }

func (b *iconButton) iconSize() float32 {
	if b.IconPx > 0 {
		return b.IconPx
	}
	return theme.IconInlineSize()
}

func (b *iconButton) CreateRenderer() fyne.WidgetRenderer { return &iconButtonRenderer{b: b} }
func (b *iconButton) Tapped(*fyne.PointEvent) {
	markActive()
	b.tip.disarm()
	if b.OnTap != nil {
		b.OnTap()
	}
}
func (b *iconButton) MouseIn(*desktop.MouseEvent) {
	b.hovered = true
	b.tip.arm(b, b.Tip)
	b.Refresh()
	if b.OnHover != nil {
		b.OnHover(true)
	}
}
func (b *iconButton) MouseMoved(*desktop.MouseEvent) { markActive() }
func (b *iconButton) MouseOut() {
	b.hovered = false
	b.tip.disarm()
	b.Refresh()
	if b.OnHover != nil {
		b.OnHover(false)
	}
}
func (b *iconButton) Cursor() desktop.Cursor { return desktop.PointerCursor }

type iconButtonRenderer struct{ b *iconButton }

func (r *iconButtonRenderer) Layout(s fyne.Size) {
	r.b.bg.Resize(s)
	is := r.b.iconSize()
	if s.Width < is || s.Height < is {
		r.b.icon.Resize(fyne.NewSize(0, 0))
		return
	}
	r.b.icon.Resize(fyne.NewSize(is, is))
	r.b.icon.Move(fyne.NewPos((s.Width-is)/2, (s.Height-is)/2))
}
func (r *iconButtonRenderer) MinSize() fyne.Size {
	is := r.b.iconSize()
	w, h := is+2*r.b.Pad, is+2*r.b.Pad
	if r.b.W > w {
		w = r.b.W
	}
	if r.b.H > h {
		h = r.b.H
	}
	return fyne.NewSize(w, h)
}
func (r *iconButtonRenderer) Refresh() {
	if r.b.Selected {
		r.b.bg.FillColor = theme.Color(theme.ColorNameSelection)
	} else if r.b.hovered {
		r.b.bg.FillColor = theme.Color(theme.ColorNameHover)
	} else {
		r.b.bg.FillColor = color.Transparent
	}
	r.b.bg.Refresh()
	r.b.icon.Refresh()
}
func (r *iconButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.b.bg, r.b.icon}
}
func (r *iconButtonRenderer) Destroy() {}

// blurEntry is an entry that reports when it loses focus.
type blurEntry struct {
	widget.Entry
	OnBlur func()
	// OnKey sees a key before the entry does and returns true when it used it.
	OnKey func(*fyne.KeyEvent) bool
}

func newBlurEntry() *blurEntry {
	e := &blurEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func newBlurPassword() *blurEntry {
	e := &blurEntry{}
	e.Password = true
	// Every character of a password is as wide as the next, so that the eye can count them.
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.ExtendBaseWidget(e)
	return e
}

func (e *blurEntry) TypedRune(r rune) {
	markActive()
	e.Entry.TypedRune(r)
}

func (e *blurEntry) TypedKey(k *fyne.KeyEvent) {
	markActive()
	if e.OnKey != nil && e.OnKey(k) {
		return
	}
	e.Entry.TypedKey(k)
}

// TypedShortcut sends the app shortcuts, such as Ctrl+S, on to the app, like they work when no entry has the focus.
func (e *blurEntry) TypedShortcut(s fyne.Shortcut) {
	if cs, ok := s.(*desktop.CustomShortcut); ok && shortcutHook != nil && shortcutHook(cs) {
		return
	}
	e.Entry.TypedShortcut(s)
}

func (e *blurEntry) FocusLost() {
	e.Entry.FocusLost()
	if e.OnBlur != nil {
		e.OnBlur()
	}
}

// fixedLayout lays out children at their own min size, left to right.
type rowLayout struct {
	Gap float32
	// Stretch is the index of the child that takes the remaining width, or -1.
	Stretch int
}

func (l *rowLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	var used float32
	n := 0
	for i, o := range objs {
		if !o.Visible() || i == l.Stretch {
			continue
		}
		used += o.MinSize().Width
		n++
	}
	if l.Stretch >= 0 && l.Stretch < len(objs) && objs[l.Stretch].Visible() {
		n++
	}
	if n > 1 {
		used += l.Gap * float32(n-1)
	}
	var x float32
	for i, o := range objs {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		wd := ms.Width
		if i == l.Stretch {
			wd = size.Width - used
			if wd < 0 {
				wd = 0
			}
		}
		h := ms.Height
		o.Resize(fyne.NewSize(wd, h))
		o.Move(fyne.NewPos(x, (size.Height-h)/2))
		x += wd + l.Gap
	}
}

func (l *rowLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	var w, h float32
	n := 0
	for _, o := range objs {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		w += ms.Width
		if ms.Height > h {
			h = ms.Height
		}
		n++
	}
	if n > 1 {
		w += l.Gap * float32(n-1)
	}
	return fyne.NewSize(w, h)
}

// sizedBox gives its single child a fixed minimum size.
type sizedLayout struct{ W, H float32 }

func (l *sizedLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

func (l *sizedLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	w, h := l.W, l.H
	for _, o := range objs {
		ms := o.MinSize()
		if ms.Width > w {
			w = ms.Width
		}
		if ms.Height > h {
			h = ms.Height
		}
	}
	return fyne.NewSize(w, h)
}

func sized(w, h float32, o fyne.CanvasObject) fyne.CanvasObject {
	return fyne.NewContainerWithLayout(&sizedLayout{W: w, H: h}, o)
}

func muted(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func ellipsis(l *widget.Label) *widget.Label {
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

// clabel is a one line label without the padding of widget.Label. It draws the text in a theme color and
// shortens it with an ellipsis when it does not fit.
type clabel struct {
	widget.BaseWidget
	text       *canvas.Text
	full       string
	colorName  fyne.ThemeColorName
	size       float32
	HideCut    bool
	Suppress   func() bool
	Natural    bool
	Center     bool
	TrailAlign bool
}

func newCLabel(text string, colorName fyne.ThemeColorName) *clabel {
	l := &clabel{text: canvas.NewText(text, color.Transparent), full: text, colorName: colorName}
	l.ExtendBaseWidget(l)
	return l
}

func (l *clabel) textSize() float32 {
	if l.size > 0 {
		return l.size
	}
	return theme.TextSize()
}

// SetSize scales the text relative to the theme text size.
func (l *clabel) SetSize(factor float32) {
	l.size = theme.TextSize() * factor
	l.Refresh()
}

func (l *clabel) SetText(s string) {
	if l.full == s {
		return
	}
	l.full = s
	l.Refresh()
}

func (l *clabel) SetStyle(s fyne.TextStyle) {
	l.text.TextStyle = s
	l.Refresh()
}

func (l *clabel) SetColorName(n fyne.ThemeColorName) {
	l.colorName = n
	l.Refresh()
}

func (l *clabel) CreateRenderer() fyne.WidgetRenderer { return &clabelRenderer{l: l} }

type clabelRenderer struct{ l *clabel }

func (r *clabelRenderer) MinSize() fyne.Size {
	s := fyne.MeasureText("Hg", r.l.textSize(), r.l.text.TextStyle)
	if r.l.Natural {
		return fyne.NewSize(fyne.MeasureText(r.l.full, r.l.textSize(), r.l.text.TextStyle).Width, s.Height)
	}
	return fyne.NewSize(8, s.Height)
}

func (r *clabelRenderer) fit(width float32) string {
	l := r.l
	if l.Suppress != nil && l.Suppress() {
		return ""
	}
	size, style := l.textSize(), l.text.TextStyle
	if fyne.MeasureText(l.full, size, style).Width <= width {
		return l.full
	}
	if l.HideCut {
		return ""
	}
	runes := []rune(l.full)
	for n := len(runes) - 1; n > 0; n-- {
		cut := string(runes[:n]) + "…"
		if fyne.MeasureText(cut, size, style).Width <= width {
			return cut
		}
	}
	return "…"
}

func (r *clabelRenderer) Layout(s fyne.Size) {
	l := r.l
	l.text.TextSize = l.textSize()
	l.text.Text = r.fit(s.Width)
	ts := fyne.MeasureText(l.text.Text, l.text.TextSize, l.text.TextStyle)
	x := float32(0)
	if l.TrailAlign {
		x = s.Width - ts.Width
	} else if l.Center {
		x = (s.Width - ts.Width) / 2
	}
	l.text.Move(fyne.NewPos(x, (s.Height-ts.Height)/2))
	l.text.Resize(fyne.NewSize(ts.Width, ts.Height))
}

func (r *clabelRenderer) Refresh() {
	r.l.text.Color = theme.Color(r.l.colorName)
	r.Layout(r.l.Size())
	r.l.text.Refresh()
}

func (r *clabelRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.l.text} }
func (r *clabelRenderer) Destroy()                     {}

// wrapLabel is a label that wraps at the word instead of running over the edge.
func wrapLabel(s string) *widget.Label {
	l := widget.NewLabel(s)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// secondaryArea reports a right click or a long press on its content, when nothing inside takes it.
type secondaryArea struct {
	widget.BaseWidget
	content  fyne.CanvasObject
	OnSecond func(pos fyne.Position)
}

func newSecondaryArea(content fyne.CanvasObject, on func(pos fyne.Position)) *secondaryArea {
	s := &secondaryArea{content: content, OnSecond: on}
	s.ExtendBaseWidget(s)
	return s
}

func (s *secondaryArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(s.content)
}

func (s *secondaryArea) TappedSecondary(e *fyne.PointEvent) {
	if s.OnSecond != nil {
		s.OnSecond(e.AbsolutePosition)
	}
}

// shareLayout gives its child 60% of the width, like the .input-size-base of KeeWeb, and the whole width less 20 px on
// a narrow window.
type shareLayout struct{ a *App }

func (l shareLayout) width(w float32) float32 {
	if w < 900 {
		return w - 20
	}
	return w * 0.6
}

func (l shareLayout) MinSize(objs []fyne.CanvasObject) fyne.Size { return objs[0].MinSize() }

func (l shareLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(fyne.Max(l.width(size.Width), objs[0].MinSize().Width), objs[0].MinSize().Height))
}

// sixty wraps a field of a settings page so that it is as wide as the inputs of KeeWeb.
func (a *App) sixty(o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(shareLayout{a: a}, o)
}

// dragSep is the line between two panes, which the pointer can drag to change their width, like in KeeWeb. which is 1
// for the line after the menu and 2 for the one after the list.
type dragSep struct {
	widget.BaseWidget
	a     *App
	which int
}

func newDragSep(a *App, which int) *dragSep {
	d := &dragSep{a: a, which: which}
	d.ExtendBaseWidget(d)
	return d
}

func (d *dragSep) CreateRenderer() fyne.WidgetRenderer {
	return &dragSepRenderer{d: d, line: canvas.NewRectangle(theme.Color(theme.ColorNameSeparator))}
}

func (d *dragSep) Cursor() desktop.Cursor { return desktop.HResizeCursor }

func (d *dragSep) Dragged(e *fyne.DragEvent) {
	a := d.a
	if d.which == 1 {
		a.menuW = fyne.Max(130, fyne.Min(300, a.menuW+e.Dragged.DX))
	} else {
		a.listW = fyne.Max(200, fyne.Min(600, a.listW+e.Dragged.DX))
	}
	a.main.Refresh()
}

func (d *dragSep) DragEnd() {
	p := d.a.fa.Preferences()
	p.SetInt("menuViewWidth", int(d.a.menuW))
	p.SetInt("listViewWidth", int(d.a.listW))
}

type dragSepRenderer struct {
	d    *dragSep
	line *canvas.Rectangle
}

func (r *dragSepRenderer) Layout(s fyne.Size) {
	r.line.Move(fyne.NewPos((s.Width-1)/2, 0))
	r.line.Resize(fyne.NewSize(1, s.Height))
}
func (r *dragSepRenderer) MinSize() fyne.Size { return fyne.NewSize(1, 1) }
func (r *dragSepRenderer) Refresh() {
	r.line.FillColor = theme.Color(theme.ColorNameSeparator)
	r.line.Refresh()
}
func (r *dragSepRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.line} }
func (r *dragSepRenderer) Destroy()                     {}

// blurOnEnter makes Enter leave a field that applies its text as it is typed, like Enter does in the search field.
func (a *App) blurOnEnter(entries ...*blurEntry) {
	for _, e := range entries {
		e.OnSubmitted = func(string) { a.win.Canvas().Unfocus() }
	}
}

// urlLabel is a text that breaks into lines at its width, the way wrapLines does, so that the lines are known to
// whoever draws something under them. Fyne has no way to ask where its own label breaks a line.
type urlLabel struct {
	widget.BaseWidget
	text  string
	label *widget.Label
}

func newURLLabel(text string) *urlLabel {
	w := &urlLabel{text: text, label: widget.NewLabel("")}
	w.label.Wrapping = fyne.TextWrapOff
	w.ExtendBaseWidget(w)
	w.rewrap(300)
	return w
}

func (w *urlLabel) SetText(t string) {
	w.text = t
	w.rewrap(w.Size().Width)
	w.Refresh()
}

// rewrap breaks the text for a width, the same way the underline of a link finds its lines: the room is the width less
// the padding of the label at each side.
func (w *urlLabel) rewrap(width float32) {
	if width <= 0 {
		width = 300
	}
	w.label.SetText(strings.Join(wrapLines(w.text, width-6, theme.TextSize()), "\n"))
}

func (w *urlLabel) CreateRenderer() fyne.WidgetRenderer { return &urlLabelRenderer{w: w} }

type urlLabelRenderer struct{ w *urlLabel }

func (r *urlLabelRenderer) Layout(size fyne.Size) {
	r.w.rewrap(size.Width)
	r.w.label.Move(fyne.NewPos(0, 0))
	r.w.label.Resize(size)
}

func (r *urlLabelRenderer) MinSize() fyne.Size {
	return fyne.NewSize(50, r.w.label.MinSize().Height)
}

func (r *urlLabelRenderer) Refresh() {
	r.Layout(r.w.Size())
	r.w.label.Refresh()
}

func (r *urlLabelRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.w.label} }
func (r *urlLabelRenderer) Destroy()                     {}
