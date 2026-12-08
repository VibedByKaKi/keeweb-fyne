package main

import (
	"net/url"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const appVersion = "1.0.0"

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
	r.SelName = ColorNameMenuSelected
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
	themeSel := widget.NewSelect(themeNames(), func(v string) {
		a.fa.Preferences().SetString("theme", v)
		applyTheme(a.fa, v)
		a.refreshAll()
	})
	cur := a.fa.Preferences().StringWithFallback("theme", "System")
	themeSel.Selected = cur

	clip := widget.NewSelect([]string{"Never", "1 minute"}, func(v string) {
		a.fa.Preferences().SetBool("clearClipboard", v != "Never")
	})
	clip.Selected = "Never"
	if a.fa.Preferences().BoolWithFallback("clearClipboard", true) {
		clip.Selected = "1 minute"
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
	sortSel.Selected = selected
	return widget.NewForm(
		widget.NewFormItem("Theme", themeSel),
		widget.NewFormItem("Clear clipboard", clip),
		widget.NewFormItem("Sort entries by", sortSel),
	)
}

func (s *settingsView) shortcuts() fyne.CanvasObject {
	cmd := "Ctrl"
	if runtime.GOOS == "darwin" {
		cmd = "Cmd"
	}
	lock := cmd + "+L"
	if isWeb() {
		lock = "Alt+L"
	}
	rows := [][2]string{
		{cmd + "+A or Alt+A", "show all items"},
		{"Alt+C", "show colors"},
		{"Alt+D", "show the trash"},
		{cmd + "+F", "find entries"},
		{"Esc", "clear the search"},
		{cmd + "+C", "copy the password"},
		{cmd + "+B", "copy the user name"},
		{cmd + "+U", "copy the website"},
		{"Alt+2", "copy the one-time code"},
		{"Up", "select the previous entry"},
		{"Down", "select the next entry"},
		{"Alt+N", "create an entry"},
		{cmd + "+O", "open a file"},
		{cmd + "+S", "save the file"},
		{cmd + "+G", "open the generator"},
		{cmd + "+,", "open the settings"},
		{lock, "lock the app"},
	}
	box := container.NewVBox()
	for _, r := range rows {
		k := widget.NewLabelWithStyle(r[0], fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		d := widget.NewLabel(r[1])
		d.Wrapping = fyne.TextWrapWord
		box.Add(container.NewGridWithColumns(2, k, d))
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
		wrapLabel("Version "+appVersion+", built with Fyne"),
		wrapLabel("A clone of KeeWeb. It opens and saves KeePass databases (kdbx)."),
		link("Source code", "https://github.com/VibedByKaKi/keeweb-fyne"),
		link("KeeWeb", "https://github.com/keeweb/keeweb"),
		wrapLabel("MIT license"),
	)
}

func (s *settingsView) help() fyne.CanvasObject {
	return container.NewVBox(
		wrapLabel("Click a field name to copy its value. Click a value to edit it."),
		wrapLabel("Open a .kdbx file with the lock icon, or try the Demo. The demo password is demo."),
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
			widget.NewFormItem("Path", wrapLabel(path)),
		),
		apply, buttons,
	)
}
