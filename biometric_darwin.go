//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework LocalAuthentication -framework Security

#include <stdlib.h>

int bioAvailableM(void);
void bioAuthM(const char *reason, long long id);
int bioKeyPut(const char *account, const void *key, int n);
int bioKeyGet(const char *account, void *out, int cap);
void bioKeyDel(const char *account);
*/
import "C"

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"sync"
	"unsafe"
)

// Touch ID on a Mac. The fingerprint is asked through LocalAuthentication, and the key that seals the secret waits in
// the keychain until the fingerprint was given. This is a weaker lock than on Android: the keychain item itself does
// not need a fingerprint, because that needs a signed app with a keychain entitlement, so a program that the user lets
// read the item can open the secret. The keychain does not tie the key to the set of fingerprints either, so a new
// fingerprint does not turn the unlock off.

type macBio struct{}

func init() { biometric = macBio{} }

var (
	macMu      sync.Mutex
	macNext    int64
	macPending = map[int64]func(error){}
)

func (macBio) Available() bool { return C.bioAvailableM() != 0 }

// ask shows the Touch ID prompt and answers with nil, errBioCancelled or an error.
func (macBio) ask(reason string, done func(error)) {
	macMu.Lock()
	macNext++
	id := macNext
	macPending[id] = done
	macMu.Unlock()
	r := C.CString(reason)
	defer C.free(unsafe.Pointer(r))
	C.bioAuthM(r, C.longlong(id))
}

//export goBioAuthDone
func goBioAuthDone(id C.longlong, code C.int, msg *C.char) {
	macMu.Lock()
	done := macPending[int64(id)]
	delete(macPending, int64(id))
	macMu.Unlock()
	if done == nil {
		return
	}
	switch code {
	case 0:
		done(nil)
	case -2, -3, -4, -9: // user cancel, fallback to the password, system cancel, app cancel
		done(errBioCancelled)
	default:
		text := "Touch ID failed"
		if msg != nil {
			text = C.GoString(msg)
		}
		done(errors.New(text))
	}
}

func (m macBio) Seal(alias string, secret []byte, done func([]byte, error)) {
	m.ask("unlock this file with your fingerprint", func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		key := make([]byte, 32)
		rand.Read(key)
		a := C.CString(alias)
		defer C.free(unsafe.Pointer(a))
		if rc := C.bioKeyPut(a, unsafe.Pointer(&key[0]), C.int(len(key))); rc != 0 {
			done(nil, errors.New("the keychain refused the key"))
			return
		}
		gcm, err := macGCM(key)
		if err != nil {
			done(nil, err)
			return
		}
		nonce := make([]byte, gcm.NonceSize())
		rand.Read(nonce)
		done(gcm.Seal(nonce, nonce, secret, nil), nil)
	})
}

func (m macBio) Open(alias string, blob []byte, done func([]byte, error)) {
	m.ask("unlock the file with your fingerprint", func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		a := C.CString(alias)
		defer C.free(unsafe.Pointer(a))
		key := make([]byte, 64)
		n := int(C.bioKeyGet(a, unsafe.Pointer(&key[0]), C.int(len(key))))
		if n == -1 {
			done(nil, errBioChanged)
			return
		}
		if n < 0 {
			done(nil, errors.New("the keychain did not give the key"))
			return
		}
		gcm, err := macGCM(key[:n])
		if err != nil || len(blob) < gcm.NonceSize() {
			done(nil, errBioChanged)
			return
		}
		out, err := gcm.Open(nil, blob[:gcm.NonceSize()], blob[gcm.NonceSize():], nil)
		if err != nil {
			done(nil, errBioChanged)
			return
		}
		done(out, nil)
	})
}

func (macBio) Delete(alias string) {
	a := C.CString(alias)
	defer C.free(unsafe.Pointer(a))
	C.bioKeyDel(a)
}

func macGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
