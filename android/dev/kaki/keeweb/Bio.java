package dev.kaki.keeweb;

import android.app.Activity;
import android.content.Context;
import android.content.DialogInterface;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.Build;
import android.os.CancellationSignal;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyPermanentlyInvalidatedException;
import android.security.keystore.KeyProperties;

import java.security.KeyStore;
import java.util.concurrent.Executor;

import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

// Bio keeps secrets behind a fingerprint. The key lives in the Android Keystore and needs a fingerprint for every use,
// so the secret can only be sealed and opened while the sensor sees an enrolled finger. KeeWeb calls it through JNI,
// and the answer comes back through done().
public final class Bio {
    private static final String STORE = "AndroidKeyStore";
    private static final String CIPHER = "AES/GCM/NoPadding";

    private Bio() {}

    // done is implemented in Go. data is the result, or null with err set.
    public static native void done(long id, byte[] data, String err);

    public static boolean available(Context c) {
        if (Build.VERSION.SDK_INT < 29) {
            return false;
        }
        BiometricManager m = c.getSystemService(BiometricManager.class);
        if (m == null) {
            return false;
        }
        // The argument of canAuthenticate came with Android 11. Android 10 has the call without one.
        int r = Build.VERSION.SDK_INT >= 30
                ? m.canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                : m.canAuthenticate();
        return r == BiometricManager.BIOMETRIC_SUCCESS;
    }

    public static void delete(String alias) {
        try {
            KeyStore ks = KeyStore.getInstance(STORE);
            ks.load(null);
            ks.deleteEntry(alias);
        } catch (Exception e) {
            // A key that is not there needs no deletion.
        }
    }

    public static void seal(final Activity a, final String alias, final byte[] secret, final long id) {
        a.runOnUiThread(new Runnable() {
            public void run() {
                try {
                    KeyStore ks = KeyStore.getInstance(STORE);
                    ks.load(null);
                    if (!ks.containsAlias(alias)) {
                        KeyGenerator g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE);
                        g.init(new KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                                .setKeySize(256)
                                .setUserAuthenticationRequired(true)
                                .setInvalidatedByBiometricEnrollment(true)
                                .build());
                        g.generateKey();
                    }
                    SecretKey key = (SecretKey) ks.getKey(alias, null);
                    Cipher c = Cipher.getInstance(CIPHER);
                    c.init(Cipher.ENCRYPT_MODE, key);
                    prompt(a, c, id, secret, true);
                } catch (Throwable e) {
                    done(id, null, "seal: " + e);
                }
            }
        });
    }

    public static void open(final Activity a, final String alias, final byte[] blob, final long id) {
        a.runOnUiThread(new Runnable() {
            public void run() {
                try {
                    KeyStore ks = KeyStore.getInstance(STORE);
                    ks.load(null);
                    SecretKey key = (SecretKey) ks.getKey(alias, null);
                    if (key == null) {
                        done(id, null, "changed");
                        return;
                    }
                    int n = blob[0] & 0xff;
                    byte[] iv = new byte[n];
                    System.arraycopy(blob, 1, iv, 0, n);
                    byte[] data = new byte[blob.length - 1 - n];
                    System.arraycopy(blob, 1 + n, data, 0, data.length);
                    Cipher c = Cipher.getInstance(CIPHER);
                    c.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(128, iv));
                    prompt(a, c, id, data, false);
                } catch (KeyPermanentlyInvalidatedException e) {
                    done(id, null, "changed");
                } catch (Throwable e) {
                    done(id, null, "open: " + e);
                }
            }
        });
    }

    private static void prompt(Activity a, final Cipher cipher, final long id, final byte[] input, final boolean seal) {
        Executor ex = a.getMainExecutor();
        BiometricPrompt.Builder b = new BiometricPrompt.Builder(a)
                .setTitle("KeeWeb")
                .setSubtitle(seal ? "Confirm the fingerprint to unlock this file with it" : "Unlock the file");
        if (Build.VERSION.SDK_INT >= 30) {
            b.setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG);
        }
        b.setNegativeButton("Use the password", ex, new DialogInterface.OnClickListener() {
            public void onClick(DialogInterface d, int which) {
                done(id, null, "cancelled");
            }
        });
        BiometricPrompt p = b.build();
        p.authenticate(new BiometricPrompt.CryptoObject(cipher), new CancellationSignal(), ex, new BiometricPrompt.AuthenticationCallback() {
            public void onAuthenticationError(int code, CharSequence msg) {
                // 5 is ERROR_CANCELED, which the system sends when the app goes to the background or the screen locks,
                // 10 is ERROR_USER_CANCELED and 13 is ERROR_NEGATIVE_BUTTON.
                done(id, null, code == 5 || code == 10 || code == 13 ? "cancelled" : "error " + code + ": " + msg);
            }

            public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult r) {
                try {
                    Cipher c = r.getCryptoObject().getCipher();
                    byte[] out = c.doFinal(input);
                    if (seal) {
                        byte[] iv = c.getIV();
                        byte[] blob = new byte[1 + iv.length + out.length];
                        blob[0] = (byte) iv.length;
                        System.arraycopy(iv, 0, blob, 1, iv.length);
                        System.arraycopy(out, 0, blob, 1 + iv.length, out.length);
                        out = blob;
                    }
                    done(id, out, null);
                } catch (Exception e) {
                    done(id, null, "crypto: " + e);
                }
            }
        });
    }
}
