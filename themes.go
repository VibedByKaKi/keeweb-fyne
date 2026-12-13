package main

import (
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// kwTheme holds the values a KeeWeb theme sets in its stylesheet (app/styles/themes). The other colors of a theme
// come from the formulas in app/styles/base/_theme-vars.scss, which colorsOf repeats.
type kwTheme struct {
	Key, Name                        string
	Background, Medium, Text, Action string
	Error                            string
	Mute, LightBorder                float64 // percent, default 30 and 20
	Shift                            float64 // color-lightness-shift, 0 to 1
	// Overrides that the dark and light themes set on top of the formulas.
	Secondary, Selected, SelectedOnSecondary, Border string
}

// The twelve themes of KeeWeb, in the order of its settings page.
var kwThemes = []kwTheme{
	{Key: "dark", Name: "Dark", Background: "#1e1e1e", Medium: "#b7b7b8", Text: "#f7f7f7", Action: "#317ef6", Error: "#ec655a",
		Secondary: "#2d2d2e", Selected: "#2463c8", SelectedOnSecondary: "#403f40", Border: "#444445"},
	{Key: "light", Name: "Light", Background: "#f6f6f6", Medium: "#4c4c4c", Text: "#303030", Action: "#3063d4", Error: "#ec655a", Mute: 50,
		Secondary: "#efefef", Selected: "#2366d9", SelectedOnSecondary: "#d6d6d6", Border: "#dedede"},
	{Key: "fb", Name: "Dark blue", Background: "#282c34", Medium: "#abb2bf", Text: "#d7dae0", Action: "#528bff", Error: "#c34034"},
	{Key: "bl", Name: "Light blue", Background: "#e5e8ec", Medium: "#383b48", Text: "#282c34", Action: "#528bff", Error: "#c34034", Mute: 50},
	{Key: "db", Name: "Dark brown", Background: "#342f2e", Medium: "#fed9d8", Text: "#ffeae9", Action: "#2c9957", Error: "#fd6d67"},
	{Key: "lb", Name: "Light brown", Background: "#fcf0e8", Medium: "#454040", Text: "#342f2e", Action: "#2c9957", Error: "#fd6d67", Mute: 50},
	{Key: "te", Name: "Terminal", Background: "#222222", Medium: "#999999", Text: "#eeeeee", Action: "#13a453", Error: "#c34034"},
	{Key: "lt", Name: "Terminal light", Background: "#eeeeee", Medium: "#444444", Text: "#222222", Action: "#13a453", Error: "#c34034", Mute: 50},
	{Key: "hc", Name: "High contrast", Background: "#fafafa", Medium: "#050505", Text: "#050505", Action: "#1e5db8", Error: "#e74859", Mute: 60, LightBorder: 50,
		Selected: "#1e5db8"},
	{Key: "dc", Name: "Dark contrast", Background: "#050505", Medium: "#fafafa", Text: "#fafafa", Action: "#1e5db8", Error: "#e74859", Mute: 60, LightBorder: 50,
		Selected: "#1e5db8"},
	{Key: "sd", Name: "Solarized dark", Background: "#002b36", Medium: "#93a1a1", Text: "#839496", Action: "#859900", Error: "#dc322f", Mute: 60, Shift: 0.5},
	{Key: "sl", Name: "Solarized light", Background: "#fdf6e3", Medium: "#586e75", Text: "#657b83", Action: "#859900", Error: "#dc322f", Mute: 60},
}

func hexColor(s string) color.NRGBA {
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	n, _ := strconv.ParseUint(s, 16, 32)
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

// mix is the Sass function: weight percent of a and the rest of b.
func mix(a, b color.NRGBA, weight float64) color.NRGBA {
	w := weight / 100
	f := func(x, y uint8) uint8 { return uint8(float64(x)*w + float64(y)*(1-w) + 0.5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// palette is every color of a theme that the app uses.
type palette struct {
	Background, Text, Muted, Action, Error                             color.NRGBA
	Secondary, Selected, SelectedOnSecondary, Hover, Unselected, Input color.NRGBA
	BaseBorder, LightBorder, ActionText                                color.NRGBA
}

func (t kwTheme) colors() palette {
	bg, text, medium, action := hexColor(t.Background), hexColor(t.Text), hexColor(t.Medium), hexColor(t.Action)
	mute, light := t.Mute, t.LightBorder
	if mute == 0 {
		mute = 30
	}
	if light == 0 {
		light = 20
	}
	p := palette{
		Background:          bg,
		Text:                text,
		Muted:               mix(medium, bg, mute),
		Action:              action,
		Error:               hexColor(t.Error),
		Secondary:           mix(medium, bg, 10),
		Selected:            mix(action, bg, 85),
		SelectedOnSecondary: mix(medium, bg, 30),
		Hover:               mix(medium, bg, 14),
		Unselected:          mix(medium, bg, 9),
		Input:               mix(medium, bg, 3),
		BaseBorder:          mix(medium, bg, 50),
		LightBorder:         mix(medium, bg, light),
	}
	if t.Secondary != "" {
		p.Secondary = hexColor(t.Secondary)
	}
	if t.Selected != "" {
		p.Selected = hexColor(t.Selected)
	}
	if t.SelectedOnSecondary != "" {
		p.SelectedOnSecondary = hexColor(t.SelectedOnSecondary)
	}
	if t.Border != "" {
		p.LightBorder = withAlpha(hexColor(t.Border), 178)
	}
	// text-contrast-color: the text on an action colored area is the theme text, or the background when the
	// action color is too light.
	if lightness(action)-t.Shift >= lightness(bg) {
		p.ActionText = text
	} else {
		p.ActionText = bg
	}
	return p
}

func lightness(c color.NRGBA) float64 {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	return (hi + lo) / 2
}

// ColorNameMenuSelected is the highlight of the active menu item, which KeeWeb draws in another color than the list.
const ColorNameMenuSelected fyne.ThemeColorName = "keewebMenuSelected"

// ColorNameListSelected is the highlight of the selected entry in the list, with text in ForegroundOnPrimary.
const ColorNameListSelected fyne.ThemeColorName = "keewebListSelected"

// appTheme is the default Fyne theme with the colors of a KeeWeb theme. With no fixed theme it follows the system,
// the way the default of KeeWeb does: its Dark theme in the dark variant and its Light theme in the light one.
type appTheme struct {
	base        fyne.Theme
	fixed       *palette
	dark, light palette
}

func (t *appTheme) Font(s fyne.TextStyle) fyne.Resource     { return t.base.Font(s) }
func (t *appTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return t.base.Icon(n) }

// fontStep is the Font size of Settings: 0 is Normal, 1 is Large and 2 is Largest, which add 2 px each like KeeWeb.
var fontStep int

// Size gives the interface the 12 to 14 px text of KeeWeb, instead of the 14 px of the Fyne default.
func (t *appTheme) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameText {
		if fyne.CurrentDevice().IsMobile() {
			return 14 + float32(fontStep)*2
		}
		return 13 + float32(fontStep)*2
	}
	return t.base.Size(n)
}

func (t *appTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	p := t.fixed
	if p == nil {
		if v == theme.VariantLight {
			p = &t.light
		} else {
			p = &t.dark
		}
	}
	switch n {
	case theme.ColorNameBackground, theme.ColorNameOverlayBackground:
		return p.Background
	case theme.ColorNameForeground:
		return p.Text
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return p.Muted
	case theme.ColorNameHeaderBackground, theme.ColorNameMenuBackground:
		return p.Secondary
	case theme.ColorNameSelection:
		return mix(p.Action, p.Background, 40)
	case ColorNameMenuSelected:
		return p.SelectedOnSecondary
	case ColorNameListSelected:
		return p.Selected
	case theme.ColorNameHover:
		return p.Hover
	case theme.ColorNameButton:
		return p.Unselected
	case theme.ColorNameDisabledButton:
		return p.Secondary
	case theme.ColorNamePressed:
		return p.SelectedOnSecondary
	case theme.ColorNameInputBackground:
		return p.Input
	case theme.ColorNameInputBorder:
		return p.BaseBorder
	case theme.ColorNameSeparator:
		return p.LightBorder
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return p.Action
	case theme.ColorNameFocus:
		return withAlpha(p.Action, 110)
	case theme.ColorNameForegroundOnPrimary:
		return p.ActionText
	case theme.ColorNameError:
		return p.Error
	case theme.ColorNameScrollBar:
		return withAlpha(p.Muted, 160)
	}
	return t.base.Color(n, v)
}

// themeNames are the entries of the theme list: System, then the KeeWeb themes.
func themeNames() []string {
	out := []string{"System"}
	for _, t := range kwThemes {
		out = append(out, t.Name)
	}
	return out
}

func themeByName(name string) *kwTheme {
	for i := range kwThemes {
		if kwThemes[i].Name == name {
			return &kwThemes[i]
		}
	}
	return nil
}

// themeFor builds the theme with the given name, and the Fyne default for any other name.
func themeFor(name string) fyne.Theme {
	t := &appTheme{base: theme.DefaultTheme(), dark: kwThemes[0].colors(), light: kwThemes[1].colors()}
	if k := themeByName(name); k != nil {
		p := k.colors()
		t.fixed = &p
	}
	return t
}

func applyTheme(fa fyne.App, name string) {
	fontStep = fa.Preferences().Int("fontSize")
	fa.Settings().SetTheme(themeFor(name))
}
