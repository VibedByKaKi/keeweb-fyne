package main

import (
	"fmt"
	"image/color"
	"net/url"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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
	scroll  *container.Scroll
	anchors map[string]fyne.CanvasObject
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

// item is a line of the settings menu. Sub items are the indented lines under General.
func (s *settingsView) item(title string, section string, icon fyne.Resource) fyne.CanvasObject {
	l := newCLabel(title, theme.ColorNameForeground)
	r := newTapRow(container.NewBorder(nil, nil, container.NewHBox(widget.NewIcon(icon)), nil, l), func() {
		s.section = section
		s.refresh()
	})
	r.Selected = s.section == section
	r.SelName = ColorNameMenuSelected
	r.MinHeight = menuItemHeight
	return inset(r)
}

func (s *settingsView) subItem(title, target string) fyne.CanvasObject {
	l := newCLabel(title, theme.ColorNamePlaceHolder)
	r := newTapRow(container.New(layout.NewCustomPaddedLayout(0, 0, 28, 0), l), func() {
		s.section = "General"
		s.refresh()
		s.scrollTo(target)
	})
	r.MinHeight = 28
	return inset(r)
}

func (s *settingsView) scrollTo(target string) {
	obj := s.anchors[target]
	if obj == nil || s.scroll == nil {
		return
	}
	d := fyne.CurrentApp().Driver()
	y := d.AbsolutePositionForObject(obj).Y - d.AbsolutePositionForObject(s.scroll.Content).Y
	s.scroll.ScrollToOffset(fyne.NewPos(0, y))
}

func (s *settingsView) refresh() {
	a := s.a
	s.menuBox.Objects = nil
	s.menuBox.Add(s.item("General", "General", theme.SettingsIcon()))
	if s.section == "General" {
		s.menuBox.Add(s.subItem("Appearance", "appearance"))
		s.menuBox.Add(s.subItem("Function", "function"))
		s.menuBox.Add(s.subItem("Audit", "audit"))
		s.menuBox.Add(s.subItem("Auto lock", "autolock"))
	}
	s.menuBox.Add(widget.NewSeparator())
	s.menuBox.Add(s.item("Shortcuts", "Shortcuts", theme.ComputerIcon()))
	s.menuBox.Add(widget.NewSeparator())
	s.menuBox.Add(s.item("About", "About", theme.InfoIcon()))
	s.menuBox.Add(widget.NewSeparator())
	s.menuBox.Add(s.item("Help", "Help", theme.HelpIcon()))
	if len(a.vaults) > 0 {
		s.menuBox.Add(widget.NewSeparator())
		for _, v := range a.vaults {
			s.menuBox.Add(s.item(v.Name, "file:"+v.Name, iconUnlock))
		}
	}
	s.menuBox.Refresh()

	s.anchors = map[string]fyne.CanvasObject{}
	var body fyne.CanvasObject
	title, icon := s.section, fyne.Resource(theme.SettingsIcon())
	switch {
	case s.section == "Shortcuts":
		body, title, icon = s.shortcuts(), "Shortcuts", theme.ComputerIcon()
	case s.section == "About":
		body, title, icon = s.about(), "About", theme.InfoIcon()
	case s.section == "Help":
		body, title, icon = s.help(), "Help", theme.HelpIcon()
	case strings.HasPrefix(s.section, "file:"):
		name := strings.TrimPrefix(s.section, "file:")
		body, title, icon = s.file(name), name, iconUnlock
	default:
		body, title = s.general(), "General Settings"
	}
	head := newCLabel(title, theme.ColorNameForeground)
	head.SetSize(2.0)
	head.Natural = true
	head.SetStyle(fyne.TextStyle{Bold: true})
	ret := newCLabel("return to app", theme.ColorNameForeground)
	ret.Natural = true
	back := newTapRow(container.NewHBox(ret, widget.NewIcon(iconBackCircle)), func() { a.toggleSettings() })
	back.Pad = fyne.NewSize(4, 2)
	headRow := container.NewBorder(nil, nil, container.NewHBox(sized(32, 32, widget.NewIcon(icon)), head), back)
	pageBox := container.NewVBox(container.New(layout.NewCustomPaddedLayout(10, 6, 0, 0), headRow), body)
	s.scroll = container.NewVScroll(container.New(layout.NewCustomPaddedLayout(0, 18, 18, 18), pageBox))
	page := fyne.CanvasObject(s.scroll)

	backRow := newTapRow(container.NewHBox(widget.NewIcon(theme.NavigateBackIcon()), widget.NewLabel("back")), func() { a.toggleSettings() })
	backRow.MinHeight = 36
	left := container.NewVBox(s.menuBox)
	if a.isMobile() {
		s.root.Objects = []fyne.CanvasObject{container.NewBorder(container.NewVBox(inset(backRow), left), nil, nil, nil, page)}
	} else {
		s.root.Objects = []fyne.CanvasObject{container.NewBorder(nil, nil, sized(menuWidth, 0, container.NewStack(canvas.NewRectangle(theme.Color(theme.ColorNameHeaderBackground)), container.NewVScroll(left))), nil, container.NewBorder(nil, nil, widget.NewSeparator(), nil, page))}
	}
	s.root.Refresh()
}

// themeCard is a swatch of a theme: its name over a button in its action color, drawn with its own colors.
func (s *settingsView) themeCard(name string, selected bool, tap func()) fyne.CanvasObject {
	var p palette
	if k := themeByName(name); k != nil {
		p = k.colors()
	} else {
		p = kwThemes[0].colors()
	}
	bg := canvas.NewRectangle(p.Background)
	bg.CornerRadius = 4
	bg.StrokeColor = p.LightBorder
	bg.StrokeWidth = 1
	if selected {
		bg.StrokeColor = color.NRGBA{R: 0x3a, G: 0x69, B: 0xa8, A: 255}
		bg.StrokeWidth = 3
	}
	title := canvas.NewText(name, p.Text)
	title.TextSize = 12
	title.Alignment = fyne.TextAlignCenter
	line := canvas.NewRectangle(p.LightBorder)
	line.SetMinSize(fyne.NewSize(0, 1))
	btn := canvas.NewRectangle(p.Action)
	btn.CornerRadius = 3
	dots := canvas.NewText("•••", p.ActionText)
	dots.TextSize = 12
	dots.Alignment = fyne.TextAlignCenter
	button := container.NewStack(btn, container.NewCenter(dots))
	content := container.NewVBox(container.New(layout.NewCustomPaddedLayout(8, 4, 12, 12), container.NewVBox(title, line)), container.New(layout.NewCustomPaddedLayout(2, 14, 22, 22), sized(0, 38, button)))
	card := newTapRow(sized(122, 88, container.NewStack(bg, content)), tap)
	card.Pad = fyne.NewSize(0, 0)
	card.NoHover = true
	return card
}

func (s *settingsView) general() fyne.CanvasObject {
	a := s.a
	prefs := a.fa.Preferences()
	section := func(title, anchor string) fyne.CanvasObject {
		l := newCLabel(title, theme.ColorNameForeground)
		l.SetSize(1.6)
		l.SetStyle(fyne.TextStyle{Bold: true})
		box := container.New(layout.NewCustomPaddedLayout(14, 6, 0, 0), l)
		s.anchors[anchor] = box
		return box
	}
	bold := func(t string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(t, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}

	cur := prefs.StringWithFallback("theme", "System")
	cards := container.NewGridWrap(fyne.NewSize(130, 96))
	// KeeWeb lists the themes in this order.
	order := []string{"Dark", "Light", "Solarized dark", "Solarized light", "Dark blue", "Light blue", "Dark brown", "Light brown", "Terminal", "Terminal light", "Dark contrast", "High contrast"}
	for _, n := range order {
		k := themeByName(n)
		if k == nil {
			continue
		}
		cards.Add(s.themeCard(k.Name, cur == k.Name, func() {
			prefs.SetString("theme", k.Name)
			applyTheme(a.fa, k.Name)
			a.refreshAll()
		}))
	}
	auto, _ := wrapCheck("Automatically switch between light and dark theme when possible", cur == "System", func(v bool) {
		if v {
			prefs.SetString("theme", "System")
		} else {
			prefs.SetString("theme", kwThemes[0].Name)
		}
		applyTheme(a.fa, prefs.String("theme"))
		a.refreshAll()
	})

	subgroups, _ := wrapCheck("Show entries from all subgroups", !prefs.Bool("hideSubgroups"), func(v bool) {
		prefs.SetBool("hideSubgroups", !v)
		a.list.refresh()
	})

	intervals := []string{"Disabled", "Every 30 seconds", "Every minute", "Every 5 minutes"}
	sync := widget.NewSelect(intervals, func(v string) { prefs.SetString("syncInterval", v) })
	sync.Selected = prefs.StringWithFallback("syncInterval", "Every 30 seconds")
	clip := widget.NewSelect([]string{"Never", "After a minute"}, func(v string) { prefs.SetBool("clearClipboard", v != "Never") })
	clip.Selected = "Never"
	if prefs.BoolWithFallback("clearClipboard", true) {
		clip.Selected = "After a minute"
	}
	audit := a.auditOptions()
	check := func(label, key string, on bool, after func()) fyne.CanvasObject {
		obj, _ := wrapCheck(label, on, func(v bool) {
			prefs.SetBool(key, v)
			if after != nil {
				after()
			}
		})
		return obj
	}
	auditChanged := func() { a.det.refresh() }
	warnings := check("Show warnings about password strength", "auditPasswords", audit.Warnings, auditChanged)
	entropy := check("Check password length and randomness", "auditPasswordEntropy", audit.Entropy, auditChanged)
	pins := check("Never check short numeric PIN codes, such as 123456", "excludePinsFromAudit", audit.ExcludePin, auditChanged)
	online := check("Check passwords using an online service Have I Been Pwned", "checkPasswordsOnHIBP", audit.Online, auditChanged)
	onlineHelp := wrapLabel("KeeWeb can check if your passwords have been previously exposed in a data breach using an online service. Your password cannot be recovered based on data sent online, however, the number of passwords checked this way may be exposed. More about your privacy when using this service can be found at haveibeenpwned.com/Passwords. If this option is enabled, the app will automatically check your passwords there.")
	var ageLabels []string
	for _, y := range auditAges {
		switch y {
		case 0:
			ageLabels = append(ageLabels, "Don't show warnings about old passwords")
		case 1:
			ageLabels = append(ageLabels, "Show warnings for passwords older than one year")
		default:
			ageLabels = append(ageLabels, fmt.Sprintf("Show warnings for passwords older than %d years", y))
		}
	}
	age := widget.NewSelect(ageLabels, nil)
	for i, y := range auditAges {
		if y == audit.AgeYears {
			age.Selected = ageLabels[i]
		}
	}
	age.OnChanged = func(v string) {
		for i, l := range ageLabels {
			if l == v {
				prefs.SetInt("auditPasswordAge", auditAges[i])
			}
		}
		auditChanged()
	}
	var idleLabels []string
	for _, m := range idleChoices {
		idleLabels = append(idleLabels, idleLabel(m))
	}
	idle := widget.NewSelect(idleLabels, nil)
	idle.Selected = idleLabel(prefs.IntWithFallback("idleMinutes", 15))
	idle.OnChanged = func(v string) {
		for i, l := range idleLabels {
			if l == v {
				prefs.SetInt("idleMinutes", idleChoices[i])
			}
		}
	}
	lockItems := []fyne.CanvasObject{bold("If the app is inactive:"), idle}
	if fyne.CurrentDevice().IsMobile() {
		lockItems = append(lockItems, check("When the app is sent to the background", "lockOnMinimize", prefs.Bool("lockOnMinimize"), nil))
	}
	lockItems = append(lockItems, check("On password copy", "lockOnCopy", prefs.Bool("lockOnCopy"), nil))
	box := container.NewVBox(
		section("Appearance", "appearance"),
		bold("Theme:"), cards, auto, subgroups,
		section("Function", "function"),
		bold("Automatically save and sync periodically:"), sync,
		bold("Clear the clipboard:"), clip,
		section("Audit", "audit"),
		warnings, entropy, pins, online, onlineHelp, bold("Old passwords:"), age,
		section("Auto lock", "autolock"),
	)
	for _, o := range lockItems {
		box.Add(o)
	}
	return box
}

// wrapCheck is a check box whose text wraps, so a long text does not run off a narrow screen. Tapping the text toggles it.
func wrapCheck(text string, checked bool, changed func(bool)) (fyne.CanvasObject, *widget.Check) {
	c := widget.NewCheck("", changed)
	c.Checked = checked
	row := newTapRow(wrapLabel(text), func() { c.SetChecked(!c.Checked) })
	row.NoHover = true
	row.Pad = fyne.NewSize(0, 0)
	return container.NewBorder(nil, nil, c, nil, row), c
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
	nameEntry := newBlurEntry()
	nameEntry.SetText(v.Name)
	pass := newBlurPassword()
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
	var buttons []fyne.CanvasObject
	if v.Remote != nil {
		sync := widget.NewButton("Sync", func() {
			a.syncVault(v, func(err error) {
				if err != nil {
					a.showError("Error syncing", err)
					return
				}
				a.toast("Synced " + v.Name)
			})
		})
		sync.Importance = widget.HighImportance
		buttons = append(buttons, sync)
	} else if !v.Demo {
		buttons = append(buttons, widget.NewButton("Save to WebDAV…", func() { a.saveToWebDAV(v) }))
	}
	if !v.Demo {
		buttons = append(buttons, widget.NewButton("Save", func() { a.save(v, false) }), widget.NewButton("Save as…", func() { a.save(v, true) }))
	}
	buttons = append(buttons, widget.NewButton("Close", func() { a.confirmClose(v) }))
	path := v.Path
	switch {
	case v.Remote != nil:
		path = "This file is stored on a WebDAV server."
	case path == "":
		path = "This file is stored in the internal app storage."
	default:
		path = "This file is stored at " + path + "."
	}
	section := func(title string) fyne.CanvasObject {
		l := newCLabel(title, theme.ColorNameForeground)
		l.SetSize(1.6)
		l.SetStyle(fyne.TextStyle{Bold: true})
		return container.New(layout.NewCustomPaddedLayout(14, 6, 0, 0), l)
	}
	return container.NewVBox(
		wrapLabel(path),
		container.NewHBox(buttons...),
		section("Settings"),
		widget.NewForm(widget.NewFormItem("Master password", pass)),
		section("Names"),
		widget.NewForm(widget.NewFormItem("Name", nameEntry)),
		apply,
	)
}
