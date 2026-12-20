//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdlib.h>

int clipSetM(const char *text);
*/
import "C"

import (
	"unsafe"
)

// Clipboard managers on a Mac skip a copy that carries the type org.nspasteboard.ConcealedType, which password managers
// set on a password.
func init() {
	markedClipboard = func(text string) bool {
		t := C.CString(text)
		defer C.free(unsafe.Pointer(t))
		return C.clipSetM(t) != 0
	}
}
