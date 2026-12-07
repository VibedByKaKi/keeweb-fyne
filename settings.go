package main

import (
	"image/color"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const appVersion = "1.0.0"

// variantTheme forces the light or dark variant of the default Fyne theme.
type variantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

func (t *variantTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(n, t.variant)
}

// settingsView replaces the list and details with the settings panel.
type settingsView struct {
	a       *App
	root    *fyne.Container
	section string
	content *fyne.Container
	menuBox *fyne.Container
}

func newSettingsView(a *App) *settingsView {
	s := &settingsView{a: a, section: "General"}
	s.menuBox = container.NewVBox()
	s.content = container.NewStack()
	s.root = container.NewStack()
	s.root.Hide()
	return s
}

func (a *App) openSettings(section string) {
	a.settings.section = section
	a.panel = "settings"
	a.settings.refresh()
	a.updateScreens()
}

func (s *settingsView) item(title string, section string, icon fyne.Resource) fyne.CanvasObject {
	l := widget.NewLabel(title)
	r := newTapRow(container.NewBorder(nil, nil, widget.NewIcon(icon), nil, l), func() {
		s.section = section
		s.refresh()
	})
	r.Selected = s.section == section
	r.MinHeight = menuItemHeight
	return inset(r)
}

func (s *settingsView) refresh() {
	a := s.a
	s.menuBox.Objects = nil
	s.menuBox.Add(s.item("General", "General", theme.SettingsIcon()))
	s.menuBox.Add(s.item("Shortcuts", "Shortcuts", theme.ComputerIcon()))
	s.menuBox.Add(s.item("About", "About", theme.InfoIcon()))
	s.menuBox.Add(s.item("Help", "Help", theme.HelpIcon()))
	if len(a.vaults) > 0 {
		s.menuBox.Add(widget.NewSeparator())
		for _, v := range a.vaults {
			s.menuBox.Add(s.item(v.Name, "file:"+v.Name, iconUnlock))
		}
	}
	s.menuBox.Refresh()

	var body fyne.CanvasObject
	switch {
	case s.section == "Shortcuts":
		body = s.shortcuts()
	case s.section == "About":
		body = s.about()
	case s.section == "Help":
		body = s.help()
	case strings.HasPrefix(s.section, "file:"):
		body = s.file(strings.TrimPrefix(s.section, "file:"))
	default:
		body = s.general()
	}
	title := widget.NewLabelWithStyle(strings.TrimPrefix(s.section, "file:"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	page := container.NewVScroll(container.New(layout.NewCustomPaddedLayout(18, 18, 18, 18), container.NewVBox(title, body)))

	backRow := newTapRow(container.NewHBox(widget.NewIcon(theme.NavigateBackIcon()), widget.NewLabel("back")), func() { a.toggleSettings() })
	backRow.MinHeight = 36
	left := container.NewVBox(inset(backRow), s.menuBox)
	if a.isMobile() {
		s.root.Objects = []fyne.CanvasObject{container.NewBorder(left, nil, nil, nil, page)}
	} else {
		s.root.Objects = []fyne.CanvasObject{container.NewBorder(nil, nil, sized(menuWidth, 0, container.NewVScroll(left)), nil, container.NewBorder(nil, nil, widget.NewSeparator(), nil, page))}
	}
	s.root.Refresh()
}

func (s *settingsView) general() fyne.CanvasObject {
	a := s.a
	themeSel := widget.NewSelect([]string{"System", "Dark", "Light"}, func(v string) {
		a.fa.Preferences().SetString("theme", v)
		applyTheme(a.fa, v)
		a.refreshAll()
	})
	cur := a.fa.Preferences().StringWithFallback("theme", "System")
	themeSel.SetSelected(cur)

	clip := widget.NewSelect([]string{"Never", "1 minute"}, func(v string) {
		a.fa.Preferences().SetBool("clearClipboard", v != "Never")
	})
	if a.fa.Preferences().BoolWithFallback("clearClipboard", true) {
		clip.SetSelected("1 minute")
	} else {
		clip.SetSelected("Never")
	}

	var labels []string
	selected := ""
	for _, o := range sortOptions {
		labels = append(labels, o.Label)
		if o.Value == a.sortBy {
			selected = o.Label
		}
	}
	sortSel := widget.NewSelect(labels, func(v string) {
		for _, o := range sortOptions {
			if o.Label == v {
				a.sortBy = o.Value
				a.fa.Preferences().SetString("sort", o.Value)
				a.list.refresh()
			}
		}
	})
	sortSel.SetSelected(selected)
	return widget.NewForm(
		widget.NewFormItem("Theme", themeSel),
		widget.NewFormItem("Clear clipboard", clip),
		widget.NewFormItem("Sort entries by", sortSel),
	)
}

func applyTheme(fa fyne.App, v string) {
	switch v {
	case "Dark":
		fa.Settings().SetTheme(&variantTheme{Theme: theme.DefaultTheme(), variant: theme.VariantDark})
	case "Light":
		fa.Settings().SetTheme(&variantTheme{Theme: theme.DefaultTheme(), variant: theme.VariantLight})
	default:
		fa.Settings().SetTheme(theme.DefaultTheme())
	}
}

func (s *settingsView) shortcuts() fyne.CanvasObject {
	rows := [][2]string{
		{"Ctrl+S", "Save the file"},
		{"Ctrl+F", "Search"},
		{"Ctrl+N", "New entry"},
		{"Ctrl+G", "Generator"},
		{"Ctrl+L", "Lock"},
		{"Ctrl+,", "Settings"},
	}
	box := container.NewVBox()
	for _, r := range rows {
		k := widget.NewLabelWithStyle(r[0], fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		box.Add(container.NewGridWithColumns(2, k, widget.NewLabel(r[1])))
	}
	return box
}

func link(text, raw string) fyne.CanvasObject {
	u, _ := url.Parse(raw)
	return widget.NewHyperlink(text, u)
}

func (s *settingsView) about() fyne.CanvasObject {
	return container.NewVBox(
		container.NewHBox(sized(48, 48, widget.NewIcon(iconKey)), widget.NewLabelWithStyle("KeeWeb", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
		widget.NewLabel("Version "+appVersion+", built with Fyne"),
		widget.NewLabel("A clone of KeeWeb. It opens and saves KeePass databases (kdbx)."),
		link("Source code", "https://github.com/VibedByKaKi/keeweb-fyne"),
		link("KeeWeb", "https://github.com/keeweb/keeweb"),
		widget.NewLabel("MIT license"),
	)
}

func (s *settingsView) help() fyne.CanvasObject {
	return container.NewVBox(
		widget.NewLabel("Click a field name to copy its value. Click a value to edit it."),
		widget.NewLabel("Open a .kdbx file with the lock icon, or try the Demo. The demo password is demo."),
		link("KeeWeb wiki", "https://github.com/keeweb/keeweb/wiki"),
	)
}

func (s *settingsView) file(name string) fyne.CanvasObject {
	a := s.a
	var v *Vault
	for _, x := range a.vaults {
		if x.Name == name {
			v = x
		}
	}
	if v == nil {
		return widget.NewLabel("File is not open")
	}
	nameEntry := widget.NewEntry()
	nameEntry.SetText(v.Name)
	pass := widget.NewPasswordEntry()
	pass.SetPlaceHolder("new master password")
	apply := widget.NewButton("Apply", func() {
		changed := false
		if t := strings.TrimSpace(nameEntry.Text); t != "" && t != v.Name {
			v.Name = t
			v.Root.Name = t
			changed = true
		}
		if pass.Text != "" {
			v.Password = pass.Text
			changed = true
		}
		if changed {
			v.setModified()
		}
		s.section = "file:" + v.Name
		a.refreshAll()
	})
	buttons := container.NewHBox(
		widget.NewButton("Save", func() { a.save(v, false) }),
		widget.NewButton("Save as…", func() { a.save(v, true) }),
		widget.NewButton("Close", func() { a.confirmClose(v) }),
	)
	path := v.Path
	if path == "" {
		path = "not saved"
	}
	return container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Name", nameEntry),
			widget.NewFormItem("Master password", pass),
			widget.NewFormItem("Path", widget.NewLabel(path)),
		),
		apply, buttons,
	)
}
