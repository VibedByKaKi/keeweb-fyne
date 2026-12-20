package main

import (
	"testing"
	"time"
)

type fakeNotes struct {
	shown            []string
	cleared          int
	toasts           []string
	user, pass, totp bool
}

func (f *fakeNotes) Show(title, user string, u, p, o bool) {
	f.shown = append(f.shown, title)
	f.user, f.pass, f.totp = u, p, o
}
func (f *fakeNotes) Clear()           { f.cleared++ }
func (f *fakeNotes) Toast(msg string) { f.toasts = append(f.toasts, msg) }

// Selecting an entry shows the notification, its buttons copy from the entry, and locking removes it.
func TestNotificationOfTheSelectedEntry(t *testing.T) {
	f := &fakeNotes{}
	notifier = f
	t.Cleanup(func() { notifier = nil })
	a := newTestApp(t, 1280, 800)
	a.openScreen.openDemo()
	var e *Entry
	for _, x := range a.vaults[0].AllEntries() {
		if x.User != "" && x.Password != "" {
			e = x
			break
		}
	}
	if e == nil {
		t.Fatal("no entry with a user and a password")
	}
	a.selectEntry(e)
	if len(f.shown) == 0 || !f.user || !f.pass {
		t.Fatalf("shown %v user %v pass %v", f.shown, f.user, f.pass)
	}
	n := len(f.shown)
	a.selectEntry(e)
	if len(f.shown) != n {
		t.Fatal("the same entry posted the notification again")
	}
	a.notificationCopy("pass")
	if got := a.fa.Clipboard().Content(); got != e.Password {
		t.Fatalf("clipboard %q", got)
	}
	a.notificationCopy("user")
	if got := a.fa.Clipboard().Content(); got != e.User {
		t.Fatalf("clipboard %q", got)
	}
	if len(f.toasts) != 2 || f.cleared != 0 {
		t.Fatalf("toasts %v cleared %d", f.toasts, f.cleared)
	}
	e.Custom = append(e.Custom, Field{Key: "otp", Value: "JBSWY3DPEHPK3PXP"})
	a.selected, a.noted = nil, ""
	a.selectEntry(e)
	if !f.totp {
		t.Fatal("no one-time code button")
	}
	a.notificationCopy("totp")
	want, _ := totpCode("JBSWY3DPEHPK3PXP", time.Now())
	if got := a.fa.Clipboard().Content(); got != want {
		t.Fatalf("clipboard %q, want %q", got, want)
	}
	a.closeAll()
	if f.cleared == 0 {
		t.Fatal("the notification stayed after the files were closed")
	}
}

func TestOtpClockCounts(t *testing.T) {
	spec := "JBSWY3DPEHPK3PXP"
	if got := totpPeriod(spec); got != 30 {
		t.Fatalf("period %d", got)
	}
	if got := totpPeriod("otpauth://totp/x?secret=ABC&period=60"); got != 60 {
		t.Fatalf("period %d", got)
	}
	left := totpLeft(spec, time.Unix(1000, 0))
	if left != 20*time.Second {
		t.Fatalf("left %v", left)
	}
}
