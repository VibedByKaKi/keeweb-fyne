package main

import (
	"image/color"
	"net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// kwLink is a link like the a of KeeWeb: the text color, a dotted underline, and a solid one while the pointer is over it.
type kwLink struct {
	widget.BaseWidget
	text      string
	colorName fyne.ThemeColorName
	// URL is where the link goes. The web build lays a real link over it.
	URL     string
	OnTap   func()
	hovered bool
	label   *canvas.Text
	line    underline
}

func newKWLink(text string, colorName fyne.ThemeColorName, onTap func()) *kwLink {
	l := &kwLink{text: text, colorName: colorName, OnTap: onTap, label: canvas.NewText(text, color.Transparent), line: newUnderline()}
	l.ExtendBaseWidget(l)
	return l
}

// newURLLink is a link that opens an address.
func newURLLink(text, raw string) *kwLink {
	l := newKWLink(text, theme.ColorNameForeground, nil)
	l.URL = raw
	l.OnTap = func() {
		if u, err := url.Parse(raw); err == nil {
			_ = fyne.CurrentApp().OpenURL(u)
		}
	}
	return l
}

func (l *kwLink) CreateRenderer() fyne.WidgetRenderer {
	r := &kwLinkRenderer{l: l}
	r.Layout(fyne.NewSize(0, 0))
	return r
}
func (l *kwLink) Tapped(*fyne.PointEvent) {
	markActive()
	if l.OnTap != nil {
		l.OnTap()
	}
}
func (l *kwLink) MouseIn(*desktop.MouseEvent)    { l.hovered = true; l.Refresh() }
func (l *kwLink) MouseMoved(*desktop.MouseEvent) { markActive() }
func (l *kwLink) MouseOut()                      { l.hovered = false; l.Refresh() }
func (l *kwLink) Cursor() desktop.Cursor         { return desktop.PointerCursor }

type kwLinkRenderer struct{ l *kwLink }

func (r *kwLinkRenderer) textSize() fyne.Size {
	return fyne.MeasureText(r.l.text, theme.TextSize(), fyne.TextStyle{})
}

func (r *kwLinkRenderer) MinSize() fyne.Size {
	s := r.textSize()
	return fyne.NewSize(s.Width, s.Height+2)
}

func (r *kwLinkRenderer) Layout(size fyne.Size) {
	l := r.l
	ts := r.textSize()
	c := theme.Color(l.colorName)
	l.label.Text = l.text
	l.label.Color = c
	l.label.TextSize = theme.TextSize()
	l.label.Move(fyne.NewPos(0, 0))
	l.label.Resize(fyne.NewSize(size.Width, ts.Height))
	l.line.layout(0, ts.Height+1, ts.Width, c, l.hovered)
}

func (r *kwLinkRenderer) Refresh() {
	r.Layout(r.l.Size())
	r.l.label.Refresh()
	r.l.line.refresh()
}

func (r *kwLinkRenderer) Objects() []fyne.CanvasObject {
	return append([]fyne.CanvasObject{r.l.label}, r.l.line.objects()...)
}
func (r *kwLinkRenderer) Destroy() {}

// underline is the border-bottom of a link in KeeWeb: dotted, and solid while hovered.
type underline struct {
	dots  []fyne.CanvasObject
	solid *canvas.Rectangle
}

func newUnderline() underline { return underline{solid: canvas.NewRectangle(color.Transparent)} }

// layout places the line at x, y with the given width. The dots are 1 px squares 2 px apart.
func (u *underline) layout(x, y, w float32, c color.Color, solid bool) {
	fill, dot := color.Color(color.Transparent), c
	if solid {
		fill, dot = c, color.Transparent
	}
	u.solid.FillColor = fill
	u.solid.Move(fyne.NewPos(x, y))
	u.solid.Resize(fyne.NewSize(w, 1))
	n := 0
	if w > 0 {
		n = int(w/2) + 1
	}
	for len(u.dots) < n {
		u.dots = append(u.dots, canvas.NewRectangle(color.Transparent))
	}
	u.dots = u.dots[:n]
	for i, d := range u.dots {
		d.(*canvas.Rectangle).FillColor = dot
		d.Move(fyne.NewPos(x+float32(i)*2, y))
		d.Resize(fyne.NewSize(1, 1))
	}
}

// layoutLines draws the dotted line under each line of a text that wraps: widths are the widths of the lines, and step
// is the distance from one line to the next.
func (u *underline) layoutLines(x, y, step float32, widths []float32, c color.Color) {
	u.solid.FillColor = color.Transparent
	u.solid.Resize(fyne.NewSize(0, 0))
	n := 0
	for _, w := range widths {
		n += int(w/2) + 1
	}
	for len(u.dots) < n {
		u.dots = append(u.dots, canvas.NewRectangle(color.Transparent))
	}
	u.dots = u.dots[:n]
	i := 0
	for line, w := range widths {
		for k := 0; k < int(w/2)+1; k++ {
			d := u.dots[i].(*canvas.Rectangle)
			d.FillColor = c
			d.Move(fyne.NewPos(x+float32(k)*2, y+float32(line)*step))
			d.Resize(fyne.NewSize(1, 1))
			i++
		}
	}
}

func (u *underline) objects() []fyne.CanvasObject {
	return append([]fyne.CanvasObject{u.solid}, u.dots...)
}

func (u *underline) refresh() {
	u.solid.Refresh()
	for _, d := range u.dots {
		d.Refresh()
	}
}
