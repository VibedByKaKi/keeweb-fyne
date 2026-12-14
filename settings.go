package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"runtime"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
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
	l := newCLabel(title, theme.ColorNameForeground)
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
	// KeeWeb lists the sections of the general page under General on every settings page.
	for _, it := range [][2]string{{"Appearance", "appearance"}, {"Function", "function"}, {"Audit", "audit"}, {"Auto lock", "autolock"}, {"Storage", "storage"}, {"Advanced", "advanced"}} {
		s.menuBox.Add(s.subItem(it[0], it[1]))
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
		body, title, icon = s.about(), "About KeeWeb v"+appVersion, theme.InfoIcon()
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
	var headRow fyne.CanvasObject = container.NewBorder(nil, nil, container.NewHBox(sized(32, 32, widget.NewIcon(icon)), head), back)
	if a.isMobile() {
		// The button above the page does this on a phone, and a long title leaves no room for another one.
		headRow = container.NewHBox(sized(32, 32, widget.NewIcon(icon)), head)
	}
	pageBox := container.NewVBox(container.New(layout.NewCustomPaddedLayout(10, 6, 0, 0), headRow), body)
	s.scroll = container.NewVScroll(container.New(layout.NewCustomPaddedLayout(0, 18, 18, 18), pageBox))
	page := fyne.CanvasObject(s.scroll)

	backRow := newTapRow(container.NewHBox(widget.NewIcon(theme.NavigateBackIcon()), widget.NewLabel("return to app")), func() { a.toggleSettings() })
	backRow.MinHeight = 36
	left := container.NewVBox(s.menuBox)
	if a.isMobile() {
		// KeeWeb has no menu on a phone. A list of the pages stays, because Shortcuts and About have no other way in.
		labels := []string{"General settings", "Shortcuts", "About", "Help"}
		sections := []string{"General", "Shortcuts", "About", "Help"}
		for _, v := range a.vaults {
			labels = append(labels, v.Name)
			sections = append(sections, "file:"+v.Name)
		}
		pages := widget.NewSelect(labels, nil)
		for i, sec := range sections {
			if sec == s.section {
				pages.Selected = labels[i]
			}
		}
		pages.OnChanged = func(c string) {
			for i, l := range labels {
				if l == c && sections[i] != s.section {
					s.section = sections[i]
					s.refresh()
				}
			}
		}
		s.root.Objects = []fyne.CanvasObject{container.NewBorder(container.NewVBox(inset(backRow), container.New(layout.NewCustomPaddedLayout(0, 4, 10, 10), pages)), nil, nil, nil, page)}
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
	check := func(label, key string, on bool, after func()) fyne.CanvasObject {
		obj, _ := wrapCheck(label, on, func(v bool) {
			prefs.SetBool(key, v)
			if after != nil {
				after()
			}
		})
		return obj
	}
	// choice is a select over labeled values that stores the chosen value.
	choice := func(labels []string, current int, changed func(int)) fyne.CanvasObject {
		sel := widget.NewSelect(labels, nil)
		if current >= 0 && current < len(labels) {
			sel.Selected = labels[current]
		}
		sel.OnChanged = func(v string) {
			for i, l := range labels {
				if l == v {
					changed(i)
				}
			}
		}
		return a.sixty(sel)
	}
	indexOf := func(vals []int, v int) int {
		for i, x := range vals {
			if x == v {
				return i
			}
		}
		return 0
	}

	cur := prefs.StringWithFallback("theme", "System")
	// A phone shows two cards in a row, as wide as the screen allows.
	var cards *fyne.Container
	if a.isMobile() {
		cards = container.NewGridWithColumns(2)
	} else {
		cards = container.NewGridWrap(fyne.NewSize(130, 96))
	}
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
	language := widget.NewSelect([]string{"English"}, nil)
	language.Selected = "English"
	fontSizes := []string{"Normal", "Large", "Largest"}
	fontSize := choice(fontSizes, prefs.Int("fontSize"), func(i int) {
		prefs.SetInt("fontSize", i)
		applyTheme(a.fa, prefs.StringWithFallback("theme", "System"))
		a.refreshAll()
	})
	tableView := check("Entries list table view", "tableView", prefs.Bool("tableView"), func() { a.list.refresh() })
	subgroups, _ := wrapCheck("Show entries from all subgroups", !prefs.Bool("hideSubgroups"), func(v bool) {
		prefs.SetBool("hideSubgroups", !v)
		a.list.refresh()
	})

	saveValues := []int{0, -1, 1, 5, 15, 30, 60}
	saveLabels := []string{"Disabled", "On every change"}
	for _, m := range saveValues[2:] {
		saveLabels = append(saveLabels, fmt.Sprintf("Every %d minute(s)", m))
	}
	autoSave := choice(saveLabels, indexOf(saveValues, prefs.Int("autoSaveInterval")), func(i int) { prefs.SetInt("autoSaveInterval", saveValues[i]) })
	function := []fyne.CanvasObject{section("Function", "function")}
	// A browser and a phone save in the app storage when they lock, so only the desktop app asks for this.
	if canWritePath() {
		function = append(function, check("Automatically save and sync on close", "autoSave", prefs.BoolWithFallback("autoSave", true), nil))
	}
	function = append(function, bold("Automatically save and sync periodically:"), autoSave)
	// A browser or a phone cannot clear the clipboard later, so KeeWeb offers this only in the desktop app.
	if !isWeb() && !fyne.CurrentDevice().IsMobile() {
		clipValues := []int{0, 5, 10, 15, 60}
		clipLabels := []string{"Don't clear", "In 5 seconds", "In 10 seconds", "In 15 seconds", "In a minute"}
		function = append(function, bold("Clear clipboard after copy:"),
			choice(clipLabels, indexOf(clipValues, prefs.Int("clipboardSeconds")), func(i int) { prefs.SetInt("clipboardSeconds", clipValues[i]) }))
	}
	keyModes := []string{"", "data"}
	keyLabels := []string{"Don't remember", "Store in the internal app storage"}
	if canWritePath() {
		keyModes, keyLabels = []string{"", "path"}, []string{"Don't remember", "Remember only path to key files"}
	}
	keyCur := 0
	for i, m := range keyModes {
		if m == prefs.String("rememberKeyFiles") {
			keyCur = i
		}
	}
	function = append(function, bold("Remember key files:"), choice(keyLabels, keyCur, func(i int) { prefs.SetString("rememberKeyFiles", keyModes[i]) }))
	function = append(function, check("Markdown in notes", "useMarkdown", prefs.BoolWithFallback("useMarkdown", true), func() { a.det.show(a.selected) }))
	function = append(function, check("Automatically use group icon for new entries", "useGroupIconForEntries", prefs.Bool("useGroupIconForEntries"), nil))

	audit := a.auditOptions()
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
	age := choice(ageLabels, indexOf(auditAges, audit.AgeYears), func(i int) {
		prefs.SetInt("auditPasswordAge", auditAges[i])
		auditChanged()
	})

	var idleLabels []string
	for _, m := range idleChoices {
		idleLabels = append(idleLabels, idleLabel(m))
	}
	idle := choice(idleLabels, indexOf(idleChoices, prefs.IntWithFallback("idleMinutes", 15)), func(i int) { prefs.SetInt("idleMinutes", idleChoices[i]) })
	lockItems := []fyne.CanvasObject{bold("If the app is inactive:"), idle}
	if fyne.CurrentDevice().IsMobile() {
		lockItems = append(lockItems, check("When the app is minimized", "lockOnMinimize", prefs.Bool("lockOnMinimize"), nil))
	}
	lockItems = append(lockItems, check("On password copy", "lockOnCopy", prefs.Bool("lockOnCopy"), nil))

	webdav := check("WebDAV", "webdavEnabled", a.webdavEnabled(), func() { a.openScreen.placeStorage() })
	advanced := container.NewVBox()
	var advancedLink *kwLink
	advancedLink = newKWLink("Show advanced settings", theme.ColorNameForeground, func() {
		advancedLink.Hide()
		advanced.Add(widget.NewButton("Show app logs", func() { a.showLogs() }))
		if isWeb() {
			advanced.Add(widget.NewButton("Reload the app", func() { reloadPage() }))
		}
		advanced.Refresh()
	})

	box := container.NewVBox(
		section("Appearance", "appearance"),
		bold("Language:"), a.sixty(language),
		bold("Theme:"), cards, auto,
		bold("Font size:"), fontSize,
		subgroups, tableView,
	)
	for _, o := range function {
		box.Add(o)
	}
	box.Add(section("Audit", "audit"))
	for _, o := range []fyne.CanvasObject{warnings, entropy, pins, online, onlineHelp, bold("Old passwords:"), age} {
		box.Add(o)
	}
	box.Add(section("Auto lock", "autolock"))
	for _, o := range lockItems {
		box.Add(o)
	}
	box.Add(section("Storage", "storage"))
	if !canWritePath() {
		box.Add(check("Don't cache loaded files in offline storage", "disableOfflineStorage", prefs.Bool("disableOfflineStorage"), nil))
	}
	box.Add(webdav)
	box.Add(section("Advanced", "advanced"))
	box.Add(advancedLink)
	box.Add(advanced)
	return box
}

// wrapCheck is a check box whose text wraps, so a long text does not run off a narrow screen. Tapping the text toggles it.
func wrapCheck(text string, checked bool, changed func(bool)) (fyne.CanvasObject, *widget.Check) {
	c := widget.NewCheck("", changed)
	c.Checked = checked
	label := wrapLabel(text)
	label.TextStyle = fyne.TextStyle{Bold: true}
	row := newTapRow(label, func() { c.SetChecked(!c.Checked) })
	row.NoHover = true
	row.Pad = fyne.NewSize(0, 0)
	return container.NewBorder(nil, nil, c, nil, row), c
}

// keyCap is a key combination in a bordered box, like the .shortcut of KeeWeb.
func keyCap(text string) fyne.CanvasObject {
	border := canvas.NewRectangle(color.Transparent)
	border.StrokeColor = theme.Color(theme.ColorNamePlaceHolder)
	border.StrokeWidth = 1
	border.CornerRadius = theme.InputRadiusSize()
	label := newCLabel(text, theme.ColorNameForeground)
	label.Natural = true
	label.Center = true
	return container.NewStack(border, container.New(layout.NewCustomPaddedLayout(7, 7, 4, 4), sized(88, 0, label)))
}

func (s *settingsView) shortcuts() fyne.CanvasObject {
	cmd, alt := "ctrl + ", "alt + "
	if runtime.GOOS == "darwin" {
		cmd, alt = "⌘", "⌥"
	}
	lock := cmd + "L"
	if isWeb() {
		// A browser keeps Ctrl+L for its address bar.
		lock = alt + "L"
	}
	rows := []struct {
		keys []string
		text string
	}{
		{[]string{cmd + "A", alt + "A"}, "show all items"},
		{[]string{alt + "C"}, "show items with colors"},
		{[]string{alt + "D"}, "go to Trash"},
		{[]string{cmd + "F"}, "search, or just start typing"},
		{[]string{"esc"}, "clear search"},
		{[]string{cmd + "C"}, "copy password or selected field"},
		{[]string{cmd + "B"}, "copy user"},
		{[]string{cmd + "U"}, "copy website"},
		{[]string{alt + "2"}, "copy OTP"},
		{[]string{"↑"}, "go to previous item"},
		{[]string{"↓"}, "go to next item"},
		{[]string{alt + "N"}, "create entry"},
		{[]string{cmd + "O"}, "open / new"},
		{[]string{cmd + "S"}, "save all files"},
		{[]string{cmd + "G"}, "generate password"},
		{[]string{cmd + ","}, "app settings"},
		{[]string{lock}, "lock database"},
	}
	box := container.New(layout.NewCustomPaddedVBoxLayout(6))
	for _, r := range rows {
		row := container.New(&rowLayout{Gap: 8, Stretch: -1})
		for i, k := range r.keys {
			if i > 0 {
				or := newCLabel("or", theme.ColorNameForeground)
				or.Natural = true
				row.Add(or)
			}
			row.Add(keyCap(k))
		}
		desc := wrapLabel(r.text)
		box.Add(container.NewBorder(nil, nil, row, nil, desc))
	}
	return box
}

func link(text, raw string) fyne.CanvasObject { return newURLLink(text, raw) }

// settingsHeading is a h2 of a settings page.
func settingsHeading(text string) fyne.CanvasObject {
	l := newCLabel(text, theme.ColorNameForeground)
	l.SetSize(1.6)
	l.SetStyle(fyne.TextStyle{Bold: true})
	return container.New(layout.NewCustomPaddedLayout(14, 6, 0, 0), l)
}

// textThenLink is a line of text that ends with a link, on one line, with the link at the height of the text.
func textThenLink(text, linkText, raw string) fyne.CanvasObject {
	return container.NewHBox(widget.NewLabel(text), container.New(layout.NewCustomPaddedLayout(4, 0, 0, 0), link(linkText, raw)))
}

// credit is a line of the About page: a linked name and what it is.
func credit(name, raw, what string) fyne.CanvasObject {
	d := widget.NewLabel(what)
	d.Importance = widget.LowImportance
	d.Wrapping = fyne.TextWrapWord
	return container.NewBorder(nil, nil, container.New(layout.NewCustomPaddedLayout(4, 0, 0, 0), link(name, raw)), nil, d)
}

func (s *settingsView) about() fyne.CanvasObject {
	box := container.NewVBox(
		wrapLabel("This is an open-source clone of KeeWeb, made with Fyne. KeeWeb was created by Antelle. Both are licensed under the MIT license. The source code and issues are on GitHub."),
		container.NewHBox(link("Source code", "https://github.com/VibedByKaKi/keeweb-fyne"), link("KeeWeb", "https://github.com/keeweb/keeweb"), link("MIT license", "https://github.com/VibedByKaKi/keeweb-fyne/blob/main/LICENSE")),
		wrapLabel("This app is built with these awesome tools:"),
		settingsHeading("Libraries"),
		credit("Fyne", "https://fyne.io", ", cross-platform GUI toolkit for Go, (c) Fyne Labs and contributors, BSD 3-Clause license"),
		credit("glfw-js", "https://github.com/fyne-io/glfw-js", ", GLFW for WebAssembly, used for the web build, MIT license"),
		settingsHeading("Core components"),
		credit("gokeepasslib", "https://github.com/tobischo/gokeepasslib", ", reads and writes KeePass 2 databases, (c) Tobias Schoknecht, MIT license"),
		credit("argon2", "https://github.com/tobischo/argon2", ", Argon2 key derivation, BSD 3-Clause license"),
		credit("x/crypto", "https://pkg.go.dev/golang.org/x/crypto", ", Go cryptography libraries, BSD 3-Clause license"),
		settingsHeading("Utils"),
		credit("goldmark", "https://github.com/yuin/goldmark", ", Markdown parser, MIT license"),
		credit("Have I Been Pwned", "https://haveibeenpwned.com/Passwords", ", online check of exposed passwords by k-anonymity"),
		settingsHeading("Design"),
		credit("KeeWeb", "https://github.com/keeweb/keeweb", ", layout, behavior, themes and texts, (c) 2016 Antelle, MIT license"),
	)
	return box
}

func (s *settingsView) help() fyne.CanvasObject {
	info := widget.NewLabel(fmt.Sprintf("KeeWeb %s\nEnvironment: %s", appVersion, helpEnvironment()))
	info.TextStyle = fyne.TextStyle{Monospace: true}
	info.Selectable = true
	info.Wrapping = fyne.TextWrapWord
	return container.NewVBox(
		settingsHeading("File Format"),
		container.NewVBox(wrapLabel("This is a port of KeePass-compatible apps built with Fyne. It understands files in KeePass format (kdbx). You can create such files (password databases) either in KeePass or in this app. The file format is 100% compatible and should be understood by both apps."), link("KeePass", "https://keepass.info")),
		settingsHeading("Need some help?"),
		textThenLink("If something goes wrong, please", "open an issue on GitHub", "https://github.com/VibedByKaKi/keeweb-fyne/issues"),
		wrapLabel("App information:"),
		info,
		settingsHeading("Other platforms"),
		link("Desktop and phone apps", "https://github.com/VibedByKaKi/keeweb-fyne/releases/tag/latest"),
		link("Web app", "https://vibedbykaki.github.io/keeweb-fyne/"),
	)
}

// helpEnvironment names the platform, like the Environment line of the KeeWeb help.
func helpEnvironment() string {
	if isWeb() {
		return "web"
	}
	return runtime.GOOS + " " + runtime.GOARCH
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
	bold := func(t string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(t, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	warn := func(text string) *widget.Label {
		l := widget.NewLabel("⚠ " + text)
		l.Importance = widget.LowImportance
		l.Wrapping = fyne.TextWrapWord
		l.Hide()
		return l
	}

	var info []fyne.CanvasObject
	switch {
	case v.Remote != nil:
		info = append(info, wrapLabel("This file is loaded from WebDAV."))
	case v.Path != "" && canWritePath():
		info = append(info, wrapLabel("File path: "+v.Path))
	default:
		info = append(info, wrapLabel("This file is stored in the internal app storage."))
		if isWeb() {
			info = append(info, textThenLink("Want to work seamlessly with local files?", "Download a desktop app", "https://github.com/VibedByKaKi/keeweb-fyne/releases/tag/latest"))
		}
	}

	var buttons []fyne.CanvasObject
	if v.Demo {
		buttons = append(buttons, widget.NewButton("Close", func() { a.confirmClose(v) }))
	} else {
		label := "Save"
		if v.Remote != nil {
			label = "Sync"
		}
		primary := widget.NewButton(label, func() {
			if v.Remote != nil {
				a.syncVault(v, func(err error) {
					if err != nil {
						a.showError("Error syncing", err)
						return
					}
					a.toast("Synced " + v.Name)
				})
				return
			}
			a.save(v, false)
		})
		primary.Importance = widget.HighImportance
		var saveTo *widget.Button
		saveTo = widget.NewButton("Save to …", func() {
			rows := []popupRow{{Icon: widget.NewIcon(theme.DocumentIcon()), Text: "File", Action: func() { a.save(v, true) }}}
			if a.webdavEnabled() {
				rows = append(rows, popupRow{Icon: widget.NewIcon(iconServer), Text: "WebDAV", Action: func() { a.saveToWebDAV(v) }})
			}
			a.showDropdown(saveTo, rows)
		})
		buttons = append(buttons, primary, saveTo, widget.NewButton("Close", func() { a.confirmClose(v) }))
	}

	box := container.NewVBox()
	for _, o := range info {
		box.Add(o)
	}
	box.Add(container.NewHBox(buttons...))
	if v.Remote != nil {
		last := "unknown"
		if !v.SyncedAt.IsZero() {
			last = fmtTime(v.SyncedAt)
		}
		box.Add(settingsHeading("Sync"))
		box.Add(wrapLabel("Last sync: " + last))
	}

	// What the fingerprint keeps is the old password and key file, so a change of either turns it off.
	var bioCheck *widget.Check
	credsChanged := func() {
		if a.bioAlias(v.Name) == "" {
			return
		}
		a.disableBio(v.Name)
		if bioCheck != nil {
			bioCheck.SetChecked(false)
		}
	}

	pass := newBlurPassword()
	pass.SetText(v.Password)
	passWarn := warn("to change your password, please type it in the Confirm field")
	confirm := newBlurPassword()
	confirmWarn := warn("passwords don't match, please type it again")
	confirmGroup := container.NewVBox(bold("Confirm Master password:"), a.sixty(confirm), confirmWarn)
	confirmGroup.Hide()
	applyPass := func() {
		changed := pass.Text != v.Password
		setVisible(confirmGroup, changed)
		setVisible(passWarn, changed && confirm.Text == "")
		if !changed {
			confirm.SetText("")
			confirmWarn.Hide()
			return
		}
		match := confirm.Text == pass.Text
		setVisible(confirmWarn, confirm.Text != "" && !match)
		if match && pass.Text == "" {
			// An empty password is only taken after Enter in the Confirm field and a question, like in KeeWeb, so that
			// clearing the field to type a new password does not remove it.
			return
		}
		if match {
			v.Password = pass.Text
			credsChanged()
			v.setModified()
			a.foot.refresh()
			confirm.SetText("")
			confirmGroup.Hide()
			passWarn.Hide()
		}
	}
	pass.OnChanged = func(string) { applyPass() }
	// Enter in the master password moves to the confirmation, which is there only for a new password.
	pass.OnSubmitted = func(string) {
		if confirmGroup.Visible() {
			a.win.Canvas().Focus(confirm)
		} else {
			a.win.Canvas().Unfocus()
		}
	}
	confirm.OnChanged = func(string) { applyPass() }
	confirm.OnSubmitted = func(string) {
		if pass.Text != "" || confirm.Text != "" || v.Password == "" {
			return
		}
		dialog.NewCustomConfirm("Empty password", "Yes", "No",
			wrapLabel("Saving database with an empty password makes it completely unprotected. Do you really want to do it?"), func(ok bool) {
				if ok {
					v.Password = ""
					credsChanged()
					v.setModified()
					a.foot.refresh()
					confirmGroup.Hide()
					passWarn.Hide()
				} else {
					pass.SetText(v.Password)
					confirm.SetText("")
				}
			}, a.win).Show()
	}

	keyNames := []string{"Don't use a key file"}
	if len(v.KeyFile) > 0 {
		keyNames = append(keyNames, v.keyLabel())
	}
	keySel := widget.NewSelect(keyNames, func(c string) {
		if c == keyNames[0] && len(v.KeyFile) > 0 {
			v.KeyFile, v.KeyName = nil, ""
			credsChanged()
			v.setModified()
			s.refresh()
		}
	})
	keySel.Selected = keyNames[len(keyNames)-1]
	pickKey := newKWLink("Select a key file", theme.ColorNameForeground, func() {
		dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			name := r.URI().Name()
			data, err := readAll(r)
			if err != nil {
				a.showError("Error reading key file", err)
				return
			}
			v.KeyFile, v.KeyName = data, name
			credsChanged()
			v.setModified()
			s.refresh()
		}, a.win).Show()
	})

	nameEntry := newBlurEntry()
	nameEntry.SetText(v.Name)
	nameEntry.OnChanged = func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || t == v.Name {
			return
		}
		// A name that another file has is not taken, and the field keeps showing what was typed.
		if a.hasName(t) {
			return
		}
		was := v.Name
		v.Name = t
		v.Root.Name = t
		a.renameStored(was, t)
		s.section = "file:" + t
		v.setModified()
		a.foot.refresh()
		a.menu.refresh()
	}
	userEntry := newBlurEntry()
	userEntry.SetText(v.DefaultUser())
	userEntry.OnChanged = v.SetDefaultUser
	a.blurOnEnter(nameEntry, userEntry)

	trash, _ := wrapCheck("Enable trash", v.TrashEnabled(), v.SetTrashEnabled)

	box.Add(settingsHeading("Settings"))
	box.Add(bold("Master password:"))
	box.Add(a.sixty(pass))
	box.Add(passWarn)
	box.Add(confirmGroup)
	box.Add(bold("Key file:"))
	box.Add(a.sixty(keySel))
	box.Add(pickKey)
	if a.bioAvailable() && !v.Demo {
		var bioBox fyne.CanvasObject
		bioBox, bioCheck = wrapCheck("Unlock with fingerprint", a.bioAlias(v.Name) != "", func(on bool) {
			if !on {
				a.disableBio(v.Name)
				return
			}
			name, password, key, keyName := v.Name, v.Password, v.KeyFile, v.KeyName
			stillSo := func() bool {
				return a.hasVault(v) && v.Name == name && v.Password == password && bytes.Equal(v.KeyFile, key) && bioCheck.Checked
			}
			a.enableBio(name, password, key, keyName, stillSo, func(err error) {
				if err == nil {
					return
				}
				bioCheck.SetChecked(false)
				if !errors.Is(err, errBioCancelled) {
					a.showError("Fingerprint", err)
				}
			})
		})
		box.Add(bioBox)
	}
	box.Add(settingsHeading("Names"))
	box.Add(bold("Name:"))
	box.Add(a.sixty(nameEntry))
	box.Add(bold("Default user:"))
	box.Add(a.sixty(userEntry))
	box.Add(settingsHeading("Encryption"))
	box.Add(s.encryption(v))
	box.Add(settingsHeading("History"))
	box.Add(trash)
	// The history settings of the file: how many states an entry keeps, and how much room they may take.
	if v.db.Content.Meta == nil {
		return box
	}
	items := int(v.db.Content.Meta.HistoryMaxItems)
	megabytes := int(v.db.Content.Meta.HistoryMaxSize / (1024 * 1024))
	histModes := []string{"Delete old history records automatically", "Don't save history", "Keep history records forever"}
	histCur := 0
	switch {
	case items == 0:
		histCur = 1
	case items < 0:
		histCur = 2
	}
	lenEntry := newBlurEntry()
	if items > 0 {
		lenEntry.SetText(strconv.Itoa(items))
	}
	sizeEntry := newBlurEntry()
	sizeEntry.SetText(strconv.Itoa(megabytes))
	a.blurOnEnter(lenEntry, sizeEntry)
	lenBox := container.NewVBox(bold("History length, keep last records per entry:"), a.sixty(lenEntry))
	setHistory := func(mode int) {
		n := 10
		if t, err := strconv.Atoi(strings.TrimSpace(lenEntry.Text)); err == nil && t > 0 {
			n = t
		}
		mb, err := strconv.Atoi(strings.TrimSpace(sizeEntry.Text))
		if err != nil || mb < 0 {
			mb = megabytes
		}
		switch mode {
		case 1:
			n = 0
		case 2:
			n = -1
		}
		v.SetHistory(n, mb)
		setVisible(lenBox, mode == 0)
	}
	histSel := widget.NewSelect(histModes, nil)
	histSel.Selected = histModes[histCur]
	histSel.OnChanged = func(c string) {
		for i, m := range histModes {
			if m == c {
				setHistory(i)
			}
		}
	}
	lenEntry.OnChanged = func(string) { setHistory(0) }
	sizeEntry.OnChanged = func(string) {
		mode := 0
		for i, m := range histModes {
			if m == histSel.Selected {
				mode = i
			}
		}
		setHistory(mode)
	}
	if histCur != 0 {
		lenBox.Hide()
	}
	box.Add(bold("Entry history"))
	box.Add(a.sixty(histSel))
	box.Add(lenBox)
	box.Add(bold("History size, total MB per file:"))
	box.Add(a.sixty(sizeEntry))
	return box
}
