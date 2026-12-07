package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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
	asideWidth     = 254
	headerHeight   = 57
)

// tapRow is a row that highlights on hover and selection and reports taps.
type tapRow struct {
	widget.BaseWidget
	content   fyne.CanvasObject
	bg        *canvas.Rectangle
	OnTap     func()
	OnSecond  func(pos fyne.Position)
	OnHover   func(in bool)
	Selected  bool
	Pad       fyne.Size
	MinHeight float32
	hovered   bool
	NoHover   bool
}

func newTapRow(content fyne.CanvasObject, onTap func()) *tapRow {
	r := &tapRow{content: content, OnTap: onTap, bg: canvas.NewRectangle(color.Transparent), Pad: fyne.NewSize(9, 4)}
	r.bg.CornerRadius = theme.InputRadiusSize()
	r.ExtendBaseWidget(r)
	return r
}

func (r *tapRow) CreateRenderer() fyne.WidgetRenderer { return &tapRowRenderer{r: r} }

func (r *tapRow) Tapped(*fyne.PointEvent) {
	if r.OnTap != nil {
		r.OnTap()
	}
}

func (r *tapRow) TappedSecondary(e *fyne.PointEvent) {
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
func (r *tapRow) MouseMoved(*desktop.MouseEvent) {}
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
	t.r.content.Move(fyne.NewPos(t.r.Pad.Width, (s.Height-h)/2))
	t.r.content.Resize(fyne.NewSize(s.Width-2*t.r.Pad.Width, h))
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
		t.r.bg.FillColor = theme.Color(theme.ColorNameSelection)
	case t.r.hovered && !t.r.NoHover:
		t.r.bg.FillColor = theme.Color(theme.ColorNameHover)
	default:
		t.r.bg.FillColor = color.Transparent
	}
	t.r.bg.Refresh()
	t.r.content.Refresh()
}

func (t *tapRowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{t.r.bg, t.r.content}
}
func (t *tapRowRenderer) Destroy() {}

// iconButton is a flat icon that reports taps.
type iconButton struct {
	widget.BaseWidget
	icon    *widget.Icon
	OnTap   func()
	hovered bool
	Pad     float32
	bg      *canvas.Rectangle
	W, H    float32
}

func newIconButton(res fyne.Resource, onTap func()) *iconButton {
	b := &iconButton{icon: widget.NewIcon(res), OnTap: onTap, Pad: 8, bg: canvas.NewRectangle(color.Transparent)}
	b.bg.CornerRadius = theme.InputRadiusSize()
	b.ExtendBaseWidget(b)
	return b
}

func (b *iconButton) SetIcon(res fyne.Resource) { b.icon.SetResource(res) }

func (b *iconButton) CreateRenderer() fyne.WidgetRenderer { return &iconButtonRenderer{b: b} }
func (b *iconButton) Tapped(*fyne.PointEvent) {
	if b.OnTap != nil {
		b.OnTap()
	}
}
func (b *iconButton) MouseIn(*desktop.MouseEvent) {
	b.hovered = true
	b.Refresh()
}
func (b *iconButton) MouseMoved(*desktop.MouseEvent) {}
func (b *iconButton) MouseOut() {
	b.hovered = false
	b.Refresh()
}
func (b *iconButton) Cursor() desktop.Cursor { return desktop.PointerCursor }

type iconButtonRenderer struct{ b *iconButton }

func (r *iconButtonRenderer) Layout(s fyne.Size) {
	r.b.bg.Resize(s)
	is := theme.IconInlineSize()
	r.b.icon.Resize(fyne.NewSize(is, is))
	r.b.icon.Move(fyne.NewPos((s.Width-is)/2, (s.Height-is)/2))
}
func (r *iconButtonRenderer) MinSize() fyne.Size {
	is := theme.IconInlineSize()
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
	if r.b.hovered {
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
}

func newBlurEntry() *blurEntry {
	e := &blurEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func newBlurPassword() *blurEntry {
	e := &blurEntry{}
	e.Password = true
	e.ExtendBaseWidget(e)
	return e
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
