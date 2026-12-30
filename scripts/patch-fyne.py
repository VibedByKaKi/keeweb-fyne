#!/usr/bin/env python3
"""Copy Fyne to third_party/fyne-android and patch its Android driver, then point go.mod at the copy.

Fyne on Android ignores the keys that an external or smart keyboard sends for editing: it has no key code for the
arrow keys, Home and End, it drops the modifier state, and it never passes Ctrl+A, Ctrl+C, Ctrl+X and Ctrl+V on as
shortcuts. Keyboards such as FUTO, FlorisBoard and HeliBoard send these as key events or as text context menu actions
on the hidden EditText. This script makes all of them reach the focused entry like the desktop driver does:

- arrows, Home, End, PageUp and PageDown get key codes, and the modifier state of the key event is kept
- Ctrl+A, Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z and Ctrl+Y become the select all, copy, cut, paste, undo and redo shortcuts
- other Ctrl, Alt and Meta combinations become desktop.CustomShortcut, so the app shortcuts work too
- Shift with a navigation key extends the selection of the entry
- the cut, copy and paste key codes and the select all, cut, copy and paste actions of the hidden EditText act
  on the Fyne entry instead of on the hidden text

It also makes the scale of the screen the real density of the device, so that sizes match those of a browser, and it
gives a finger more room to shake and to rest before a touch is a drag or a long press.
"""
import os, shutil, subprocess, sys

dest = "third_party/fyne-android"
src = subprocess.check_output(["go", "list", "-m", "-f", "{{.Dir}}", "fyne.io/fyne/v2"], text=True).strip()
if os.path.exists(dest):
    shutil.rmtree(dest)
shutil.copytree(src, dest, symlinks=True)
for root, dirs, files in os.walk(dest):
    for n in dirs + files:
        p = os.path.join(root, n)
        if not os.path.islink(p):
            os.chmod(p, os.stat(p).st_mode | 0o200)
os.chmod(dest, 0o755)

base = dest + "/internal/driver/mobile"


def edit(path, old, new, count=1):
    p = os.path.join(base, path)
    s = open(p, encoding="utf-8").read()
    if old not in s:
        sys.exit("patch-fyne: %s: text not found:\n%s" % (path, old))
    open(p, "w", encoding="utf-8").write(s.replace(old, new, count))


# 1. key codes and modifiers
edit("app/android.go", "\tC.AKEYCODE_HOME:            key.CodeHome,\n",
     "\tC.AKEYCODE_HOME:            key.CodeHome,\n"
     "\tC.AKEYCODE_DPAD_UP:         key.CodeUpArrow,\n"
     "\tC.AKEYCODE_DPAD_DOWN:       key.CodeDownArrow,\n"
     "\tC.AKEYCODE_DPAD_LEFT:       key.CodeLeftArrow,\n"
     "\tC.AKEYCODE_DPAD_RIGHT:      key.CodeRightArrow,\n"
     "\tC.AKEYCODE_MOVE_HOME:       key.CodeHome,\n"
     "\tC.AKEYCODE_MOVE_END:        key.CodeEnd,\n")

edit("app/android.go", """	k := key.Event{
		Rune: rune(C.getKeyRune(env, e)),
		Code: convAndroidKeyCode(int32(C.AKeyEvent_getKeyCode(e))),
	}
""", """	code := int32(C.AKeyEvent_getKeyCode(e))
	trackModifier(code, int32(C.AKeyEvent_getAction(e)))
	k := androidKeyEvent(code, int32(C.AKeyEvent_getMetaState(e)))
	k.Rune = rune(C.getKeyRune(env, e))
""")
edit("app/android.go", '\t"strings"\n', '\t"strings"\n\t"sync/atomic"\n')
# The upstream code compares the action with AKEY_STATE_*, which swaps down and up, so a key counted on release,
# when its modifier has often been released already.
edit("app/android.go", """	case C.AKEY_STATE_DOWN:
		k.Direction = key.DirPress
	case C.AKEY_STATE_UP:
		k.Direction = key.DirRelease""", """	case C.AKEY_EVENT_ACTION_DOWN:
		k.Direction = key.DirPress
	case C.AKEY_EVENT_ACTION_UP:
		k.Direction = key.DirRelease""")

edit("app/android.go", """	// TODO(crawshaw): set Modifiers.
	theApp.events.In() <- k

	return keyEditsText(k)
}
""", """	theApp.events.In() <- k

	return keyEditsText(k) || keyIsEditing(k)
}

// heldModifiers are the modifier keys that are down now, from their own key events. Some keyboards send the modifier
// as a key of its own and leave the meta state of the next key empty.
var heldModifiers atomic.Int32

// trackModifier notes a Shift, Ctrl, Alt or Meta key going down (action 0) or up (action 1).
func trackModifier(code, action int32) {
	var bit key.Modifiers
	switch code {
	case 59, 60:
		bit = key.ModShift
	case 113, 114:
		bit = key.ModControl
	case 57, 58:
		bit = key.ModAlt
	case 117, 118:
		bit = key.ModMeta
	default:
		return
	}
	for {
		old := heldModifiers.Load()
		next := old
		if action == 0 {
			next |= int32(bit)
		} else {
			next &^= int32(bit)
		}
		if heldModifiers.CompareAndSwap(old, next) {
			return
		}
	}
}

// androidKeyEvent converts an Android key code and meta state to a key event with its modifiers.
func androidKeyEvent(code, meta int32) key.Event {
	k := key.Event{Code: convAndroidKeyCode(code), Modifiers: key.Modifiers(heldModifiers.Load())}
	// The cut, copy and paste keys of a keyboard act like Ctrl+X, Ctrl+C and Ctrl+V.
	switch code {
	case 277:
		k.Code = key.CodeX
		k.Modifiers |= key.ModControl
	case 278:
		k.Code = key.CodeC
		k.Modifiers |= key.ModControl
	case 279:
		k.Code = key.CodeV
		k.Modifiers |= key.ModControl
	}
	if meta&0x1 != 0 {
		k.Modifiers |= key.ModShift
	}
	if meta&0x2 != 0 {
		k.Modifiers |= key.ModAlt
	}
	if meta&0x1000 != 0 {
		k.Modifiers |= key.ModControl
	}
	if meta&0x10000 != 0 {
		k.Modifiers |= key.ModMeta
	}
	return k
}

// keyIsEditing reports a key that Fyne handles in the entry, so that Android must not also apply it to the hidden EditText.
func keyIsEditing(k key.Event) bool {
	switch k.Code {
	case key.CodeUpArrow, key.CodeDownArrow, key.CodeLeftArrow, key.CodeRightArrow,
		key.CodeHome, key.CodeEnd, key.CodePageUp, key.CodePageDown:
		return true
	}
	return k.Modifiers&(key.ModControl|key.ModMeta) != 0
}

// keyFromJava receives the editing keys that the hidden EditText got from a keyboard, because the native
// input queue does not see keys that come through the input method.
//
//export keyFromJava
func keyFromJava(code, meta C.int) {
	k := androidKeyEvent(int32(code), int32(meta))
	k.Direction = key.DirPress
	theApp.events.In() <- k
	k.Direction = key.DirRelease
	theApp.events.In() <- k
}
""")
edit("app/android.c", "void Java_org_golang_app_GoNativeActivity_keyboardDelete(JNIEnv *env, jclass clazz) {",
     "void Java_org_golang_app_GoNativeActivity_keyFromJava(JNIEnv *env, jclass clazz, jint code, jint meta) {\n"
     "    keyFromJava(code, meta);\n}\n\n"
     "void Java_org_golang_app_GoNativeActivity_keyboardDelete(JNIEnv *env, jclass clazz) {")

# 2. the hidden EditText
edit("app/GoNativeActivity.java", "    private native void keyboardDelete();\n",
     """    private native void keyboardDelete();
    private native void keyFromJava(int keyCode, int metaState);
""")
edit("app/GoNativeActivity.java", "                mTextEdit = new EditText(goNativeActivity);",
     "                mTextEdit = new FyneEditText(goNativeActivity);")
edit("app/GoNativeActivity.java", "	private EditText mTextEdit;\n", """	private EditText mTextEdit;

	// The hidden EditText hands the editing keys of a keyboard to Fyne, because it would edit its own one space.
	static class FyneEditText extends EditText {
		FyneEditText(Context context) {
			super(context);
		}

		private static boolean isEditingKey(int keyCode, int meta) {
			switch (keyCode) {
				case KeyEvent.KEYCODE_DPAD_UP:
				case KeyEvent.KEYCODE_DPAD_DOWN:
				case KeyEvent.KEYCODE_DPAD_LEFT:
				case KeyEvent.KEYCODE_DPAD_RIGHT:
				case KeyEvent.KEYCODE_MOVE_HOME:
				case KeyEvent.KEYCODE_MOVE_END:
				case KeyEvent.KEYCODE_PAGE_UP:
				case KeyEvent.KEYCODE_PAGE_DOWN:
				case 277: // cut
				case 278: // copy
				case 279: // paste
					return true;
			}
			return (meta & (KeyEvent.META_CTRL_ON | KeyEvent.META_META_ON)) != 0
					&& keyCode >= KeyEvent.KEYCODE_A && keyCode <= KeyEvent.KEYCODE_Z;
		}

		// The modifier keys that are down, for keyboards that send them as keys of their own.
		private int heldMeta = 0;

		private void trackModifier(int keyCode, boolean down) {
			int bit = 0;
			switch (keyCode) {
				case KeyEvent.KEYCODE_SHIFT_LEFT:
				case KeyEvent.KEYCODE_SHIFT_RIGHT:
					bit = KeyEvent.META_SHIFT_ON;
					break;
				case KeyEvent.KEYCODE_CTRL_LEFT:
				case KeyEvent.KEYCODE_CTRL_RIGHT:
					bit = KeyEvent.META_CTRL_ON;
					break;
				case KeyEvent.KEYCODE_ALT_LEFT:
				case KeyEvent.KEYCODE_ALT_RIGHT:
					bit = KeyEvent.META_ALT_ON;
					break;
				case KeyEvent.KEYCODE_META_LEFT:
				case KeyEvent.KEYCODE_META_RIGHT:
					bit = KeyEvent.META_META_ON;
					break;
			}
			if (down) {
				heldMeta |= bit;
			} else {
				heldMeta &= ~bit;
			}
		}

		@Override
		public boolean onKeyDown(int keyCode, KeyEvent event) {
			trackModifier(keyCode, true);
			int meta = event.getMetaState() | heldMeta;
			if (isEditingKey(keyCode, meta)) {
				goNativeActivity.keyFromJava(keyCode, meta);
				return true;
			}
			return super.onKeyDown(keyCode, event);
		}

		@Override
		public boolean onKeyUp(int keyCode, KeyEvent event) {
			trackModifier(keyCode, false);
			if (isEditingKey(keyCode, event.getMetaState() | heldMeta)) {
				return true;
			}
			return super.onKeyUp(keyCode, event);
		}

		@Override
		public boolean onTextContextMenuItem(int id) {
			int code = 0;
			if (id == android.R.id.selectAll) {
				code = KeyEvent.KEYCODE_A;
			} else if (id == android.R.id.cut) {
				code = KeyEvent.KEYCODE_X;
			} else if (id == android.R.id.copy) {
				code = KeyEvent.KEYCODE_C;
			} else if (id == android.R.id.paste || id == android.R.id.pasteAsPlainText) {
				code = KeyEvent.KEYCODE_V;
			}
			if (code != 0) {
				goNativeActivity.keyFromJava(code, KeyEvent.META_CTRL_ON);
				return true;
			}
			return super.onTextContextMenuItem(id);
		}
	}
""")

# 3. the driver
edit("driver.go", '\t"fyne.io/fyne/v2"\n', '\t"fyne.io/fyne/v2"\n\t"fyne.io/fyne/v2/driver/desktop"\n')
edit("driver.go", """	r = runeToPrintable(r)
	keyEvent := &fyne.KeyEvent{Name: keyName}

	if canvas.Focused() != nil {
		if keyName != "" {
			canvas.Focused().TypedKey(keyEvent)
		}
""", """	r = runeToPrintable(r)
	if d.typeShortcut(canvas, r, keyName, mod) {
		return
	}
	keyEvent := &fyne.KeyEvent{Name: keyName}

	if canvas.Focused() != nil {
		if keyName != "" {
			// Shift with a navigation key extends the selection, like the desktop driver does with the Shift key.
			if k, ok := canvas.Focused().(desktop.Keyable); ok && mod&key.ModShift != 0 && isNavigationKey(keyName) {
				k.KeyDown(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
				canvas.Focused().TypedKey(keyEvent)
				k.KeyUp(&fyne.KeyEvent{Name: desktop.KeyShiftLeft})
				return
			}
			canvas.Focused().TypedKey(keyEvent)
		}
""")
edit("driver.go", "func (d *driver) typeUpCanvas(", """func isNavigationKey(name fyne.KeyName) bool {
	switch name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown, fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown:
		return true
	}
	return false
}

// typeShortcut sends a key with Ctrl, Alt or Meta held to the focused widget or the canvas as a shortcut, like the desktop driver.
func (d *driver) typeShortcut(canvas *canvas, r rune, name fyne.KeyName, mod key.Modifiers) bool {
	if name == "" || mod&(key.ModControl|key.ModAlt|key.ModMeta) == 0 {
		return false
	}
	if mod&key.ModControl == 0 && r > 0 {
		return false // AltGr and Alt produce characters
	}
	var sh fyne.Shortcut
	if mod&(key.ModControl|key.ModMeta) != 0 && mod&key.ModAlt == 0 {
		clip := fyne.CurrentApp().Clipboard()
		switch name {
		case fyne.KeyA:
			sh = &fyne.ShortcutSelectAll{}
		case fyne.KeyC:
			sh = &fyne.ShortcutCopy{Clipboard: clip}
		case fyne.KeyX:
			sh = &fyne.ShortcutCut{Clipboard: clip}
		case fyne.KeyV:
			sh = &fyne.ShortcutPaste{Clipboard: clip}
		case fyne.KeyZ:
			if mod&key.ModShift != 0 {
				sh = &fyne.ShortcutRedo{}
			} else {
				sh = &fyne.ShortcutUndo{}
			}
		case fyne.KeyY:
			sh = &fyne.ShortcutRedo{}
		}
	}
	if sh == nil {
		var m fyne.KeyModifier
		if mod&key.ModShift != 0 {
			m |= fyne.KeyModifierShift
		}
		if mod&key.ModControl != 0 {
			m |= fyne.KeyModifierControl
		}
		if mod&key.ModAlt != 0 {
			m |= fyne.KeyModifierAlt
		}
		if mod&key.ModMeta != 0 {
			m |= fyne.KeyModifierSuper
		}
		sh = &desktop.CustomShortcut{KeyName: name, Modifier: m}
	}
	if f, ok := canvas.Focused().(fyne.Shortcutable); ok {
		f.TypedShortcut(sh)
		return true
	}
	canvas.TypedShortcut(sh)
	return true
}

func (d *driver) typeUpCanvas(""")

# 5. Fyne rounds the density of an Android screen to 3 for 420 dpi, where the screen has 2.625 pixels per dp, so
# everything is 14% larger than the same size in a browser. Use the real density, so that a size in the app is the
# size in CSS pixels that KeeWeb has.
edit("device_android.go", """	if currentDPI >= 600 {
		return 4
	} else if currentDPI >= 405 {
		return 3
	} else if currentDPI >= 270 {
		return 2
	} else if currentDPI >= 180 {
		return 1.5
	}
	return 1
}""", """	if s := currentDPI / 160; s > 1 {
		return s
	}
	return 1
}""")

# 6. A finger is not still. A touch that moves 4 points counts as a drag, so a tap with a little shake did nothing, and a
# touch that rests for 300 ms counts as a long press, which opened the Paste menu and closed the keyboard when the user
# only wanted to place the caret. The limits are wider here.
edit("driver.go", "tapMoveThreshold    = 4.0 ", "tapMoveThreshold    = 10.0")
edit("driver.go", "tapSecondaryDelay   = 300 * time.Millisecond", "tapSecondaryDelay   = 550 * time.Millisecond")

# 7. Touching anything that cannot take the focus took it from the input at once, which closed the keyboard, so scrolling
# a page while a field was edited closed the keyboard. The focus is taken when the finger lifts, and only for a touch that
# did not move.
edit("canvas.go", "\tmoved    bool\n}", "\tmoved    bool\n\tunfocus  bool\n}")
edit("canvas.go", """	if layer != 1 { // 0 - overlay, 1 - window head / menu, 2 - content
		if wid, ok := co.(fyne.Focusable); !ok || wid != c.Focused() {
			c.Unfocus()
		}
	}
}""", """	if layer != 1 { // 0 - overlay, 1 - window head / menu, 2 - content
		if wid, ok := co.(fyne.Focusable); !ok || wid != c.Focused() {
			// A button that says so keeps the focus where it is, so a button on a field does not close the keyboard.
			keep := false
			if kf, ok := tapObj.(interface{ KeepsFocus() bool }); ok {
				keep = kf.KeepsFocus()
			}
			captured := c.tapCaptured[tapID]
			captured.unfocus = !keep
			c.tapCaptured[tapID] = captured
		}
	}
}""")
edit("canvas.go", "\t// Stationary taps stay on the widget pressed, even if relayout moved", "\tif captured.unfocus && !captured.moved {\n\t\tc.Unfocus()\n\t}\n\n\t// Stationary taps stay on the widget pressed, even if relayout moved")

subprocess.check_call(["go", "mod", "edit", "-replace", "fyne.io/fyne/v2=./" + dest])
print("patched", src, "->", dest)
