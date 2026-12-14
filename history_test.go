package main

import (
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
)

// The first change of an entry puts its previous state in the history, and the file keeps it.
func TestHistoryKeepsThePreviousState(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	e := v.AllEntries()[0]
	before, oldTitle, oldPass := e.History, e.Title, e.Password
	e.pushHistory()
	e.Title, e.Password = "Changed", "new password"
	e.pushHistory() // the second change before a save adds nothing
	if e.History != before+1 {
		t.Fatalf("history has %d states, want %d", e.History, before+1)
	}
	data, err := v.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := OpenVault("Demo", "", data, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	var back *Entry
	for _, x := range again.AllEntries() {
		if x.ID() == e.ID() {
			back = x
		}
	}
	if back == nil || back.History != before+1 || back.Title != "Changed" {
		t.Fatalf("reopened entry is %+v", back)
	}
	newest := back.states()[0]
	if newest.GetTitle() != oldTitle || newest.GetPassword() != oldPass {
		t.Errorf("newest state is %q / %q, want %q / %q", newest.GetTitle(), newest.GetPassword(), oldTitle, oldPass)
	}
	back.revertTo(newest)
	if back.Title != oldTitle || back.Password != oldPass || back.History != before+2 {
		t.Errorf("after the revert: %q, %q, %d states", back.Title, back.Password, back.History)
	}
	n := back.History
	back.deleteState(back.states()[0])
	if back.History != n-1 {
		t.Errorf("deleting a state leaves %d, want %d", back.History, n-1)
	}
}

func TestHistoryLimit(t *testing.T) {
	v := NewVault("Test")
	e := v.AddEntry(v.Root, "")
	e.Title = "one"
	v.saved()
	v.db.Content.Meta.HistoryMaxItems = 2
	for i := 0; i < 5; i++ {
		e.Title += "x"
		e.pushHistory()
		v.saved()
	}
	if e.History != 2 {
		t.Errorf("history has %d states, want 2", e.History)
	}
}

// The encryption settings of a file survive a save and a reopen.
func TestEncryptionSettingsRoundTrip(t *testing.T) {
	v, err := OpenDemo()
	if err != nil {
		t.Fatal(err)
	}
	reopen := func() *Vault {
		data, err := v.Encode()
		if err != nil {
			t.Fatal(err)
		}
		again, err := OpenVault("Demo", "", data, "demo", nil)
		if err != nil {
			t.Fatal(err)
		}
		return again
	}
	if !v.isV4() {
		v.SetRounds(1234)
		if got := reopen().Rounds(); got != 1234 {
			t.Fatalf("rounds %d, want 1234", got)
		}
		return
	}
	v.SetCipher(cipherChaCha)
	v.SetKdf(kdfArgon2)
	v.SetArgon2(3, 8, 2)
	v.SetArgon2(0, 8, 2) // ignored
	b := reopen()
	i, m, p := b.Argon2()
	if b.Cipher() != cipherChaCha || b.Kdf() != kdfArgon2 || i != 3 || m != 8 || p != 2 {
		t.Fatalf("got %s %s %d %d %d", b.Cipher(), b.Kdf(), i, m, p)
	}
	v.SetKdf(kdfArgon2id)
	v.SetArgon2(2, 8, 1)
	if b = reopen(); b.Kdf() != kdfArgon2id {
		t.Fatalf("kdf %s, want Argon2id", b.Kdf())
	}
	v.SetArgon2(2, maxKdfMegabyte+1, 1) // over the limit, ignored
	v.SetKdf(kdfAESName)
	v.SetKdf(kdfArgon2)
	if b = reopen(); b.db.Header.FileHeaders.KdfParameters.Version != argon2Version {
		t.Fatalf("Argon2 version %d after leaving AES", b.db.Header.FileHeaders.KdfParameters.Version)
	}
	v.SetCipher(cipherAES)
	v.SetKdf(kdfAESName)
	v.SetRounds(5000)
	b = reopen()
	if b.Cipher() != cipherAES || b.Kdf() != kdfAESName || b.Rounds() != 5000 {
		t.Fatalf("got %s %s %d", b.Cipher(), b.Kdf(), b.Rounds())
	}
}

// A file with an algorithm that the app does not know is shown as such and can be converted.
func TestUnknownCipherIsNotAES(t *testing.T) {
	v := NewVault("T")
	if !v.isV4() {
		t.Fatal("the new file is not KDBX4")
	}
	v.db.Header.FileHeaders.CipherID = gokeepasslib.CipherTwoFish
	if v.Cipher() != cipherTwofish {
		t.Fatalf("cipher %s, want %s", v.Cipher(), cipherTwofish)
	}
	v.db.Header.FileHeaders.CipherID = []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	if v.Cipher() != cipherOther {
		t.Fatalf("cipher %s, want %s", v.Cipher(), cipherOther)
	}
	v.SetCipher(cipherOther) // nothing to pick
	if v.Cipher() != cipherOther {
		t.Fatal("picking Other changed the file")
	}
	v.SetCipher(cipherAES)
	if v.Cipher() != cipherAES {
		t.Fatalf("cipher %s after converting", v.Cipher())
	}
}

// Only the encryption settings the user changed carry over to the next new file, as the rest stay at the defaults.
func TestNewFilesKeepTheEncryptionSettingsThatWereChanged(t *testing.T) {
	a := newTestApp(t, 1280, 800)
	base := NewVault("D")
	di, dm, dp := base.Argon2()
	v := NewVault("A")
	v.SetCipher(cipherChaCha)
	a.rememberKdf(v, "Cipher")
	v.SetArgon2(di+3, dm, dp)
	a.rememberKdf(v, "Iterations")
	w := NewVault("B")
	a.newFileKdf(w)
	i, m, p := w.Argon2()
	if w.Cipher() != cipherChaCha || i != di+3 || m != dm || p != dp || w.Kdf() != base.Kdf() {
		t.Fatalf("new file has %s %s %d %d %d", w.Cipher(), w.Kdf(), i, m, p)
	}
	v.SetKdf(kdfAESName)
	v.SetRounds(777)
	a.rememberKdf(v, "Kdf")
	a.rememberKdf(v, "Rounds")
	x := NewVault("C")
	a.newFileKdf(x)
	if x.Cipher() != cipherChaCha || x.Kdf() != kdfAESName || x.Rounds() != 777 {
		t.Fatalf("new file has %s %s %d", x.Cipher(), x.Kdf(), x.Rounds())
	}
}
