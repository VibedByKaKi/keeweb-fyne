package main

import (
	"encoding/base64"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// A browser and a phone have no file to save to. Like KeeWeb, the app keeps the files that were opened or created in
// its own storage, lists them on the open screen, and saves the changes there. Settings, Storage can turn this off.

const maxLastFiles = 8

func cacheKey(name string) string { return "cache:" + name }

// offlineOn tells whether opened files are kept in the app storage.
func (a *App) offlineOn() bool {
	return !canWritePath() && !a.fa.Preferences().Bool("disableOfflineStorage")
}

// cacheable tells whether a vault is kept in the app storage.
func (a *App) cacheable(v *Vault) bool {
	return a.offlineOn() && v.Remote == nil && !v.Demo
}

// cachedData returns the stored bytes of a file.
func (a *App) cachedData(name string) ([]byte, bool) {
	s := a.fa.Preferences().String(cacheKey(name))
	if s == "" {
		return nil, false
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	return data, true
}

// cacheData stores the bytes of a file and lists it on the open screen.
func (a *App) cacheData(name string, data []byte) { a.cacheDataFrom(name, "", data) }

// cacheDataFrom stores a file that came from origin, such as the path of the file that was picked.
func (a *App) cacheDataFrom(name, origin string, data []byte) {
	a.fa.Preferences().SetString(cacheKey(name), base64.StdEncoding.EncodeToString(data))
	a.rememberCached(name, origin)
}

// storedFrom is the name of the stored file that was made from origin, or "".
func (a *App) storedFrom(origin string) string {
	for _, f := range a.last {
		if f.Cached && origin != "" && f.Origin == origin {
			return f.Name
		}
	}
	return ""
}

// cacheVault saves the current state of a vault in the app storage.
func (a *App) cacheVault(v *Vault) error {
	data, err := v.Encode()
	if err != nil {
		return err
	}
	a.cacheData(v.Name, data)
	logf("Stored %s in the app storage", v.Name)
	return nil
}

func (a *App) rememberCached(name, origin string) {
	entry := lastFile{Name: name, Cached: true, Origin: origin}
	for _, f := range a.last {
		if f.Cached && f.Name == name && origin == "" {
			entry.Origin = f.Origin
		}
	}
	out := []lastFile{entry}
	others := 0
	for _, f := range a.last {
		if f.Cached && f.Name == name {
			continue
		}
		// The files that the app keeps are never dropped, because nothing else holds their data.
		if !f.Cached {
			if others >= maxLastFiles {
				continue
			}
			others++
		}
		out = append(out, f)
	}
	a.last = out
	a.saveLast()
}

// forgetLast removes a file from the open screen and, when the app holds its only copy, deletes that copy.
func (a *App) forgetLast(f lastFile) {
	var out []lastFile
	for _, x := range a.last {
		if x != f {
			out = append(out, x)
		}
	}
	a.last = out
	a.saveLast()
	if f.Cached {
		a.fa.Preferences().RemoveValue(cacheKey(f.Name))
	}
	if f.URL != "" {
		a.fa.Preferences().RemoveValue(davPassPref(f.URL, f.User))
		a.fa.Preferences().RemoveValue(davCachePref(f.URL, f.User))
	}
	a.disableBio(f.Name)
}

// askForgetLast removes a listed file. A file that only the app holds needs a confirmation, like in KeeWeb.
func (a *App) askForgetLast(f lastFile, done func()) {
	if !f.Cached {
		a.forgetLast(f)
		done()
		return
	}
	d := dialog.NewCustomConfirm("Delete local file?", "Yes", "No",
		wrapLabel("The file you are deleting is stored only inside the app. Delete it permanently?"), func(ok bool) {
			if ok {
				a.forgetLast(f)
				done()
			}
		}, a.win)
	d.Show()
}

// storeAfterChange saves a changed vault in the app storage a little later, so that a reload does not lose it.
func (a *App) storeAfterChange(v *Vault) {
	if v.Remote != nil {
		v.storeGen++
		gen := v.storeGen
		time.AfterFunc(3*time.Second, func() {
			fyne.Do(func() {
				if v.storeGen == gen && v.Remote != nil && a.hasVault(v) {
					if data, err := v.Encode(); err == nil {
						a.cacheRemote(*v.Remote, data, v.Rev, v.Modified)
					}
				}
			})
		})
		return
	}
	if !a.cacheable(v) {
		return
	}
	v.storeGen++
	gen := v.storeGen
	time.AfterFunc(3*time.Second, func() {
		fyne.Do(func() {
			if v.storeGen == gen && a.cacheable(v) && a.hasVault(v) {
				if err := a.cacheVault(v); err != nil {
					logf("Could not store %s: %v", v.Name, err)
				}
			}
		})
	})
}

func (a *App) hasVault(v *Vault) bool {
	for _, x := range a.vaults {
		if x == v {
			return true
		}
	}
	return false
}

// saveQuietly saves a vault where it lives: the file, the server or the app storage. It reports false when the vault
// has no such place. The answer comes through done, because a server answers later.
func (a *App) saveQuietly(v *Vault, done func(saved bool, err error)) {
	switch {
	case v.Remote != nil:
		a.syncVault(v, func(err error) { done(err == nil, err) })
	case v.Path != "" && canWritePath():
		data, err := v.Encode()
		if err == nil {
			err = os.WriteFile(v.Path, data, 0o600)
		}
		if err == nil {
			v.saved()
		}
		done(err == nil, err)
	case a.cacheable(v):
		done(true, a.cacheVault(v))
	default:
		done(false, nil)
	}
}

// lock closes every file. Unsaved changes are saved first when the app saves automatically, and otherwise the user
// chooses, like in KeeWeb.
func (a *App) lock() {
	if !a.hasVaults() {
		return
	}
	var unsaved []*Vault
	for _, v := range a.vaults {
		if v.Modified && !v.Demo {
			unsaved = append(unsaved, v)
		}
	}
	if len(unsaved) == 0 {
		a.closeAll()
		return
	}
	// A file with no place to go, such as a new file on a desktop, cannot be saved here.
	canSave := true
	for _, v := range unsaved {
		if v.Remote == nil && !(v.Path != "" && canWritePath()) && !a.cacheable(v) {
			canSave = false
		}
	}
	if canSave && a.fa.Preferences().BoolWithFallback("autoSave", true) {
		a.saveAndLock(unsaved)
		return
	}
	a.askLock(unsaved, canSave)
}

func (a *App) closeAll() {
	a.vaults = nil
	a.selected = nil
	a.filter = Filter{Kind: filterAll}
	a.query = ""
	a.showDetails = false
	a.panel = ""
	a.openScreen.reset()
	a.refreshAll()
}

// saveAndLock saves the unsaved vaults and then closes everything. A vault that cannot be saved keeps the app open
// and shows what failed.
func (a *App) saveAndLock(unsaved []*Vault) {
	pending := len(unsaved)
	var failed []string
	finish := func() {
		if len(failed) > 0 {
			word := "file"
			if len(failed) > 1 {
				word = "files"
			}
			a.showError("Save Error", errString("Failed to auto-save "+word+": "+strings.Join(failed, ", ")+"."))
			return
		}
		a.closeAll()
	}
	for _, v := range unsaved {
		v := v
		a.saveQuietly(v, func(saved bool, err error) {
			if !saved || err != nil {
				failed = append(failed, v.Name)
			}
			pending--
			if pending == 0 {
				finish()
			}
		})
	}
}

// errString is an error made of a text.
type errString string

func (e errString) Error() string { return string(e) }

// askLock is the alert of KeeWeb for a lock with unsaved changes: save, discard or cancel.
func (a *App) askLock(unsaved []*Vault, canSave bool) {
	var d *dialog.CustomDialog
	auto := widget.NewCheck("Save changes automatically", nil)
	save := widget.NewButton("Save changes", func() {
		if auto.Checked {
			a.fa.Preferences().SetBool("autoSave", true)
		}
		d.Hide()
		a.saveAndLock(unsaved)
	})
	save.Importance = widget.HighImportance
	discard := widget.NewButton("Discard changes", func() {
		d.Hide()
		a.closeAll()
	})
	discard.Importance = widget.DangerImportance
	cancel := widget.NewButton("Cancel", func() { d.Hide() })
	buttons := container.NewHBox(save, discard, cancel)
	body := container.NewVBox(wrapLabel("You have unsaved changes that will be lost. Continue?"), auto, buttons)
	if !canSave {
		buttons = container.NewHBox(discard, cancel)
		body = container.NewVBox(wrapLabel("You have unsaved changes that will be lost. Continue?"), buttons)
	}
	d = dialog.NewCustomWithoutButtons("Lock", body, a.win)
	d.Show()
}

// confirmClose closes a file. The app storage takes the changes of a file that lives there, and the user is asked
// about the others.
func (a *App) confirmClose(v *Vault) {
	if !v.Modified || v.Demo {
		a.closeVault(v)
		return
	}
	if a.cacheable(v) {
		if err := a.cacheVault(v); err == nil {
			a.closeVault(v)
			return
		}
	}
	d := dialog.NewCustomConfirm("Unsaved changes", "Close and lose changes", "Don't close",
		wrapLabel("There are unsaved changes in this file"), func(ok bool) {
			if ok {
				a.closeVault(v)
			}
		}, a.win)
	d.Show()
}

// renameStored moves what the app keeps for a file, its stored copy and its key file, to the new name of the file.
func (a *App) renameStored(old, neu string) {
	p := a.fa.Preferences()
	a.disableBio(neu)
	prefixes := []string{"key:", "keyname:", "keypath:", "bio:"}
	if _, ok := a.cachedData(old); ok {
		prefixes = append(prefixes, "cache:")
	}
	for _, prefix := range prefixes {
		if v := p.String(prefix + old); v != "" {
			p.SetString(prefix+neu, v)
			p.RemoveValue(prefix + old)
		}
	}
	for i, f := range a.last {
		if f.Name == old {
			a.last[i].Name = neu
		}
	}
	a.saveLast()
}
