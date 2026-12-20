package dev.kaki.keeweb;

import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.os.Build;
import android.os.PersistableBundle;

// Clip puts a text on the clipboard and marks it as sensitive, so that Android 13 and later show no preview of it in
// the clipboard overlay.
public final class Clip {
    private Clip() {}

    public static boolean set(Context c, String text) {
        ClipboardManager m = (ClipboardManager) c.getSystemService(Context.CLIPBOARD_SERVICE);
        if (m == null) {
            return false;
        }
        ClipData clip = ClipData.newPlainText("", text);
        PersistableBundle extras = new PersistableBundle();
        // ClipDescription.EXTRA_IS_SENSITIVE exists from Android 13, and older versions ignore the same key.
        extras.putBoolean("android.content.extra.IS_SENSITIVE", true);
        clip.getDescription().setExtras(extras);
        m.setPrimaryClip(clip);
        return true;
    }
}
