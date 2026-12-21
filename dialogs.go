package main

import (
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
	e := newBlurEntry()
	e.SetText(initial)
	e.PlaceHolder = label
	d := dialog.NewCustomConfirm(title, "OK", "Cancel", container.NewVBox(widget.NewLabel(label), e), func(ok bool) {
		if ok {
			done(strings.TrimSpace(e.Text))
		}
	}, a.win)
	e.OnSubmitted = func(string) { d.Confirm() }
	d.Resize(fyne.NewSize(320, d.MinSize().Height))
	d.Show()
	a.win.Canvas().Focus(e)
}

// genWidth is the width of the generator card, the 11 em and the padding of KeeWeb.
const genWidth = 190

// showGenerator opens the password generator under an anchor, or in the middle of the window.
func (a *App) showGenerator(anchor fyne.CanvasObject) { a.generatorFor(anchor, "", nil) }

// generatorFor shows the generator as a small card like KeeWeb does: the length, the preset, a slider, the sets of
// characters and the password with a Copy button. With use set, the button is OK and hands the password back, and
// current is the password that "like old password" derives its options from.
func (a *App) generatorFor(anchor fyne.CanvasObject, current string, use func(string)) {
	presets := append([]genOptions(nil), genPresets...)
	if current != "" {
		presets = append([]genOptions{derivedGen(current)}, presets...)
	}
	opts := presets[0]
	prefs := a.fa.Preferences()
	hidden := use == nil && prefs.Bool("generatorHidePassword")
	var password string
	result := widget.NewLabel("")
	result.TextStyle = fyne.TextStyle{Monospace: true}
	result.Alignment = fyne.TextAlignCenter
	result.Wrapping = fyne.TextWrapBreak
	show := func() {
		if hidden {
			result.SetText(strings.Repeat("•", len([]rune(password))))
		} else {
			result.SetText(password)
		}
	}
	regen := func() {
		password = opts.generate()
		show()
	}

	length := widget.NewSlider(0, float64(len(genLengths)-1))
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
		length.SetValue(float64(lengthIndex(opts.Length)))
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
		opts.Length = genLengths[int(v)]
		lengthLabel.SetText("Length: " + itoa(opts.Length))
		regen()
	}
	var names []string
	for _, p := range presets {
		names = append(names, p.Name)
	}
	preset := widget.NewSelect(names, func(s string) {
		for _, p := range presets {
			if p.Name == s {
				opts = p
				apply()
				regen()
			}
		}
	})
	preset.Selected = presets[0].Name
	apply()
	regen()

	var pop *widget.PopUp
	refresh := newIconButton(theme.ViewRefreshIcon(), regen)
	primary := widget.NewButton("Copy", func() { a.copyText(password, "Password") })
	if use != nil {
		primary = widget.NewButton("OK", func() {
			pop.Hide()
			use(password)
		})
	}
	primary.Importance = widget.HighImportance
	// The footer generator can hide the password, which KeeWeb offers with an eye.
	var eye *iconButton
	top := container.NewBorder(nil, nil, lengthLabel, container.NewHBox(refresh))
	if use == nil {
		eye = newIconButton(theme.VisibilityIcon(), nil)
		eye.OnTap = func() {
			hidden = !hidden
			prefs.SetBool("generatorHidePassword", hidden)
			if hidden {
				eye.SetIcon(theme.VisibilityOffIcon())
			} else {
				eye.SetIcon(theme.VisibilityIcon())
			}
			show()
		}
		if hidden {
			eye.SetIcon(theme.VisibilityOffIcon())
		}
		top = container.NewBorder(nil, nil, lengthLabel, container.NewHBox(eye, refresh))
	}
	body := container.New(layout.NewCustomPaddedLayout(10, 10, 12, 12), container.NewVBox(
		top,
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
	a.trackPopup(pop)
	pop.Resize(fyne.NewSize(genWidth, content.MinSize().Height))
	size := a.win.Canvas().Size()
	switch {
	case anchor == nil:
		pop.ShowAtPosition(fyne.NewPos((size.Width-genWidth)/2, (size.Height-pop.Size().Height)/2))
	default:
		ap := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
		x := ap.X + anchor.Size().Width - genWidth
		if ap.X < size.Width/2 {
			x = ap.X
		}
		x = fyne.Max(4, fyne.Min(x, size.Width-genWidth-4))
		y := ap.Y + anchor.Size().Height + 4
		if y+pop.Size().Height > size.Height {
			y = ap.Y - pop.Size().Height - 4
		}
		pop.ShowAtPosition(fyne.NewPos(x, fyne.Max(4, y)))
	}
}
