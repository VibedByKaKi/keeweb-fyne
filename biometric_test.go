package main

import (
	"errors"
	"testing"
)

// fakeBio is a sensor that always sees the right finger, and keeps its keys in a map.
type fakeBio struct {
	keys   map[string]bool
	reject error
	// cancelOpen makes Open answer like a person who walks away from the prompt.
	cancelOpen bool
}

func (f *fakeBio) Available() bool { return true }
func (f *fakeBio) Seal(alias string, secret []byte, done func([]byte, error)) {
	if f.reject != nil {
		done(nil, f.reject)
		return
	}
	f.keys[alias] = true
	done(append([]byte("x"), secret...), nil)
}
func (f *fakeBio) Open(alias string, blob []byte, done func([]byte, error)) {
	if f.cancelOpen {
		done(nil, errBioCancelled)
		return
	}
	if !f.keys[alias] {
		done(nil, errBioChanged)
		return
	}
	done(blob[1:], nil)
}
func (f *fakeBio) Delete(alias string) { delete(f.keys, alias) }

func withFakeBio(t *testing.T) *fakeBio {
	f := &fakeBio{keys: map[string]bool{}}
	biometric = f
	t.Cleanup(func() { biometric = nil })
	return f
}

func TestFingerprintKeepsAndReturnsThePassword(t *testing.T) {
	f := withFakeBio(t)
	a := newTestApp(t, 1280, 800)
	var enabled error = errors.New("not called")
	a.enableBio("Work", "pa€s", []byte("key"), "k.key", nil, func(err error) { enabled = err })
	if enabled != nil || !a.bioEnabled("Work") || len(f.keys) != 1 {
		t.Fatalf("enable: %v, enabled %v, keys %d", enabled, a.bioEnabled("Work"), len(f.keys))
	}
	var got bioSecret
	a.unlockBio("Work", func(s bioSecret, err error) {
		if err != nil {
			t.Fatal(err)
		}
		got = s
	})
	if got.Password != "pa€s" || string(got.Key) != "key" || got.KeyName != "k.key" {
		t.Fatalf("got %+v", got)
	}
	// Turning it on again replaces the old key, and renaming the file keeps it.
	a.enableBio("Work", "new", nil, "", nil, func(error) {})
	if len(f.keys) != 1 {
		t.Fatalf("%d keys after enabling twice", len(f.keys))
	}
	a.renameStored("Work", "Job")
	if a.bioEnabled("Work") || !a.bioEnabled("Job") {
		t.Fatal("the fingerprint did not follow the new name")
	}
	a.disableBio("Job")
	if a.bioEnabled("Job") || len(f.keys) != 0 {
		t.Fatal("disabling left the key behind")
	}
}

func TestFingerprintRefusedAndChanged(t *testing.T) {
	f := withFakeBio(t)
	a := newTestApp(t, 1280, 800)
	f.reject = errBioCancelled
	var err error
	a.enableBio("Work", "pw", nil, "", nil, func(e error) { err = e })
	if !errors.Is(err, errBioCancelled) || a.bioEnabled("Work") || len(f.keys) != 0 {
		t.Fatal("a refused fingerprint left a key")
	}
	f.reject = nil
	a.enableBio("Work", "pw", nil, "", nil, func(error) {})
	// The device forgets its keys when the fingerprints change.
	f.keys = map[string]bool{}
	a.unlockBio("Work", func(_ bioSecret, e error) { err = e })
	if !errors.Is(err, errBioChanged) || a.bioEnabled("Work") {
		t.Fatalf("a changed fingerprint set did not turn the unlock off: %v", err)
	}
}

func TestOpenScreenOffersTheFingerprint(t *testing.T) {
	f := withFakeBio(t)
	a := newTestApp(t, 1280, 800)
	a.enableBio("Work", "pw", nil, "", nil, func(error) {})
	f.cancelOpen = true
	a.openScreen.setFile(&pendingFile{name: "Work.kdbx", data: []byte("not a database"), bio: "Work"})
	if !a.openScreen.bioRow.Visible() {
		t.Fatal("the fingerprint line is hidden for a file that has one")
	}
	a.openScreen.setFile(&pendingFile{name: "Other.kdbx", data: []byte("x"), bio: "Other"})
	if a.openScreen.bioRow.Visible() {
		t.Fatal("the fingerprint line shows for a file without one")
	}
	// A picked file that has the name of a file with a fingerprint is not that file.
	a.openScreen.setFile(&pendingFile{name: "Work.kdbx", data: []byte("x")})
	if a.openScreen.bioRow.Visible() {
		t.Fatal("the fingerprint line shows for a file without one")
	}
}

// An unlock that was asked for with an old password is not kept after the password changed.
func TestFingerprintDroppedWhenTheSecretIsOutOfDate(t *testing.T) {
	f := withFakeBio(t)
	a := newTestApp(t, 1280, 800)
	var err error
	a.enableBio("Work", "old", nil, "", func() bool { return false }, func(e error) { err = e })
	if !errors.Is(err, errBioCancelled) || a.bioEnabled("Work") || len(f.keys) != 0 {
		t.Fatalf("an out of date secret was kept: %v", err)
	}
}
