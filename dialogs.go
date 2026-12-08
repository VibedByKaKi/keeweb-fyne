package main

import (
	"crypto/rand"
	"math/big"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func newConfirm(title, body, confirm string, ok func(), a *App) dialog.Dialog {
	return dialog.NewCustomConfirm(title, confirm, "Cancel", widget.NewLabel(body), func(yes bool) {
		if yes {
			ok()
		}
	}, a.win)
}

// promptText asks for one line of text.
func (a *App) promptText(title, label, initial string, done func(string)) {
	e := widget.NewEntry()
	e.SetText(initial)
	e.PlaceHolder = label
	d := dialog.NewCustomConfirm(title, "OK", "Cancel", container.NewVBox(widget.NewLabel(label), e), func(ok bool) {
		if ok {
			done(strings.TrimSpace(e.Text))
		}
	}, a.win)
	d.Resize(fyne.NewSize(320, d.MinSize().Height))
	d.Show()
	a.win.Canvas().Focus(e)
}

// Generator options, the same set as the default KeeWeb preset.
type genOptions struct {
	Length                                                   int
	Upper, Lower, Digits, Special, Brackets, High, Ambiguous bool
}

func defaultGen() genOptions {
	return genOptions{Length: 16, Upper: true, Lower: true, Digits: true}
}

const (
	setUpper   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	setLower   = "abcdefghijklmnopqrstuvwxyz"
	setDigits  = "0123456789"
	setSpecial = "!@#$%^&*_+-=,.:;?"
	setBracket = "()[]{}<>"
	setAmbig   = "O0Il1|"
)

func (o genOptions) charset() string {
	var b strings.Builder
	if o.Upper {
		b.WriteString(setUpper)
	}
	if o.Lower {
		b.WriteString(setLower)
	}
	if o.Digits {
		b.WriteString(setDigits)
	}
	if o.Special {
		b.WriteString(setSpecial)
	}
	if o.Brackets {
		b.WriteString(setBracket)
	}
	if o.High {
		b.WriteString("¡¢£¤¥¦§©ª«¬®¯°±²³µ¶·¹º»¼½¾¿ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞß")
	}
	set := b.String()
	if !o.Ambiguous {
		var out []rune
		for _, r := range set {
			if !strings.ContainsRune(setAmbig, r) {
				out = append(out, r)
			}
		}
		set = string(out)
	}
	return set
}

func (o genOptions) generate() string {
	runes := []rune(o.charset())
	if len(runes) == 0 {
		return ""
	}
	out := make([]rune, o.Length)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(runes))))
		if err != nil {
			return ""
		}
		out[i] = runes[n.Int64()]
	}
	return string(out)
}

var genPresets = []struct {
	Name string
	Opts genOptions
}{
	{"default preset", defaultGen()},
	{"medium length", genOptions{Length: 24, Upper: true, Lower: true, Digits: true, Special: true}},
	{"long", genOptions{Length: 32, Upper: true, Lower: true, Digits: true, Special: true, Brackets: true}},
	{"4-digit PIN", genOptions{Length: 4, Digits: true}},
	{"128-bit hash", genOptions{Length: 32, Digits: true, Lower: true}},
	{"256-bit hash", genOptions{Length: 64, Digits: true, Lower: true}},
}

// showGenerator opens the password generator under an anchor, or in the middle of the window.
func (a *App) showGenerator(anchor fyne.CanvasObject) { a.generatorFor(anchor, nil) }

// generatorFor shows the generator as a small card like KeeWeb does: the length, the preset, a slider, the sets of
// characters and the password with a Copy button. With use set, the button is Use and hands the password back.
func (a *App) generatorFor(anchor fyne.CanvasObject, use func(string)) {
	opts := defaultGen()
	result := widget.NewLabel("")
	result.TextStyle = fyne.TextStyle{Monospace: true}
	result.Alignment = fyne.TextAlignCenter
	result.Wrapping = fyne.TextWrapBreak
	result.Selectable = true
	regen := func() { result.SetText(opts.generate()) }

	length := widget.NewSlider(4, 64)
	length.Step = 1
	lengthLabel := newCLabel("", theme.ColorNameForeground)
	lengthLabel.Natural = true
	mk := func(name string, p *bool) *widget.Check {
		c := widget.NewCheck(name, func(v bool) {
			*p = v
			regen()
		})
		return c
	}
	upper, lower, digits := mk("ABC", &opts.Upper), mk("abc", &opts.Lower), mk("123", &opts.Digits)
	special, brackets, high, ambig := mk("!@#", &opts.Special), mk("{(<", &opts.Brackets), mk("äæ±", &opts.High), mk("0Oo", &opts.Ambiguous)

	apply := func() {
		length.SetValue(float64(opts.Length))
		lengthLabel.SetText("Length: " + itoa(opts.Length))
		upper.SetChecked(opts.Upper)
		lower.SetChecked(opts.Lower)
		digits.SetChecked(opts.Digits)
		special.SetChecked(opts.Special)
		brackets.SetChecked(opts.Brackets)
		high.SetChecked(opts.High)
		ambig.SetChecked(opts.Ambiguous)
	}
	length.OnChanged = func(v float64) {
		opts.Length = int(v)
		lengthLabel.SetText("Length: " + itoa(opts.Length))
		regen()
	}
	var names []string
	for _, p := range genPresets {
		names = append(names, p.Name)
	}
	preset := widget.NewSelect(names, func(s string) {
		for _, p := range genPresets {
			if p.Name == s {
				opts = p.Opts
				apply()
				regen()
			}
		}
	})
	preset.Selected = genPresets[0].Name
	apply()
	regen()

	var pop *widget.PopUp
	refresh := newIconButton(theme.ViewRefreshIcon(), regen)
	primary := widget.NewButton("Copy", func() { a.copyText(result.Text, "Password") })
	if use != nil {
		primary = widget.NewButton("Use", func() {
			pop.Hide()
			use(result.Text)
		})
	}
	primary.Importance = widget.HighImportance
	body := container.New(layout.NewCustomPaddedLayout(10, 10, 12, 12), container.NewVBox(
		container.NewBorder(nil, nil, lengthLabel, refresh),
		preset, length,
		container.NewGridWithColumns(2, upper, lower, digits, special, brackets, high, ambig),
		result,
		primary,
	))
	card := canvas.NewRectangle(theme.Color(theme.ColorNameMenuBackground))
	card.CornerRadius = 4
	card.StrokeColor = theme.Color(theme.ColorNameSeparator)
	card.StrokeWidth = 1
	content := container.NewStack(card, container.NewThemeOverride(body, compactTheme{}))
	pop = widget.NewPopUp(content, a.win.Canvas())
	pop.Resize(fyne.NewSize(260, content.MinSize().Height))
	size := a.win.Canvas().Size()
	switch {
	case anchor == nil:
		pop.ShowAtPosition(fyne.NewPos((size.Width-260)/2, (size.Height-pop.Size().Height)/2))
	default:
		ap := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
		x := ap.X + anchor.Size().Width - 260
		if ap.X < size.Width/2 {
			x = ap.X
		}
		x = fyne.Max(4, fyne.Min(x, size.Width-264))
		y := ap.Y + anchor.Size().Height + 4
		if y+pop.Size().Height > size.Height {
			y = ap.Y - pop.Size().Height - 4
		}
		pop.ShowAtPosition(fyne.NewPos(x, fyne.Max(4, y)))
	}
}
