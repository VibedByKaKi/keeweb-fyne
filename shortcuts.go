package main

import (
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// shortcutKey identifies a keyboard shortcut in the table of the app.
type shortcutKey struct {
	name fyne.KeyName
	mod  fyne.KeyModifier
}

// shortcutHook receives the custom shortcuts that a focused entry would otherwise swallow, because Fyne hands a
// shortcut to the focused widget only and never to the window.
var shortcutHook func(*desktop.CustomShortcut) bool

// isWeb reports the browser build. A browser keeps Ctrl+L, Ctrl+N and a few other combinations for itself, so the
// web build uses Alt for those, the same as KeeWeb does in a browser.
func isWeb() bool { return runtime.GOOS == "js" }

// The shortcuts of KeeWeb, see Settings, Shortcuts.
func (a *App) installShortcuts() {
	a.shortcuts = map[shortcutKey]func(){}
	cmd := fyne.KeyModifierShortcutDefault
	alt := fyne.KeyModifierAlt
	if isWeb() {
		// The browser driver names a letter key only when Ctrl is held, so scripts/patch-web.py sends Alt+letter as Ctrl+Alt+letter.
		alt |= fyne.KeyModifierControl
	}
	c := a.win.Canvas()
	add := func(name fyne.KeyName, mod fyne.KeyModifier, fn func()) {
		a.shortcuts[shortcutKey{name, mod}] = fn
		c.AddShortcut(&desktop.CustomShortcut{KeyName: name, Modifier: mod}, func(fyne.Shortcut) { fn() })
	}
	ready := func() bool { return a.hasVaults() && a.panel == "" && a.main.Visible() }

	add(fyne.KeyS, cmd, func() {
		// Leaving a field commits what was typed in it, then the file is saved.
		c.Unfocus()
		if v := a.activeVault(); v != nil {
			a.save(v, false)
		}
	})
	add(fyne.KeyF, cmd, func() {
		if ready() {
			c.Focus(a.list.search)
		}
	})
	add(fyne.KeyG, cmd, func() { a.showGenerator(nil) })
	add(fyne.KeyComma, cmd, a.toggleSettings)
	add(fyne.KeyO, cmd, func() {
		if a.panel == "" {
			a.openFromAnywhere()
			a.openScreen.pickFile()
		}
	})
	add(fyne.KeyL, alt, a.lock)
	add(fyne.KeyD, cmd, func() {
		if ready() {
			a.setFilter(Filter{Kind: filterTrash})
		}
	})
	// KeeWeb moves up and down the menu with Ctrl+Alt+Arrow.
	add(fyne.KeyDown, cmd|fyne.KeyModifierAlt, func() { a.menu.step(1) })
	add(fyne.KeyUp, cmd|fyne.KeyModifierAlt, func() { a.menu.step(-1) })
	add(fyne.KeyN, alt, func() { a.list.newEntry() })
	add(fyne.KeyA, alt, func() {
		if ready() {
			a.setFilter(Filter{Kind: filterAll})
		}
	})
	add(fyne.KeyC, alt, func() {
		if ready() {
			a.setFilter(Filter{Kind: filterColor, Color: "*"})
		}
	})
	add(fyne.KeyD, alt, func() {
		if ready() {
			a.setFilter(Filter{Kind: filterTrash})
		}
	})
	add(fyne.Key2, alt, func() { a.copyOTP() })
	add(fyne.KeyB, cmd, func() {
		if a.selected != nil {
			a.copyText(a.selected.User, "User")
		}
	})
	add(fyne.KeyU, cmd, func() {
		if a.selected != nil {
			a.copyText(a.selected.URL, "Website")
		}
	})
	if !isWeb() {
		add(fyne.KeyL, cmd, a.lock)
		add(fyne.KeyN, cmd, func() { a.list.newEntry() })
	}
	// Ctrl+A shows all items when no field has the focus, and Ctrl+C copies the password.
	c.AddShortcut(&fyne.ShortcutSelectAll{}, func(fyne.Shortcut) {
		if ready() {
			a.setFilter(Filter{Kind: filterAll})
		}
	})
	c.AddShortcut(&fyne.ShortcutCopy{}, func(fyne.Shortcut) {
		if ready() && a.selected != nil {
			a.copyText(a.selected.Password, "Password")
		}
	})
	// With no field focused, the arrow keys move through the list, Escape clears the search and typing starts one.
	c.SetOnTypedKey(func(k *fyne.KeyEvent) {
		if !ready() {
			return
		}
		switch k.Name {
		case fyne.KeyDown:
			a.list.step(1)
		case fyne.KeyUp:
			a.list.step(-1)
		case fyne.KeyEscape:
			if a.query != "" {
				a.list.search.SetText("")
			}
		}
	})
	c.SetOnTypedRune(func(r rune) {
		if !ready() || a.list.search.Hidden {
			return
		}
		a.list.search.SetText(string(r))
		a.list.search.CursorColumn = 1
		c.Focus(a.list.search)
	})
	shortcutHook = func(s *desktop.CustomShortcut) bool {
		fn, ok := a.shortcuts[shortcutKey{s.KeyName, s.Modifier}]
		if ok {
			fn()
		}
		return ok
	}
}

func (a *App) copyOTP() {
	if a.selected == nil {
		return
	}
	for _, f := range a.selected.Custom {
		if f.Key == "otp" || f.Key == "TOTP Seed" {
			if code, err := totpCode(f.Value, time.Now()); err == nil {
				a.copyText(code, "One-time code")
			}
			return
		}
	}
}
