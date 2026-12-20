package dev.kaki.keeweb;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.widget.Toast;

// Notes shows the selected entry in a notification with buttons that copy its user name, password and one-time code.
// The buttons do not dismiss the notification. Each one calls act() in Go, which copies and shows a toast.
public final class Notes {
    private static final String CHANNEL = "keeweb.entry";
    private static final String ACTION = "dev.kaki.keeweb.COPY";
    private static final int ID = 7001;
    private static boolean registered;

    private Notes() {}

    // act is implemented in Go. what is "user", "pass" or "totp".
    public static native void act(String what);

    private static void register(final Context c) {
        if (registered) {
            return;
        }
        registered = true;
        BroadcastReceiver r = new BroadcastReceiver() {
            @Override
            public void onReceive(Context context, Intent intent) {
                String what = intent.getStringExtra("what");
                if (what != null) {
                    act(what);
                }
            }
        };
        IntentFilter f = new IntentFilter(ACTION);
        if (Build.VERSION.SDK_INT >= 33) {
            c.registerReceiver(r, f, Context.RECEIVER_NOT_EXPORTED);
        } else {
            c.registerReceiver(r, f);
        }
    }

    private static PendingIntent button(Context c, String what, int code) {
        Intent i = new Intent(ACTION).setPackage(c.getPackageName()).putExtra("what", what);
        return PendingIntent.getBroadcast(c, code, i, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
    }

    public static void show(Activity a, String title, String user, boolean hasUser, boolean hasPass, boolean hasTotp) {
        Context c = a.getApplicationContext();
        NotificationManager nm = (NotificationManager) c.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null) {
            return;
        }
        if (Build.VERSION.SDK_INT >= 33 && c.checkSelfPermission("android.permission.POST_NOTIFICATIONS") != 0) {
            a.requestPermissions(new String[] {"android.permission.POST_NOTIFICATIONS"}, 7001);
            return;
        }
        register(c);
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationChannel ch = new NotificationChannel(CHANNEL, "Selected entry", NotificationManager.IMPORTANCE_LOW);
            ch.setLockscreenVisibility(Notification.VISIBILITY_SECRET);
            nm.createNotificationChannel(ch);
            b = new Notification.Builder(c, CHANNEL);
            // The entry leaves the notification bar by itself, in case the app is gone and cannot clear it.
            b.setTimeoutAfter(5 * 60 * 1000);
        } else {
            b = new Notification.Builder(c);
        }
        b.setSmallIcon(c.getApplicationInfo().icon)
                .setContentTitle(title)
                .setContentText(user)
                .setVisibility(Notification.VISIBILITY_SECRET)
                .setOnlyAlertOnce(true)
                .setAutoCancel(false);
        Intent launch = c.getPackageManager().getLaunchIntentForPackage(c.getPackageName());
        if (launch != null) {
            b.setContentIntent(PendingIntent.getActivity(c, 0, launch, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE));
        }
        if (hasUser) {
            b.addAction(0, "Copy username", button(c, "user", 1));
        }
        if (hasPass) {
            b.addAction(0, "Copy password", button(c, "pass", 2));
        }
        if (hasTotp) {
            b.addAction(0, "Copy TOTP", button(c, "totp", 3));
        }
        nm.notify(ID, b.build());
    }

    public static void clear(Context c) {
        NotificationManager nm = (NotificationManager) c.getApplicationContext().getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm != null) {
            nm.cancel(ID);
        }
    }

    public static void toast(Context c, final String text) {
        final Context app = c.getApplicationContext();
        new Handler(Looper.getMainLooper()).post(new Runnable() {
            @Override
            public void run() {
                Toast.makeText(app, text, Toast.LENGTH_SHORT).show();
            }
        });
    }
}
