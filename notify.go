package main

import (
	"fmt"
	"sync"
	"time"
)

// Where the system has them, the selected entry is shown in a notification with buttons that copy its user name,
// password and one-time code, and a copy of a password or code is marked so that the clipboard does not preview it.
// The platform files fill in these hooks, which stay nil elsewhere.

// entryNotifier is the notification of the selected entry.
type entryNotifier interface {
	Show(title, user string, hasUser, hasPass, hasTotp bool)
	Clear()
	// Toast shows a short message that is visible even when the app is in the background.
	Toast(msg string)
}

var (
	notifier entryNotifier
	// markedClipboard copies a text and marks it as sensitive. It returns false when it could not.
	markedClipboard func(text string) bool
)

// noteApp is the app that the buttons of the notification act on.
var noteApp struct {
	sync.Mutex
	a *App
}

// setClipboard copies a text. A secret goes through markedClipboard when there is one.
func (a *App) setClipboard(text string, secret bool) {
	if secret && markedClipboard != nil && markedClipboard(text) {
		return
	}
	a.fa.Clipboard().SetContent(text)
}

// otpSpec is the secret of the one-time code of an entry, or "".
func (e *Entry) otpSpec() string {
	for _, f := range e.Custom {
		if isOTPKey(f.Key) {
			return f.Value
		}
	}
	return ""
}

// syncNotification shows the selected entry in the notification, or removes the notification when no entry is selected
// or the files are locked.
func (a *App) syncNotification() {
	if notifier == nil {
		return
	}
	e := a.selected
	if e == nil || !a.hasVaults() || a.panel == "settings" {
		if a.noted != "" {
			a.noted = ""
			notifier.Clear()
		}
		return
	}
	spec := e.otpSpec()
	_, err := totpCode(spec, time.Now())
	hasTotp := spec != "" && err == nil
	key := fmt.Sprint(e.ID(), "\x00", e.Title, "\x00", e.User, "\x00", e.Password != "", hasTotp)
	if key == a.noted {
		return
	}
	a.noted = key
	title := e.Title
	if title == "" {
		title = "(no title)"
	}
	notifier.Show(title, e.User, e.User != "", e.Password != "", hasTotp)
}

// notificationCopy is a button of the notification. It copies from the entry that is selected now.
func (a *App) notificationCopy(what string) {
	e := a.selected
	if e == nil || !a.hasVaults() {
		notifier.Toast("Select an entry in KeeWeb first")
		return
	}
	var text, name string
	secret := false
	switch what {
	case "user":
		text, name = e.User, "username"
	case "pass":
		text, name, secret = e.Password, "password", true
	case "totp":
		code, err := totpCode(e.otpSpec(), time.Now())
		if err == nil {
			text = code
		}
		name, secret = "one-time code", true
	}
	if text == "" {
		notifier.Toast("This entry has no " + name)
		return
	}
	a.setClipboard(text, secret)
	notifier.Toast("Copied " + name)
}
