//go:build android

package main

/*
#include <stdint.h>
#include <stdlib.h>

void notesShowC(uintptr_t env, uintptr_t ctx, const char *title, const char *user, int hasUser, int hasPass, int hasTotp);
void notesClearC(uintptr_t env, uintptr_t ctx);
void notesToastC(uintptr_t env, uintptr_t ctx, const char *text);
int clipSetC(uintptr_t env, uintptr_t ctx, const char *text);
void caretAttachC(uintptr_t env, uintptr_t ctx);
*/
import "C"

import (
	"time"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// The notification of the selected entry and the sensitive mark of the clipboard are Java classes that the build adds
// to the APK, as for the fingerprint. A build without them has neither.

type androidNotes struct{}

func init() {
	notifier = androidNotes{}
	markedClipboard = func(text string) bool {
		t := C.CString(text)
		defer C.free(unsafe.Pointer(t))
		ok := false
		driver.RunNative(func(c any) error {
			if ac, is := c.(*driver.AndroidContext); is {
				ok = C.clipSetC(C.uintptr_t(ac.Env), C.uintptr_t(ac.Ctx), t) != 0
			}
			return nil
		})
		return ok
	}
}

func native(f func(env, ctx C.uintptr_t)) {
	driver.RunNative(func(c any) error {
		if ac, is := c.(*driver.AndroidContext); is {
			f(C.uintptr_t(ac.Env), C.uintptr_t(ac.Ctx))
		}
		return nil
	})
}

func (androidNotes) Show(title, user string, hasUser, hasPass, hasTotp bool) {
	t, u := C.CString(title), C.CString(user)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(u))
	b := func(v bool) C.int {
		if v {
			return 1
		}
		return 0
	}
	native(func(env, ctx C.uintptr_t) { C.notesShowC(env, ctx, t, u, b(hasUser), b(hasPass), b(hasTotp)) })
}

func (androidNotes) Clear() {
	native(func(env, ctx C.uintptr_t) { C.notesClearC(env, ctx) })
}

func (androidNotes) Toast(msg string) {
	t := C.CString(msg)
	defer C.free(unsafe.Pointer(t))
	native(func(env, ctx C.uintptr_t) { C.notesToastC(env, ctx, t) })
}

// goNoteAct is called on the Android main thread when a button of the notification is pressed.
//
//export goNoteAct
func goNoteAct(what *C.char) {
	w := C.GoString(what)
	noteApp.Lock()
	a := noteApp.a
	noteApp.Unlock()
	if a == nil {
		return
	}
	fyne.Do(func() { a.notificationCopy(w) })
}

// attachCaret lets the keyboard of the screen move the caret of the entry that has the focus.
func attachCaret() {
	native(func(env, ctx C.uintptr_t) { C.caretAttachC(env, ctx) })
}

//export goCaretMoved
func goCaretMoved(delta C.int) {
	noteApp.Lock()
	a := noteApp.a
	noteApp.Unlock()
	if a == nil {
		return
	}
	name := fyne.KeyLeft
	if delta > 0 {
		name = fyne.KeyRight
	}
	fyne.Do(func() {
		if f := a.win.Canvas().Focused(); f != nil {
			f.TypedKey(&fyne.KeyEvent{Name: name})
		}
	})
}

func init() {
	// The input of the keyboard is made when the activity starts, so this waits for it. Once is enough.
	time.AfterFunc(1500*time.Millisecond, attachCaret)
	time.AfterFunc(5*time.Second, attachCaret)
}
