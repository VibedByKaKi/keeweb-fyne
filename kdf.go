package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/tobischo/gokeepasslib/v3"
)

// The encryption settings of a file, like the Encryption section of the file page in KeeWeb. KDBX 3 files have one
// algorithm and one key derivation, so only the rounds can change there.

const (
	cipherAES      = "AES-256"
	cipherChaCha   = "ChaCha20"
	cipherTwofish  = "Twofish"
	cipherOther    = "Other"
	kdfArgon2      = "Argon2d"
	kdfArgon2id    = "Argon2id"
	kdfAESName     = "AES"
	megabyte       = 1024 * 1024
	maxKdfMegabyte = 4095
	argon2Version  = 0x13
)

// formatLabel names the format of the file, such as "KDBX4".
func (v *Vault) formatLabel() string {
	if v.db.Header.IsKdbx4() {
		return "KDBX4"
	}
	return "KDBX3"
}

// isV4 tells whether the file can pick its algorithm and key derivation.
func (v *Vault) isV4() bool { return v.db.Header.IsKdbx4() }

// Cipher is the name of the encryption algorithm of the file.
func (v *Vault) Cipher() string {
	id := v.db.Header.FileHeaders.CipherID
	switch {
	case bytes.Equal(id, gokeepasslib.CipherChaCha20):
		return cipherChaCha
	case bytes.Equal(id, gokeepasslib.CipherAES):
		return cipherAES
	case bytes.Equal(id, gokeepasslib.CipherTwoFish):
		return cipherTwofish
	}
	return cipherOther
}

// SetCipher picks the algorithm of a KDBX 4 file. The initial vector length depends on it, so a new one is made.
func (v *Vault) SetCipher(name string) {
	if !v.isV4() || name == v.Cipher() || name == cipherOther || name == cipherTwofish {
		return
	}
	fh := v.db.Header.FileHeaders
	size := 16
	fh.CipherID = gokeepasslib.CipherAES
	if name == cipherChaCha {
		size = 12
		fh.CipherID = gokeepasslib.CipherChaCha20
	}
	fh.EncryptionIV = make([]byte, size)
	rand.Read(fh.EncryptionIV)
	v.setModified()
}

// Kdf is the name of the key derivation function of the file.
func (v *Vault) Kdf() string {
	if !v.isV4() {
		return kdfAESName
	}
	switch id := v.db.Header.FileHeaders.KdfParameters.UUID; {
	case bytes.Equal(id, gokeepasslib.KdfArgon2):
		return kdfArgon2
	case bytes.Equal(id, gokeepasslib.KdfArgon2id):
		return kdfArgon2id
	}
	return kdfAESName
}

// SetKdf picks the key derivation function of a KDBX 4 file and gives its parameters their defaults.
func (v *Vault) SetKdf(name string) {
	if !v.isV4() || name == v.Kdf() {
		return
	}
	k := v.db.Header.FileHeaders.KdfParameters
	switch {
	case name == kdfAESName:
		k.UUID = gokeepasslib.KdfAES4
		k.Iterations, k.Memory, k.Parallelism, k.Version = 0, 0, 0, 0
		k.Rounds = 100000
	case v.argon():
		// Argon2d and Argon2id share their parameters, so only the function changes.
		k.UUID = gokeepasslib.KdfArgon2
		if name == kdfArgon2id {
			k.UUID = gokeepasslib.KdfArgon2id
		}
	default:
		k.UUID = gokeepasslib.KdfArgon2
		if name == kdfArgon2id {
			k.UUID = gokeepasslib.KdfArgon2id
		}
		k.Rounds = 0
		k.Iterations, k.Memory, k.Parallelism, k.Version = 2, 64*megabyte, 2, argon2Version
	}
	rand.Read(k.Salt[:])
	v.setModified()
}

// argon tells whether the file derives its key with Argon2.
func (v *Vault) argon() bool { return v.Kdf() == kdfArgon2 || v.Kdf() == kdfArgon2id }

// Rounds are the transform rounds of the AES key derivation.
func (v *Vault) Rounds() int {
	if v.isV4() {
		return int(v.db.Header.FileHeaders.KdfParameters.Rounds)
	}
	return int(v.db.Header.FileHeaders.TransformRounds)
}

// SetRounds changes the transform rounds. A value under 1 is ignored.
func (v *Vault) SetRounds(n int) {
	if n < 1 || n == v.Rounds() {
		return
	}
	if v.isV4() {
		v.db.Header.FileHeaders.KdfParameters.Rounds = uint64(n)
	} else {
		v.db.Header.FileHeaders.TransformRounds = uint64(n)
	}
	v.setModified()
}

// Argon2 returns the iterations, the memory in megabytes and the parallelism.
func (v *Vault) Argon2() (iterations, memory, parallelism int) {
	k := v.db.Header.FileHeaders.KdfParameters
	return int(k.Iterations), int(k.Memory / megabyte), int(k.Parallelism)
}

// SetArgon2 changes the Argon2 parameters. A value under 1, or a memory over the limit, is ignored. A memory of 0 is
// accepted only when the file already has less than 1 MB.
func (v *Vault) SetArgon2(iterations, memory, parallelism int) {
	if !v.argon() || iterations < 1 || memory < 0 || memory > maxKdfMegabyte || parallelism < 1 || parallelism > 255 {
		return
	}
	i, m, p := v.Argon2()
	if i == iterations && m == memory && p == parallelism || memory < 1 && m != memory {
		return
	}
	k := v.db.Header.FileHeaders.KdfParameters
	k.Iterations, k.Parallelism = uint64(iterations), uint32(parallelism)
	// The memory keeps its exact size unless the field changed.
	if m != memory {
		k.Memory = uint64(memory) * megabyte
	}
	v.setModified()
}

// encryption builds the encryption fields of the file page.
func (s *settingsView) encryption(v *Vault) fyne.CanvasObject {
	a := s.a
	bold := func(t string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(t, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	number := func(field string, n int, set func(int)) *blurEntry {
		e := newBlurEntry()
		e.SetText(strconv.Itoa(n))
		e.OnChanged = func(t string) {
			if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
				set(n)
				a.rememberKdf(v, field)
				a.foot.refresh()
			}
		}
		a.blurOnEnter(e)
		return e
	}
	box := container.NewVBox(bold("File format:"), widget.NewLabel(v.formatLabel()))
	if !v.isV4() {
		box.Add(bold("Encryption algorithm:"))
		box.Add(widget.NewLabel(v.Cipher()))
		box.Add(bold("Key transform rounds:"))
		box.Add(a.sixty(number("Rounds", v.Rounds(), v.SetRounds)))
		return box
	}
	ciphers := []string{cipherAES, cipherChaCha}
	if current := v.Cipher(); current != cipherAES && current != cipherChaCha {
		ciphers = append(ciphers, current)
	}
	cipher := widget.NewSelect(ciphers, nil)
	cipher.Selected = v.Cipher()
	cipher.OnChanged = func(c string) {
		v.SetCipher(c)
		cipher.Selected = v.Cipher()
		a.rememberKdf(v, "Cipher")
		a.foot.refresh()
	}

	rounds := container.NewVBox(bold("Key transform rounds:"), a.sixty(number("Rounds", v.Rounds(), v.SetRounds)))
	i, m, p := v.Argon2()
	argon := container.NewVBox(
		bold("Iterations:"), a.sixty(number("Iterations", i, func(n int) { _, m, p := v.Argon2(); v.SetArgon2(n, m, p) })),
		bold("Memory, MB:"), a.sixty(number("MemoryMB", m, func(n int) { i, _, p := v.Argon2(); v.SetArgon2(i, n, p) })),
		bold("Parallelism:"), a.sixty(number("Parallelism", p, func(n int) { i, m, _ := v.Argon2(); v.SetArgon2(i, m, n) })))
	show := func() {
		setVisible(argon, v.argon())
		setVisible(rounds, v.Kdf() == kdfAESName)
	}
	kdf := widget.NewSelect([]string{kdfArgon2, kdfArgon2id, kdfAESName}, nil)
	kdf.Selected = v.Kdf()
	kdf.OnChanged = func(c string) {
		v.SetKdf(c)
		a.rememberKdf(v, "Kdf")
		a.foot.refresh()
		s.refresh()
	}
	show()
	box.Add(bold("Encryption algorithm:"))
	box.Add(a.sixty(cipher))
	box.Add(bold("Key derivation function:"))
	box.Add(a.sixty(kdf))
	box.Add(argon)
	box.Add(rounds)
	return box
}

// kdfSettings are the encryption settings of a file.
type kdfSettings struct {
	Cipher      string
	Kdf         string
	Rounds      int
	Iterations  int
	MemoryMB    int
	Parallelism int
}

// kdfChoices are the encryption settings that the user changed by hand. New files start from the defaults of the
// official KeeWeb, with only these replaced.
type kdfChoices struct {
	Cipher      *string `json:",omitempty"`
	Kdf         *string `json:",omitempty"`
	Rounds      *int    `json:",omitempty"`
	Iterations  *int    `json:",omitempty"`
	MemoryMB    *int    `json:",omitempty"`
	Parallelism *int    `json:",omitempty"`
}

const newFileKdfPref = "newFileKdf"

// kdfSettings reads the encryption settings of a KDBX 4 file.
func (v *Vault) kdfSettings() kdfSettings {
	i, m, p := v.Argon2()
	return kdfSettings{Cipher: v.Cipher(), Kdf: v.Kdf(), Rounds: v.Rounds(), Iterations: i, MemoryMB: m, Parallelism: p}
}

// applyKdf gives a KDBX 4 file the settings the user chose. A file that is not KDBX 4, and a value that the file
// refuses, stay as they are.
func (v *Vault) applyKdf(k kdfChoices) {
	if !v.isV4() {
		return
	}
	modified := v.Modified
	if k.Cipher != nil {
		v.SetCipher(*k.Cipher)
	}
	if k.Kdf != nil {
		v.SetKdf(*k.Kdf)
	}
	if v.argon() {
		i, m, p := v.Argon2()
		for _, c := range []struct {
			set *int
			to  *int
		}{{k.Iterations, &i}, {k.MemoryMB, &m}, {k.Parallelism, &p}} {
			if c.set != nil {
				*c.to = *c.set
			}
		}
		v.SetArgon2(i, m, p)
	} else if k.Rounds != nil {
		v.SetRounds(*k.Rounds)
	}
	v.Modified = modified
}

// rememberKdf keeps one encryption setting that the user changed on a file, for the files that are created next. The
// settings that were not touched stay at their defaults.
func (a *App) rememberKdf(v *Vault, field string) {
	if !v.isV4() {
		return
	}
	var k kdfChoices
	_ = json.Unmarshal([]byte(a.fa.Preferences().String(newFileKdfPref)), &k)
	cur := v.kdfSettings()
	switch field {
	case "Cipher":
		k.Cipher = &cur.Cipher
	case "Kdf":
		k.Kdf = &cur.Kdf
		// The parameters of the old function mean nothing to the new one.
		k.Rounds, k.Iterations, k.MemoryMB, k.Parallelism = nil, nil, nil, nil
	case "Rounds":
		k.Rounds = &cur.Rounds
	case "Iterations":
		k.Iterations = &cur.Iterations
	case "MemoryMB":
		k.MemoryMB = &cur.MemoryMB
	case "Parallelism":
		k.Parallelism = &cur.Parallelism
	}
	if b, err := json.Marshal(k); err == nil {
		a.fa.Preferences().SetString(newFileKdfPref, string(b))
	}
}

// newFileKdf gives a new file the settings that were remembered.
func (a *App) newFileKdf(v *Vault) {
	var k kdfChoices
	if json.Unmarshal([]byte(a.fa.Preferences().String(newFileKdfPref)), &k) == nil {
		v.applyKdf(k)
	}
}

// encryption builds the encryption fields of the file page.
func (s *settingsView) encryption(v *Vault) fyne.CanvasObject {
	a := s.a
	bold := func(t string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(t, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	number := func(field string, n int, set func(int)) *blurEntry {
		e := newBlurEntry()
		e.SetText(strconv.Itoa(n))
		e.OnChanged = func(t string) {
			if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
				set(n)
				a.rememberKdf(v, field)
				a.foot.refresh()
			}
		}
		a.blurOnEnter(e)
		return e
	}
	box := container.NewVBox(bold("File format:"), widget.NewLabel(v.formatLabel()))
	if !v.isV4() {
		box.Add(bold("Encryption algorithm:"))
		box.Add(widget.NewLabel(v.Cipher()))
		box.Add(bold("Key transform rounds:"))
		box.Add(a.sixty(number("Rounds", v.Rounds(), v.SetRounds)))
		return box
	}
	ciphers := []string{cipherAES, cipherChaCha}
	if current := v.Cipher(); current != cipherAES && current != cipherChaCha {
		ciphers = append(ciphers, current)
	}
	cipher := widget.NewSelect(ciphers, nil)
	cipher.Selected = v.Cipher()
	cipher.OnChanged = func(c string) {
		v.SetCipher(c)
		cipher.Selected = v.Cipher()
		a.rememberKdf(v, "Cipher")
		a.foot.refresh()
	}

	rounds := container.NewVBox(bold("Key transform rounds:"), a.sixty(number("Rounds", v.Rounds(), v.SetRounds)))
	i, m, p := v.Argon2()
	argon := container.NewVBox(
		bold("Iterations:"), a.sixty(number("Iterations", i, func(n int) { _, m, p := v.Argon2(); v.SetArgon2(n, m, p) })),
		bold("Memory, MB:"), a.sixty(number("MemoryMB", m, func(n int) { i, _, p := v.Argon2(); v.SetArgon2(i, n, p) })),
		bold("Parallelism:"), a.sixty(number("Parallelism", p, func(n int) { i, m, _ := v.Argon2(); v.SetArgon2(i, m, n) })))
	show := func() {
		setVisible(argon, v.argon())
		setVisible(rounds, v.Kdf() == kdfAESName)
	}
	kdf := widget.NewSelect([]string{kdfArgon2, kdfArgon2id, kdfAESName}, nil)
	kdf.Selected = v.Kdf()
	kdf.OnChanged = func(c string) {
		v.SetKdf(c)
		a.rememberKdf(v, "Kdf")
		a.foot.refresh()
		s.refresh()
	}
	show()
	box.Add(bold("Encryption algorithm:"))
	box.Add(a.sixty(cipher))
	box.Add(bold("Key derivation function:"))
	box.Add(a.sixty(kdf))
	box.Add(argon)
	box.Add(rounds)
	return box
}

// kdfSettings are the encryption settings of a file that new files start with.
type kdfSettings struct {
	Cipher      string
	Kdf         string
	Rounds      int
	Iterations  int
	MemoryMB    int
	Parallelism int
}

const newFileKdfPref = "newFileKdf"

// kdfSettings reads the encryption settings of a KDBX 4 file.
func (v *Vault) kdfSettings() kdfSettings {
	i, m, p := v.Argon2()
	return kdfSettings{Cipher: v.Cipher(), Kdf: v.Kdf(), Rounds: v.Rounds(), Iterations: i, MemoryMB: m, Parallelism: p}
}

// applyKdf gives a KDBX 4 file the encryption settings. A file that is not KDBX 4, and a value that the file refuses,
// stay as they are.
func (v *Vault) applyKdf(k kdfSettings) {
	if !v.isV4() {
		return
	}
	modified := v.Modified
	v.SetCipher(k.Cipher)
	v.SetKdf(k.Kdf)
	if v.argon() {
		v.SetArgon2(k.Iterations, k.MemoryMB, k.Parallelism)
	} else {
		v.SetRounds(k.Rounds)
	}
	v.Modified = modified
}

// rememberKdf keeps the encryption settings of a file for the files that are created next, because KeeWeb users pick
// them once and expect them to stay.
func (a *App) rememberKdf(v *Vault) {
	if !v.isV4() {
		return
	}
	if b, err := json.Marshal(v.kdfSettings()); err == nil {
		a.fa.Preferences().SetString(newFileKdfPref, string(b))
	}
}

// newFileKdf gives a new file the settings that were remembered.
func (a *App) newFileKdf(v *Vault) {
	var k kdfSettings
	if json.Unmarshal([]byte(a.fa.Preferences().String(newFileKdfPref)), &k) == nil && k.Cipher != "" {
		v.applyKdf(k)
	}
}
