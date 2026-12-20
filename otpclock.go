package main

import (
	"image/color"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
)

// totpPeriod is the number of seconds a one-time code lasts, 30 unless an otpauth URL says otherwise.
func totpPeriod(spec string) int64 {
	spec = strings.TrimSpace(spec)
	if strings.HasPrefix(spec, "otpauth://") {
		if u, err := url.Parse(spec); err == nil {
			if v, err := strconv.ParseInt(u.Query().Get("period"), 10, 64); err == nil && v > 0 {
				return v
			}
		}
	}
	return 30
}

// totpLeft is the time the current code has left.
func totpLeft(spec string, now time.Time) time.Duration {
	period := time.Duration(totpPeriod(spec)) * time.Second
	return period - time.Duration(now.UnixNano())%period
}

// otpClock is a stopwatch: a ring that empties clockwise while the code lasts, with the seconds left in the middle.
type otpClock struct {
	fyne.CanvasObject
	track *canvas.Arc
	ring  *canvas.Arc
	text  *canvas.Text
	box   *fyne.Container
}

const otpClockSize = 30

func newOtpClock() *otpClock {
	c := &otpClock{
		track: canvas.NewArc(0, 360, 0.82, color.Transparent),
		ring:  canvas.NewArc(0, 360, 0.82, color.Transparent),
		text:  canvas.NewText("", color.Transparent),
	}
	c.text.TextSize = 11
	c.text.Alignment = fyne.TextAlignCenter
	c.box = fyne.NewContainerWithoutLayout(c.track, c.ring, c.text)
	c.box.Resize(fyne.NewSize(otpClockSize, otpClockSize))
	c.CanvasObject = c.box
	return c
}

func (c *otpClock) MinSize() fyne.Size { return fyne.NewSize(otpClockSize, otpClockSize) }

// set draws the clock for a code that has left of its period.
func (c *otpClock) set(left, period time.Duration) {
	c.layout()
	frac := float32(left) / float32(period)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	fg := theme.Color(theme.ColorNameForeground)
	ring := theme.Color(theme.ColorNamePrimary)
	if left <= 5*time.Second {
		ring = theme.Color(theme.ColorNameError)
	}
	r, g, b, _ := fg.RGBA()
	c.track.FillColor = color.NRGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: 0x2800}
	c.ring.FillColor = ring
	c.ring.StartAngle, c.ring.EndAngle = 360*(1-frac), 360
	c.text.Color = fg
	// The seconds count down from the whole period to 1, as a stopwatch does.
	c.text.Text = strconv.Itoa(int((left + time.Second - 1) / time.Second))
	c.text.Refresh()
	c.track.Refresh()
	c.ring.Refresh()
}

func (c *otpClock) layout() {
	size := fyne.NewSize(otpClockSize, otpClockSize)
	for _, a := range []*canvas.Arc{c.track, c.ring} {
		a.Resize(size)
		a.Move(fyne.NewPos(otpClockSize/2, otpClockSize/2))
	}
	ts := c.text.MinSize()
	c.text.Resize(ts)
	c.text.Move(fyne.NewPos((otpClockSize-ts.Width)/2, (otpClockSize-ts.Height)/2))
}
