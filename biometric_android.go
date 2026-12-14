//go:build android

package main

/*
#cgo LDFLAGS: -llog

#include <stdint.h>
#include <stdlib.h>

int bioAvailableC(uintptr_t env, uintptr_t ctx);
int bioSealC(uintptr_t env, uintptr_t ctx, const char *alias, const void *data, int n, long long id);
int bioOpenC(uintptr_t env, uintptr_t ctx, const char *alias, const void *data, int n, long long id);
void bioDeleteC(uintptr_t env, uintptr_t ctx, const char *alias);
*/
import "C"

import (
	"errors"
	"strings"
	"sync"
	"time"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

// The fingerprint of an Android phone is the BiometricPrompt of the system, called through dev.kaki.keeweb.Bio. The
// Java class is built by CI and added to the APK, so a build without it simply has no fingerprint unlock.

type androidBio struct{}

func init() { biometric = androidBio{} }

var (
	bioMu      sync.Mutex
	bioNext    int64
	bioPending = map[int64]func([]byte, string){}
)

var (
	availMu   sync.Mutex
	availAt   time.Time
	availLast bool
)

// Available asks the system, and keeps the answer for a few seconds because the settings page asks often.
func (androidBio) Available() bool {
	availMu.Lock()
	defer availMu.Unlock()
	if !availAt.IsZero() && time.Since(availAt) < 3*time.Second {
		return availLast
	}
	ok := false
	driver.RunNative(func(ctx any) error {
		if ac, is := ctx.(*driver.AndroidContext); is {
			ok = C.bioAvailableC(C.uintptr_t(ac.Env), C.uintptr_t(ac.Ctx)) != 0
		}
		return nil
	})
	availAt, availLast = time.Now(), ok
	return ok
}

// start registers the answer and makes the call. A call that cannot be made answers at once.
func bioStart(call func(env, ctx uintptr, id int64) bool, answer func([]byte, string)) {
	bioMu.Lock()
	bioNext++
	id := bioNext
	bioPending[id] = answer
	bioMu.Unlock()
	called := false
	driver.RunNative(func(c any) error {
		if ac, is := c.(*driver.AndroidContext); is {
			called = call(ac.Env, ac.Ctx, id)
		}
		return nil
	})
	if !called {
		bioFinish(id, nil, "the fingerprint lock is not in this build")
	}
}

func bioFinish(id int64, data []byte, err string) {
	bioMu.Lock()
	fn := bioPending[id]
	delete(bioPending, id)
	bioMu.Unlock()
	if fn != nil {
		fn(data, err)
	}
}

// bioError turns the text of the Java side into an error.
func bioError(s string) error {
	switch {
	case s == "":
		return nil
	case s == "cancelled":
		return errBioCancelled
	case s == "changed":
		return errBioChanged
	}
	return errors.New(strings.TrimSpace(s))
}

func (androidBio) Seal(alias string, secret []byte, done func([]byte, error)) {
	bioCall(alias, secret, done, func(env, ctx uintptr, id int64, a *C.char, p unsafe.Pointer, n C.int) bool {
		return C.bioSealC(C.uintptr_t(env), C.uintptr_t(ctx), a, p, n, C.longlong(id)) != 0
	})
}

func (androidBio) Open(alias string, blob []byte, done func([]byte, error)) {
	bioCall(alias, blob, done, func(env, ctx uintptr, id int64, a *C.char, p unsafe.Pointer, n C.int) bool {
		return C.bioOpenC(C.uintptr_t(env), C.uintptr_t(ctx), a, p, n, C.longlong(id)) != 0
	})
}

func bioCall(alias string, data []byte, done func([]byte, error), call func(env, ctx uintptr, id int64, a *C.char, p unsafe.Pointer, n C.int) bool) {
	a := C.CString(alias)
	var p unsafe.Pointer
	if len(data) > 0 {
		p = C.CBytes(data)
	}
	// The strings and the copy of the secret are freed once the call is over, whether or not it was made.
	defer func() {
		C.free(unsafe.Pointer(a))
		if p != nil {
			C.free(p)
		}
	}()
	bioStart(func(env, ctx uintptr, id int64) bool {
		return call(env, ctx, id, a, p, C.int(len(data)))
	}, func(out []byte, err string) { done(out, bioError(err)) })
}

func (androidBio) Delete(alias string) {
	a := C.CString(alias)
	defer C.free(unsafe.Pointer(a))
	driver.RunNative(func(ctx any) error {
		if ac, is := ctx.(*driver.AndroidContext); is {
			C.bioDeleteC(C.uintptr_t(ac.Env), C.uintptr_t(ac.Ctx), a)
		}
		return nil
	})
}

//export goBioDone
func goBioDone(id C.longlong, data unsafe.Pointer, n C.int, err *C.char) {
	var out []byte
	if data != nil {
		out = C.GoBytes(data, n)
		C.free(data)
	}
	msg := ""
	if err != nil {
		msg = C.GoString(err)
		C.free(unsafe.Pointer(err))
	}
	bioFinish(int64(id), out, msg)
}
