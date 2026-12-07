package main

import (
	"crypto/rand"
	"math/big"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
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

func (a *App) showGenerator() { a.generatorFor(nil) }

// generatorFor shows the generator. With use set, the dialog has a button that hands the password back.
func (a *App) generatorFor(use func(string)) {
	opts := defaultGen()
	result := widget.NewEntry()
	result.TextStyle = fyne.TextStyle{Monospace: true}
	regen := func() { result.SetText(opts.generate()) }

	length := widget.NewSlider(4, 64)
	lengthLabel := widget.NewLabel("")
	length.Step = 1
	checks := map[string]*widget.Check{}
	mk := func(name string, p *bool) *widget.Check {
		c := widget.NewCheck(name, func(v bool) {
			*p = v
			regen()
		})
		checks[name] = c
		return c
	}
	upper := mk("Uppercase latin letters", &opts.Upper)
	lower := mk("Lowercase latin letters", &opts.Lower)
	digits := mk("Digits", &opts.Digits)
	special := mk("Special symbols", &opts.Special)
	brackets := mk("Brackets", &opts.Brackets)
	high := mk("High ASCII characters", &opts.High)
	ambig := mk("Ambiguous symbols", &opts.Ambiguous)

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
	apply()
	regen()

	copyBtn := widget.NewButton("Copy", func() { a.copyText(result.Text, "Password") })
	newBtn := widget.NewButton("New password", regen)
	body := container.NewVBox(
		widget.NewLabel("Generator"), result,
		container.NewGridWithColumns(2, newBtn, copyBtn),
		preset, lengthLabel, length,
		upper, lower, digits, special, brackets, high, ambig,
	)
	confirm := "Close"
	var d dialog.Dialog
	if use != nil {
		d = dialog.NewCustomConfirm("Generate", "Use", "Cancel", body, func(ok bool) {
			if ok {
				use(result.Text)
			}
		}, a.win)
	} else {
		d = dialog.NewCustom("Generate", confirm, body, a.win)
	}
	d.Resize(fyne.NewSize(360, d.MinSize().Height))
	d.Show()
}
