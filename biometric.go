package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"fyne.io/fyne/v2"
)

// Fingerprint unlock. A phone or a Mac with a fingerprint sensor can keep the master password of a file, and give it
// back after a fingerprint. The platform files set biometric, which stays nil where the system has no such lock.

// biometricAuth is the lock that a fingerprint opens.
type biometricAuth interface {
	// Available tells whether the device has a sensor with an enrolled fingerprint.
	Available() bool
	// Seal encrypts the secret with a key that only a fingerprint can use, and hands back what to keep.
	Seal(alias string, secret []byte, done func(blob []byte, err error))
	// Open decrypts what Seal made, after a fingerprint.
	Open(alias string, blob []byte, done func(secret []byte, err error))
	// Delete drops the key of an alias.
	Delete(alias string)
}

var biometric biometricAuth

var (
	errBioCancelled = errors.New("fingerprint cancelled")
	// errBioChanged means that the fingerprints of the device changed, so the key is gone.
	errBioChanged = errors.New("the fingerprints of this device changed")
)

// bioSecret is what the lock keeps for a file.
type bioSecret struct {
	Password string
	Key      []byte `json:",omitempty"`
	KeyName  string `json:",omitempty"`
}

func (a *App) bioAvailable() bool { return biometric != nil && biometric.Available() }

func bioPref(name string) string { return "bio:" + name }

// bioAlias is the name of the key of a file, or "" when the file does not unlock with a fingerprint.
func (a *App) bioAlias(name string) string { return a.fa.Preferences().String(bioPref(name)) }

func (a *App) bioEnabled(name string) bool { return a.bioAvailable() && a.bioAlias(name) != "" }

// enableBio keeps the password and key file of a file behind the fingerprint. The fingerprint is asked once now.
//
// valid is asked when the fingerprint was given: the file may have changed its name, password or key file, or the user
// may have turned the switch off, while the prompt was up. A secret that is out of date is not kept.
func (a *App) enableBio(name, password string, key []byte, keyName string, valid func() bool, done func(error)) {
	raw, err := json.Marshal(bioSecret{Password: password, Key: key, KeyName: keyName})
	if err != nil {
		done(err)
		return
	}
	buf := make([]byte, 8)
	rand.Read(buf)
	alias := "kw-" + hex.EncodeToString(buf)
	biometric.Seal(alias, raw, func(blob []byte, err error) {
		fyne.Do(func() {
			if err == nil && valid != nil && !valid() {
				err = errBioCancelled
			}
			if err != nil {
				biometric.Delete(alias)
				done(err)
				return
			}
			a.disableBio(name)
			p := a.fa.Preferences()
			p.SetString("biodata:"+alias, base64.StdEncoding.EncodeToString(blob))
			p.SetString(bioPref(name), alias)
			done(nil)
		})
	})
}

// disableBio forgets what a file keeps behind the fingerprint.
func (a *App) disableBio(name string) {
	alias := a.bioAlias(name)
	if alias == "" {
		return
	}
	if biometric != nil {
		biometric.Delete(alias)
	}
	p := a.fa.Preferences()
	p.RemoveValue("biodata:" + alias)
	p.RemoveValue(bioPref(name))
}

// unlockBio asks for the fingerprint and returns the password and key file of a file.
func (a *App) unlockBio(name string, done func(s bioSecret, err error)) {
	alias := a.bioAlias(name)
	blob, err := base64.StdEncoding.DecodeString(a.fa.Preferences().String("biodata:" + alias))
	if biometric == nil || alias == "" || err != nil || len(blob) == 0 {
		// What was kept is gone or damaged, so the unlock is turned off instead of offered again and again.
		a.disableBio(name)
		done(bioSecret{}, errBioChanged)
		return
	}
	biometric.Open(alias, blob, func(raw []byte, err error) {
		fyne.Do(func() {
			var s bioSecret
			if err == nil {
				err = json.Unmarshal(raw, &s)
			}
			if errors.Is(err, errBioChanged) {
				a.disableBio(name)
			}
			done(s, err)
		})
	})
}
