package main

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestAutoLockWhenIdle(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	win.Resize(fyne.NewSize(1280, 800))
	a.openScreen.openDemo()
	if !a.hasVaults() {
		t.Fatal("the demo did not open")
	}

	fa.Preferences().SetInt("idleMinutes", 5)
	a.lastAction.Store(time.Now().Add(-4 * time.Minute).UnixNano())
	a.checkIdle()
	if !a.hasVaults() {
		t.Fatal("locked after 4 of 5 minutes")
	}
	markActive()
	a.lastAction.Store(time.Now().Add(-6 * time.Minute).UnixNano())
	fa.Preferences().SetInt("idleMinutes", 0)
	a.checkIdle()
	if !a.hasVaults() {
		t.Fatal("locked with auto lock off")
	}
	fa.Preferences().SetInt("idleMinutes", 5)
	a.checkIdle()
	if a.hasVaults() {
		t.Fatal("did not lock after 6 of 5 minutes")
	}
}

func TestLockOnPasswordCopy(t *testing.T) {
	fa := test.NewApp()
	defer fa.Quit()
	win := fa.NewWindow("KeeWeb")
	a := newApp(fa, win)
	win.SetPadded(false)
	win.SetContent(a.build())
	a.openScreen.openDemo()
	fa.Preferences().SetBool("lockOnCopy", true)
	a.copyText("secret", "Password")
	deadline := time.Now().Add(3 * time.Second)
	for a.hasVaults() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if a.hasVaults() {
		t.Fatal("the app did not lock after copying the password")
	}
	// The lock goes on drawing the screens after the files are gone, and must end before the app does.
	time.Sleep(500 * time.Millisecond)
}
