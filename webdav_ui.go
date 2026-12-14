package main

import (
	"errors"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// askWebDAV shows the address, user and password fields that KeeWeb asks for in More, WebDAV.
func (a *App) askWebDAV(title, confirm string, initial WebDAV, done func(WebDAV)) {
	urlEntry := newBlurEntry()
	urlEntry.SetText(initial.URL)
	user := newBlurEntry()
	user.SetPlaceHolder("no user")
	user.SetText(initial.User)
	pass := newBlurPassword()
	pass.SetPlaceHolder("no password")
	pass.SetText(initial.Password)
	// The hints are the lines that KeeWeb prints under the labels of the WebDAV settings.
	item := func(label, hint string, e fyne.CanvasObject) *widget.FormItem {
		f := widget.NewFormItem(label+":", e)
		f.HintText = hint
		return f
	}
	form := []*widget.FormItem{
		item("URL", "https://server/path/file.kdbx, or just file.kdbx", urlEntry),
		item("User", "WebDAV server user (if required)", user),
		item("Password", "WebDAV server password (this is not your file password)", pass),
	}
	d := dialog.NewForm(title, confirm, "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		u := strings.TrimSpace(urlEntry.Text)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			a.showError(title, errors.New("the address must start with https://"))
			return
		}
		done(WebDAV{URL: u, User: strings.TrimSpace(user.Text), Password: pass.Text})
	}, a.win)
	// Enter goes from one field to the next, and in the last one it confirms the dialog.
	urlEntry.OnSubmitted = func(string) { a.win.Canvas().Focus(user) }
	user.OnSubmitted = func(string) { a.win.Canvas().Focus(pass) }
	pass.OnSubmitted = func(string) { d.Submit() }
	d.Resize(fyne.NewSize(380, d.MinSize().Height))
	d.Show()
	a.win.Canvas().Focus(urlEntry)
}

// openWebDAV downloads a file from a server and asks for its master password on the open screen. bio is the name of a
// file chosen from the list, which keeps its fingerprint under that name.
func (a *App) openWebDAV(initial WebDAV, bio string) {
	a.askWebDAV("WebDAV Settings", "OK", initial, func(w WebDAV) { a.downloadWebDAV(w, bio, nil) })
}

// openRemembered opens a server file from the list. The server password that was kept is used without asking, and the
// settings dialog only shows when the server refuses it.
func (a *App) openRemembered(f lastFile) {
	w := WebDAV{URL: f.URL, User: f.User, Password: a.davPassword(f.URL, f.User)}
	if w.Password == "" {
		a.openWebDAV(w, f.Name)
		return
	}
	a.downloadWebDAV(w, f.Name, func() { a.openWebDAV(w, f.Name) })
}

// downloadWebDAV loads the file, and calls failed when it could not, or shows the error when failed is nil.
func (a *App) downloadWebDAV(w WebDAV, bio string, failed func()) {
	a.toast("Downloading")
	go func() {
		data, rev, err := w.Load()
		fyne.Do(func() {
			if err != nil {
				a.showError("Error", errString("There was an error opening file\n"+err.Error()))
				if failed != nil {
					failed()
				}
				return
			}
			a.openScreen.setFile(&pendingFile{name: w.nameOf(), data: data, web: &w, rev: rev, bio: bio})
		})
	}()
}

func davPassPref(u, user string) string { return "davpass:" + user + "@" + u }

// davPassword is the server password that was kept for a server file.
func (a *App) davPassword(u, user string) string {
	return a.fa.Preferences().String(davPassPref(u, user))
}

// saveToWebDAV uploads a vault as a new file on a server and keeps it in sync from then on.
func (a *App) saveToWebDAV(v *Vault) {
	a.askWebDAV("Save to WebDAV", "Save", WebDAV{URL: "https://"}, func(w WebDAV) {
		old, oldRev := v.Remote, v.Rev
		v.Remote, v.Rev = &w, ""
		v.Modified = true
		a.syncVault(v, func(err error) {
			if err != nil {
				v.Remote, v.Rev = old, oldRev
				if errors.Is(err, errRevConflict) {
					err = errors.New("a file with this address exists already")
				}
				a.showError("Save error", errString("Error saving to file\n"+err.Error()))
				return
			}
			a.rememberRemote(v.Name, w)
			a.toast("Saved " + v.Name)
		})
	})
}

func (a *App) rememberRemote(name string, w WebDAV) {
	var out []lastFile
	out = append(out, lastFile{Name: name, URL: w.URL, User: w.User})
	if p := a.fa.Preferences(); w.Password != "" {
		p.SetString(davPassPref(w.URL, w.User), w.Password)
	} else {
		p.RemoveValue(davPassPref(w.URL, w.User))
	}
	others := 0
	for _, f := range a.last {
		if f.Cached {
			out = append(out, f)
			continue
		}
		if f.URL != w.URL && others < 4 {
			out = append(out, f)
			others++
		}
	}
	a.last = out
	a.saveLast()
}

// syncVault uploads the changes of a vault on a server, or pulls the newer copy when there are none.
// The network runs in the background. The model is only touched on the interface thread.
func (a *App) syncVault(v *Vault, done func(error)) {
	if v.Remote == nil {
		return
	}
	if v.syncing {
		// The caller waits for an answer, so it tries again when the sync that is running has finished.
		if done != nil {
			time.AfterFunc(400*time.Millisecond, func() {
				fyne.Do(func() {
					// A file that was closed meanwhile is not uploaded.
					if a.hasVault(v) {
						a.syncVault(v, done)
					}
				})
			})
		}
		return
	}
	v.syncing = true
	a.foot.refresh()
	finish := func(err error) {
		if err != nil {
			logf("Sync of %s failed: %v", v.Name, err)
			v.syncErr = err.Error()
		} else {
			v.syncErr = ""
			logf("Synced %s", v.Name)
			v.SyncedAt = time.Now()
		}
		v.syncing = false
		a.foot.refresh()
		if done != nil {
			done(err)
		}
	}
	var step func(attempt int)
	step = func(attempt int) {
		if attempt > 3 {
			finish(errRevConflict)
			return
		}
		remote, rev := *v.Remote, v.Rev
		if !v.Modified && rev != "" {
			pullGen := v.changeGen
			go func() {
				cur, err := remote.Stat()
				var fresh *Vault
				var newRev string
				if err == nil && cur != rev {
					var data []byte
					data, newRev, err = remote.Load()
					if err == nil {
						fresh, err = OpenVault(v.Name, v.Path, data, v.Password, v.KeyFile)
					}
				}
				fyne.Do(func() {
					// An edit made while the copy was loading is kept, and the next sync uploads it.
					if err == nil && fresh != nil && v.changeGen == pullGen {
						v.replaceFrom(fresh)
						v.Rev = newRev
						a.rebind()
					}
					finish(err)
				})
			}()
			return
		}
		gen := v.changeGen
		data, err := v.Encode()
		if err != nil {
			finish(err)
			return
		}
		go func() {
			newRev, err := remote.Save(data, rev)
			if errors.Is(err, errRevConflict) && rev != "" {
				rdata, rrev, e := remote.Load()
				var fresh *Vault
				if e == nil {
					fresh, e = OpenVault(v.Name, v.Path, rdata, v.Password, v.KeyFile)
				}
				fyne.Do(func() {
					if e != nil {
						finish(e)
						return
					}
					v.Merge(fresh)
					v.Rev, v.Modified = rrev, true
					a.rebind()
					step(attempt + 1)
				})
				return
			}
			fyne.Do(func() {
				if err != nil {
					finish(err)
					return
				}
				v.Rev, v.Created = newRev, false
				// An edit made while the upload ran is not in it, so the file stays changed.
				if v.changeGen == gen {
					v.saved()
				}
				finish(nil)
			})
		}()
	}
	step(0)
}

// rebind keeps the selection and the menu filter after a merge replaced or removed objects, then redraws.
func (a *App) rebind() {
	var sel string
	if a.selected != nil {
		sel = a.selected.ID()
	}
	var grp string
	if a.filter.Group != nil {
		grp = a.filter.Group.ID()
	}
	a.selected = nil
	for _, v := range a.vaults {
		groups, entries := v.index()
		for _, e := range entries {
			if sel != "" && e.ID() == sel {
				a.selected = e
			}
		}
		if grp != "" && a.filter.Vault == v {
			a.filter.Group = nil
			for _, g := range groups {
				if g.ID() == grp {
					a.filter.Group = g
				}
			}
			if a.filter.Group == nil {
				a.filter = Filter{Kind: filterAll}
			}
		}
	}
	if a.selected == nil {
		a.showDetails = false
	}
	a.refreshAll()
}

// autoSync uploads the changes of the files on a server and pulls the changes made on other devices.
func (a *App) autoSync() {
	for _, v := range a.vaults {
		if v.Remote != nil {
			a.syncVault(v, nil)
		}
	}
}

// changed is called when a file was edited. With "On every change" in Settings, a file on a server is uploaded soon after.
func (a *App) changed(v *Vault) {
	a.storeAfterChange(v)
	if v.Remote == nil || a.fa.Preferences().Int("autoSaveInterval") != -1 {
		return
	}
	v.syncGen++
	gen := v.syncGen
	time.AfterFunc(2*time.Second, func() {
		fyne.Do(func() {
			if v.syncGen == gen && v.Modified {
				a.syncVault(v, nil)
			}
		})
	})
}
