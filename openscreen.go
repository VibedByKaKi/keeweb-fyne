package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type pendingFile struct {
	name string
	path string
	data []byte
	web  *WebDAV
	rev  string
	// cached is set for a file that comes from the app storage.
	cached bool
	// bio is the name that the file keeps its fingerprint under. Only a file chosen from the list has one, because
	// a picked file of the same name may be another file.
	bio string
	// pending is set for the stored copy of a server file that has changes the server does not have.
	pending bool
}

// openScreen is the first screen: the Open, New, Demo and More icons and the password field.
type openScreen struct {
	a    *App
	root *fyne.Container

	file    *pendingFile
	keyName string
	keyData []byte
	keyPath string

	icons   *fyne.Container
	lower   *fyne.Container
	webdav  fyne.CanvasObject
	demoTop fyne.CanvasObject
	demoLow fyne.CanvasObject
	fake    *tapRow
	pass    *blurEntry
	enter   *iconButton
	enterIn *iconButton
	spin    []*widget.Activity
	// capsWarn is the Caps Lock warning above the field, which is empty most of the time.
	capsWarn *widget.Label
	// errBorder is the red line around the password field after a wrong password.
	errBorder *canvas.Rectangle
	message   *widget.Label
	keyRow    *tapRow
	bioRow    *tapRow
	bioBusy   bool
	keyText   *widget.Label
	lastBox   *fyne.Container
	busy      bool
}

// openLayout stacks its children in a column, centered, a little above the middle like KeeWeb.
type openLayout struct{}

func (openLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	var w, h float32
	for _, o := range objs {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		if ms.Width > w {
			w = ms.Width
		}
		h += ms.Height
	}
	return fyne.NewSize(w, h)
}

func (openLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	// KeeWeb centers the icons and the field as one block in the window.
	y := size.Height/2 - 108
	if y < 8 {
		y = 8
	}
	for i, o := range objs {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		wd := ms.Width
		if i == len(objs)-1 {
			// The field is 38% of the window wide, or 16 em under 1000 px, or the window less 20 px on a phone, and
			// the area has the room of the Enter button on both sides.
			switch {
			case size.Width <= mobileWidth:
				wd = size.Width - 20
			case size.Width > 1000:
				wd = size.Width*0.38 + 108
			default:
				wd = 16*19 + 108
			}
		}
		if wd > size.Width-24 {
			wd = size.Width - 24
		}
		o.Resize(fyne.NewSize(wd, ms.Height))
		o.Move(fyne.NewPos((size.Width-wd)/2, y))
		y += ms.Height
	}
}

func newOpenScreen(a *App) *openScreen {
	s := &openScreen{a: a}

	tile := func(res fyne.Resource, label string, tap func()) fyne.CanvasObject {
		icon := widget.NewIcon(res)
		cap := newCLabel(label, theme.ColorNamePlaceHolder)
		cap.SetSize(0.8)
		cap.Natural = true
		cap.Center = true
		content := container.New(layout.NewCustomPaddedVBoxLayout(6), sized(56, 56, container.NewCenter(sized(56, 56, icon))), cap)
		r := newTapRow(sized(64, 0, content), tap)
		r.NoHover = false
		r.Pad = fyne.NewSize(10, 8)
		return r
	}
	// KeeWeb moves the Demo icon under More once the demo has been opened.
	s.demoTop = tile(iconMagic, "Demo", s.openDemo)
	s.demoLow = tile(iconMagic, "Demo", s.openDemo)
	s.icons = container.New(&rowLayout{Gap: 0, Stretch: -1},
		tile(iconLock, "Open", s.pickFile),
		tile(theme.ContentAddIcon(), "New", s.createNew),
		s.demoTop,
		tile(theme.MoreHorizontalIcon(), "More", s.toggleMore),
	)
	s.webdav = tile(iconServer, "WebDAV", func() { a.openWebDAV(WebDAV{URL: "https://"}, "") })
	s.lower = container.New(&rowLayout{Gap: 0, Stretch: -1},
		s.webdav,
		s.demoLow,
		tile(iconBolt, "Generate", func() { a.showGenerator(s.lower) }),
		tile(theme.SettingsIcon(), "Settings", func() { a.toggleSettings() }),
	)
	s.lower.Hide()
	s.placeDemo()
	s.placeStorage()

	s.fake = newTapRow(muted("Click to open a file"), s.pickFile)
	s.fake.NoHover = true
	s.fake.Pad = fyne.NewSize(12, 0)
	s.fake.MinHeight = 54
	border := canvas.NewRectangle(color.Transparent)
	border.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	border.StrokeWidth = 1
	border.CornerRadius = theme.InputRadiusSize()
	fakeBox := container.NewStack(border, s.fake)

	s.pass = newBlurPassword()
	s.pass.OnSubmitted = func(string) { s.openSelected() }
	s.pass.Hide()
	s.enter = newIconButton(iconEnter, s.activate)
	s.enter.W, s.enter.H = 50, 50
	// On a phone the button sits inside the field, at its right end.
	s.enterIn = newIconButton(iconEnter, s.activate)
	s.enterIn.W, s.enterIn.H = 50, 50

	s.errBorder = canvas.NewRectangle(color.Transparent)
	s.errBorder.StrokeWidth = 2
	s.errBorder.CornerRadius = theme.InputRadiusSize()
	s.pass.OnChanged = func(string) {
		if s.errBorder.StrokeColor != color.Transparent {
			s.errBorder.StrokeColor = color.Transparent
			s.errBorder.Refresh()
		}
	}
	inputStack := container.NewThemeOverride(container.NewStack(fakeBox, s.pass, s.errBorder), bigText{})
	// KeeWeb centers the field and puts the Enter button to the right of it, outside of its width. An empty box of
	// the same width on the left keeps the field centered.
	balance := container.New(deskOnly{a: a}, sized(50, 0, canvas.NewRectangle(color.Transparent)))
	// While a file opens, a turning wheel takes the place of the arrow.
	s.spin = []*widget.Activity{widget.NewActivity(), widget.NewActivity()}
	for _, sp := range s.spin {
		sp.Hide()
	}
	side := container.New(deskOnly{a: a}, container.NewStack(s.enter, container.NewCenter(sized(28, 28, s.spin[0]))))
	inside := container.New(mobileOnly{a: a}, container.NewStack(s.enterIn, container.NewCenter(sized(28, 28, s.spin[1]))))
	// The reveal button of the field is at its right end, so the Enter button stays to the left of it and does not
	// take the taps that are meant for the reveal button.
	revealRoom := container.New(mobileOnly{a: a}, sized(44, 0, canvas.NewRectangle(color.Transparent)))
	field := container.NewStack(container.NewBorder(nil, nil, balance, side, inputStack), container.NewBorder(nil, nil, nil, container.NewHBox(inside, revealRoom), nil))
	s.message = widget.NewLabel("")
	s.message.Importance = widget.DangerImportance
	s.message.Alignment = fyne.TextAlignCenter
	s.message.Wrapping = fyne.TextWrapWord
	s.message.Selectable = true
	s.message.Hide()

	s.keyText = widget.NewLabel("key file")
	s.keyRow = newTapRow(container.NewHBox(widget.NewIcon(iconKey), s.keyText), s.pickKeyFile)
	s.keyRow.Hide()
	s.bioRow = newTapRow(container.NewHBox(widget.NewLabel("Unlock with fingerprint")), s.fingerprint)
	s.bioRow.Hide()

	s.lastBox = container.NewVBox()

	// The line above the field holds the Caps Lock warning of KeeWeb, which is empty most of the time.
	s.capsWarn = widget.NewLabel("⚠ Caps Lock is on")
	s.capsWarn.Importance = widget.LowImportance
	s.capsWarn.Hide()
	capsRow := sized(0, 35, container.NewBorder(nil, nil, nil, s.capsWarn, nil))
	passArea := container.NewVBox(capsRow, field, s.message, container.NewCenter(s.keyRow), container.NewCenter(s.bioRow), s.lastBox)
	s.root = container.New(openLayout{}, s.icons, s.lower, passArea)
	s.refreshLast()
	s.watchCaps()

	a.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if len(uris) == 0 || a.panel != "" {
			return
		}
		u := uris[0]
		if lower := strings.ToLower(u.Name()); strings.HasSuffix(lower, ".kdbx") || strings.HasSuffix(lower, ".kdb") {
			if err := badFile(u.Name()); err != nil {
				a.showError("Bad file", err)
				return
			}
			if a.hasVaults() {
				a.openFromAnywhere()
			}
			s.setFile(&pendingFile{name: u.Name(), path: u.Path()})
			return
		}
		if data, err := os.ReadFile(u.Path()); err == nil {
			s.keyName, s.keyData = u.Name(), data
			s.keyText.SetText(u.Name())
		}
	})
	return s
}

// openFromAnywhere shows the open screen on top of the open vaults, the way "Open / New" does in KeeWeb.
func (a *App) openFromAnywhere() {
	a.panel = ""
	a.openScreen.root.Show()
	a.main.Hide()
	a.settings.root.Hide()
	a.openScreen.refreshLast()
	a.body.Refresh()
}

func (s *openScreen) reset() {
	s.file = nil
	s.keyData, s.keyName, s.keyPath = nil, "", ""
	s.keyText.SetText("key file")
	s.pass.SetText("")
	s.pass.Hide()
	s.fake.Show()
	s.keyRow.Hide()
	s.bioRow.Hide()
	s.message.Hide()
	s.refreshLast()
}

func (s *openScreen) refreshLast() {
	s.lastBox.Objects = nil
	for _, f := range s.a.last {
		f := f
		name := widget.NewLabel(f.Name)
		del := newIconButton(theme.CancelIcon(), func() { s.a.askForgetLast(f, s.refreshLast) })
		icon := fyne.Resource(theme.DocumentIcon())
		if f.URL != "" {
			icon = iconServer
		}
		row := newTapRow(container.NewBorder(nil, nil, widget.NewIcon(icon), del, name), func() {
			if f.URL != "" {
				s.a.openRemembered(f)
				return
			}
			defer s.applyRememberedKey(f.Name)
			if f.Cached {
				data, ok := s.a.cachedData(f.Name)
				if !ok {
					s.a.showError("Error", errString("There was an error opening file\n"+errString("The copy of "+f.Name+" in the app storage is gone.").Error()))
					s.a.forgetLast(f)
					s.refreshLast()
					return
				}
				s.setFile(&pendingFile{name: f.Name + ".kdbx", data: data, cached: true, bio: f.Name})
				return
			}
			s.setFile(&pendingFile{name: f.Name, path: f.Path, bio: f.Name})
		})
		row.Pad = fyne.NewSize(8, 2)
		s.lastBox.Add(row)
	}
	s.lastBox.Refresh()
	s.root.Refresh()
}

func (s *openScreen) setEnter(res fyne.Resource) {
	busy := res == iconSpinner
	if busy {
		res = iconBlank
	}
	s.enter.SetIcon(res)
	s.enterIn.SetIcon(res)
	for _, sp := range s.spin {
		if busy {
			sp.Show()
			sp.Start()
		} else {
			sp.Stop()
			sp.Hide()
		}
	}
}

// placeDemo shows the Demo icon in the first row, or under More after the demo was opened once.
func (s *openScreen) placeDemo() {
	opened := s.a.fa.Preferences().Bool("demoOpened")
	setVisible(s.demoTop, !opened)
	setVisible(s.demoLow, opened)
	s.icons.Refresh()
	s.lower.Refresh()
}

// placeStorage shows the WebDAV icon when the storage is on in Settings.
func (s *openScreen) placeStorage() {
	setVisible(s.webdav, s.a.webdavEnabled())
	s.lower.Refresh()
}

func (s *openScreen) toggleMore() {
	if s.lower.Visible() {
		s.lower.Hide()
	} else {
		s.lower.Show()
	}
	s.root.Refresh()
}

func (s *openScreen) activate() {
	// With no file chosen the Enter button does nothing, like in KeeWeb.
	if s.file == nil {
		return
	}
	s.openSelected()
}

func (s *openScreen) pickFile() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			s.a.showError("Error", errString("There was an error opening file\n"+err.Error()))
			return
		}
		if r == nil {
			return
		}
		pf := &pendingFile{name: r.URI().Name(), path: r.URI().Path()}
		data, err := readAll(r)
		if err != nil {
			s.a.showError("Error", errString("There was an error opening file\n"+err.Error()))
			return
		}
		pf.data = data
		s.setFile(pf)
	}, s.a.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".kdbx"}))
	d.Show()
}

func (s *openScreen) pickKeyFile() {
	// A click on the name of a key file that was chosen drops it, like in KeeWeb.
	if len(s.keyData) > 0 {
		s.keyData, s.keyName, s.keyPath = nil, "", ""
		s.keyText.SetText("key file")
		s.keyRow.Refresh()
		return
	}
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		name := r.URI().Name()
		data, err := readAll(r)
		if err != nil {
			s.a.showError("Error reading key file", err)
			return
		}
		s.keyName, s.keyData, s.keyPath = name, data, r.URI().Path()
		s.keyText.SetText(name)
		s.keyRow.Refresh()
	}, s.a.win)
	d.Show()
}

// badFile explains why a file that was picked cannot be opened, or returns nil.
func badFile(name string) error {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".kdbx":
		return nil
	case ".kdb":
		return errString("You are opening an old version format file (KDB). This app supports only new format (kdbx), please use KeePass v2 to convert between them.")
	}
	return errString("This file format is not supported. This app works with KeePass database format files (kdbx).")
}

func (s *openScreen) setFile(f *pendingFile) {
	s.file = f
	s.message.Hide()
	s.fake.Hide()
	s.pass.Show()
	s.pass.SetText("")
	s.pass.SetPlaceHolder("Password for " + strings.TrimSuffix(f.name, filepath.Ext(f.name)))
	s.keyRow.Show()
	withBio := f.bio != "" && s.a.bioEnabled(f.bio)
	setVisible(s.bioRow, withBio)
	s.root.Refresh()
	s.a.win.Canvas().Focus(s.pass)
	if withBio {
		s.fingerprint()
	}
}

// fingerprint fills in the password and the key file of the chosen file after a fingerprint, and opens it.
func (s *openScreen) fingerprint() {
	if s.file == nil || s.file.bio == "" || s.busy || s.bioBusy {
		return
	}
	f := s.file
	s.bioBusy = true
	s.a.unlockBio(f.bio, func(sec bioSecret, err error) {
		s.bioBusy = false
		if s.file != f || s.busy {
			return
		}
		switch {
		case err == nil:
			s.pass.SetText(sec.Password)
			if len(sec.Key) > 0 {
				s.keyData, s.keyName, s.keyPath = sec.Key, sec.KeyName, ""
				s.keyText.SetText(sec.KeyName)
				s.keyRow.Refresh()
			}
			s.openSelected()
		case errors.Is(err, errBioCancelled):
		case errors.Is(err, errBioChanged):
			setVisible(s.bioRow, false)
			s.message.SetText("The fingerprints of this device changed. Type the password again.")
			s.message.Show()
			s.root.Refresh()
		default:
			s.message.SetText("The fingerprint did not work: " + err.Error())
			s.message.Show()
			s.root.Refresh()
		}
	})
}

// fail ends an open that did not work. Like KeeWeb, a wrong password only turns the field red, and any other error is
// an alert.
func (s *openScreen) fail(msg string) {
	s.busy = false
	s.setEnter(iconEnter)
	s.pass.Enable()
	s.message.Hide()
	if msg == "Invalid password or key file" {
		s.errBorder.StrokeColor = theme.Color(theme.ColorNameError)
		s.errBorder.Refresh()
		s.a.win.Canvas().Focus(s.pass)
		s.pass.TypedShortcut(&fyne.ShortcutSelectAll{})
	} else if msg == "File not found" {
		s.a.showError("Error", errString("File not found"))
	} else {
		s.a.showError("Error", errString("There was an error opening file\n"+msg))
	}
	s.root.Refresh()
}

func (s *openScreen) openSelected() {
	if s.file == nil || s.busy {
		return
	}
	f := s.file
	password := s.pass.Text
	key, keyName, keyPath := s.keyData, s.keyName, s.keyPath
	s.busy = true
	s.pass.Disable()
	s.setEnter(iconSpinner)
	s.message.Hide()
	go func() {
		data := f.data
		var err error
		if data == nil {
			data, err = os.ReadFile(f.path)
		}
		var v *Vault
		if err == nil {
			name := strings.TrimSuffix(f.name, filepath.Ext(f.name))
			v, err = OpenVault(name, f.path, data, password, key)
		}
		if err == nil {
			v.KeyName = keyName
		}
		if err == nil && f.web != nil {
			v.Remote, v.Rev = f.web, f.rev
			v.Modified = f.pending
		}
		fyne.Do(func() {
			if err != nil {
				s.fail(errorText(err))
				return
			}
			s.busy = false
			s.setEnter(iconEnter)
			s.pass.Enable()
			// The password field is about to go, and the keyboard of a phone would stay up for it.
			s.a.win.Canvas().Unfocus()
			switch {
			case f.web != nil:
				s.a.rememberRemote(v.Name, *f.web)
			case s.a.offlineOn():
				// The app keeps its own copy, which is listed on the open screen. Opening the same file again replaces
				// that copy, and a different file with the same name gets a number.
				origin := f.path
				if origin == "" {
					origin = f.name
				}
				// Two files of one name from different folders have one origin on the web and on a phone, as the
				// browser does not tell the folder.
				open := func(name string) bool {
					for _, x := range s.a.vaults {
						if x.Name == name {
							return true
						}
					}
					return false
				}
				stored := ""
				if !f.cached {
					stored = s.a.storedFrom(origin)
				}
				// finish keeps the file. With keepBoth, a stored copy of the same name stays and this file gets a number.
				finish := func(keepBoth bool) {
					switch {
					case f.cached:
						origin = ""
					case stored != "" && !open(stored) && !keepBoth:
						v.Name = stored
						v.Root.Name = v.Name
					case s.a.hasName(v.Name):
						v.Name = s.a.freeName(v.Name)
						v.Root.Name = v.Name
					}
					if keepBoth {
						// The new copy has its own origin, so that it does not share one with the copy that stays. The
						// browser never gives that origin back, so opening the file again asks the question again.
						origin += "#" + v.Name
					}
					s.a.cacheDataFrom(v.Name, origin, data)
					s.a.rememberKey(v.Name, keyName, key, keyPath)
					s.reset()
					s.a.addVault(v)
				}
				// A browser and a phone do not tell the folder, so a stored file of this name may be the same file or
				// another one. The user decides.
				// The same bytes are the same file, which needs no question.
				same := false
				if old, ok := s.a.cachedData(stored); ok {
					same = bytes.Equal(old, data)
				}
				if stored != "" && !open(stored) && !f.cached && !same {
					dialog.NewCustomConfirm("File already stored", "Replace", "Keep both",
						wrapLabel("A file named "+stored+" is already stored in the app. Replace it with this file, or keep both?"),
						func(replace bool) { finish(!replace) }, s.a.win).Show()
					return
				}
				finish(false)
				return
			default:
				s.a.rememberFile(v.Name, f.path)
			}
			s.a.rememberKey(v.Name, keyName, key, keyPath)
			s.reset()
			s.a.addVault(v)
		})
	}()
}

func (s *openScreen) createNew() {
	name := "New"
	for i := 0; s.a.hasName(name); i++ {
		name = "New" + itoa(i+1)
	}
	v := NewVault(name)
	s.a.newFileKdf(v)
	s.a.addVault(v)
}

// hasName tells whether a file of that name is open or kept in the app storage.
func (a *App) hasName(name string) bool {
	for _, v := range a.vaults {
		if v.Name == name {
			return true
		}
	}
	_, stored := a.cachedData(name)
	return stored
}

// freeName gives name, or name with a number when a file of that name is open or kept in the app storage.
func (a *App) freeName(name string) string {
	if !a.hasName(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s (%d)", name, i); !a.hasName(n) {
			return n
		}
	}
}

func (s *openScreen) openDemo() {
	for _, v := range s.a.vaults {
		if v.Demo {
			s.a.panel = ""
			s.a.updateScreens()
			return
		}
	}
	v, err := OpenDemo()
	if err != nil {
		s.a.showError("Error opening demo", err)
		return
	}
	s.a.fa.Preferences().SetBool("demoOpened", true)
	s.placeDemo()
	s.a.addVault(v)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

// bigText is the theme of the password field, which KeeWeb draws with large text.
type bigText struct{}

func (bigText) cur() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

func (b bigText) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	return b.cur().Color(n, v)
}
func (b bigText) Font(s fyne.TextStyle) fyne.Resource     { return b.cur().Font(s) }
func (b bigText) Icon(n fyne.ThemeIconName) fyne.Resource { return b.cur().Icon(n) }
func (b bigText) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNameText {
		return 20
	}
	return b.cur().Size(n)
}

// rememberKey keeps the key file of a file as the Remember key files setting says: its bytes in the app storage, or
// only its path. It keeps nothing for a file without a key file.
func (a *App) rememberKey(file, keyName string, key []byte, keyPath string) {
	p := a.fa.Preferences()
	p.RemoveValue("key:" + file)
	p.RemoveValue("keypath:" + file)
	switch p.String("rememberKeyFiles") {
	case "data":
		if len(key) > 0 {
			p.SetString("key:"+file, base64.StdEncoding.EncodeToString(key))
			p.SetString("keyname:"+file, keyName)
		}
	case "path":
		if keyPath != "" {
			p.SetString("keypath:"+file, keyPath)
		}
	}
}

// applyRememberedKey fills in the key file that was remembered for a file chosen from the list.
func (s *openScreen) applyRememberedKey(file string) {
	p := s.a.fa.Preferences()
	if enc := p.String("key:" + file); enc != "" {
		if data, err := base64.StdEncoding.DecodeString(enc); err == nil {
			s.keyData, s.keyName, s.keyPath = data, p.String("keyname:"+file), ""
		}
	} else if path := p.String("keypath:" + file); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			s.keyData, s.keyName, s.keyPath = data, filepath.Base(path), path
		}
	} else {
		return
	}
	s.keyText.SetText(s.keyName)
	s.keyRow.Refresh()
}

// watchCaps shows the warning of KeeWeb while Caps Lock is on and the password field has the focus. Only the web build
// can tell, because a browser reports it with the key events.
func (s *openScreen) watchCaps() {
	if !isWeb() {
		return
	}
	go func() {
		for range time.Tick(300 * time.Millisecond) {
			fyne.Do(func() {
				on := capsLockOn() && s.root.Visible() && s.pass.Visible() && s.a.win.Canvas().Focused() == fyne.Focusable(s.pass)
				if on != s.capsWarn.Visible() {
					setVisible(s.capsWarn, on)
				}
			})
		}
	}()
}
