package dev.kaki.keeweb;

import android.app.Activity;
import android.os.Handler;
import android.os.Looper;
import android.text.Editable;
import android.text.Selection;
import android.text.SpanWatcher;
import android.text.Spannable;
import android.text.Spanned;
import android.text.TextWatcher;
import android.widget.EditText;

import java.lang.reflect.Field;

// Caret lets the keyboard of the screen move the caret of the focused entry, for example with a slide on the space bar.
//
// Fyne keeps a hidden input for the keyboard, and the keyboard believes that the input holds a single space, so it has
// no room to move the caret in. Here the text of that input is a space, the caret, and a mark that is not seen. A
// keyboard that moves the caret to the left or to the right of its place is heard, the caret goes back to its place, and
// moved() is told how far it went, so that the entry of Fyne can move.
public final class Caret {
    private static final char MARK = '​';
    private static boolean attached;
    private static boolean busy;
    private static EditText edit;
    private static Field ignoreKey;
    private static final Handler HANDLER = new Handler(Looper.getMainLooper());

    private Caret() {}

    // moved is implemented in Go. delta is -1 or 1 for each step to the left or to the right.
    public static native void moved(int delta);

    public static void attach(final Activity a) {
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                try {
                    attachNow(a);
                } catch (Throwable t) {
                    // The activity is not the one of Fyne, or its input is not there yet: the keyboard cannot move the caret.
                }
            }
        });
    }

    private static boolean fyneIsEditing() {
        try {
            return ignoreKey.getBoolean(edit.getContext());
        } catch (Throwable t) {
            return false;
        }
    }

    private static void attachNow(Activity a) throws Exception {
        if (attached) {
            return;
        }
        Field f = a.getClass().getDeclaredField("mTextEdit");
        f.setAccessible(true);
        EditText e = (EditText) f.get(a);
        if (e == null) {
            return;
        }
        ignoreKey = a.getClass().getDeclaredField("ignoreKey");
        ignoreKey.setAccessible(true);
        edit = e;
        e.addTextChangedListener(new TextWatcher() {
            @Override
            public void beforeTextChanged(CharSequence s, int start, int count, int after) {}

            @Override
            public void onTextChanged(CharSequence s, int start, int before, int count) {}

            @Override
            public void afterTextChanged(Editable s) {
                if (!busy) {
                    watch(s);
                    normalizeLater();
                }
            }
        });
        watch(e.getText());
        attached = true;
        normalizeLater();
    }

    private static final SpanWatcher WATCHER = new SpanWatcher() {
        @Override
        public void onSpanAdded(Spannable text, Object what, int start, int end) {}

        @Override
        public void onSpanRemoved(Spannable text, Object what, int start, int end) {}

        @Override
        public void onSpanChanged(Spannable text, Object what, int ostart, int oend, int nstart, int nend) {
            if (busy || what != Selection.SELECTION_START || nstart == ostart) {
                return;
            }
            if (fyneIsEditing()) {
                // Fyne is setting the text up, so what moved is not a key of the keyboard.
                normalizeLater();
                return;
            }
            int rest = text.length() - 1;
            if (rest < 0 || nstart == rest) {
                return;
            }
            int delta = nstart - rest;
            normalizeLater();
            moved(delta < 0 ? -1 : 1);
            // A long slide gives several steps at once.
            for (int i = 1; i < Math.abs(delta); i++) {
                moved(delta < 0 ? -1 : 1);
            }
        }
    };

    private static void watch(Editable s) {
        s.setSpan(WATCHER, 0, s.length(), Spanned.SPAN_INCLUSIVE_INCLUSIVE);
    }

    private static void normalizeLater() {
        HANDLER.post(new Runnable() {
            @Override
            public void run() {
                normalize();
            }
        });
    }

    // normalize puts the text and the caret where the keyboard may move the caret: a space, the caret, and the mark.
    private static void normalize() {
        if (edit == null || fyneIsEditing()) {
            return;
        }
        Editable s = edit.getText();
        busy = true;
        // Fyne takes every change of the text for a key that was typed, unless it is told to ignore it.
        boolean was = false;
        try {
            was = ignoreKey.getBoolean(edit.getContext());
            ignoreKey.setBoolean(edit.getContext(), true);
        } catch (Throwable t) {
            // The text is not touched then, and the keyboard cannot move the caret.
            busy = false;
            return;
        }
        try {
            if (s.length() == 0 || s.charAt(s.length() - 1) != MARK) {
                s.append(MARK);
            }
            if (s.length() < 2) {
                s.insert(0, " ");
            }
            watch(s);
            Selection.setSelection(s, s.length() - 1);
        } finally {
            try {
                ignoreKey.setBoolean(edit.getContext(), was);
            } catch (Throwable t) {
                // nothing to restore
            }
            busy = false;
        }
    }
}
