//go:build android

#include <android/log.h>
#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

// The calls into dev.kaki.keeweb.Notes and dev.kaki.keeweb.Clip, which the build adds to the APK. Like Bio, they are
// loaded through the class loader of the activity.

static jclass notesClass;
static jclass clipClass;

static jclass loadByName(JNIEnv *env, jobject activity, const char *cls) {
	jclass actCls = (*env)->GetObjectClass(env, activity);
	jmethodID getLoader = (*env)->GetMethodID(env, actCls, "getClassLoader", "()Ljava/lang/ClassLoader;");
	jobject loader = (*env)->CallObjectMethod(env, activity, getLoader);
	jclass loaderCls = (*env)->GetObjectClass(env, loader);
	jmethodID loadClass = (*env)->GetMethodID(env, loaderCls, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;");
	jstring name = (*env)->NewStringUTF(env, cls);
	jclass c = (jclass)(*env)->CallObjectMethod(env, loader, loadClass, name);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "%s is not in the app", cls);
		return NULL;
	}
	return (jclass)(*env)->NewGlobalRef(env, c);
}

static void jniAct(JNIEnv *env, jclass cls, jstring what) {
	if (what == NULL) {
		return;
	}
	const char *s = (*env)->GetStringUTFChars(env, what, NULL);
	if (s != NULL) {
		goNoteAct((char *)s);
		(*env)->ReleaseStringUTFChars(env, what, s);
	}
}

static int notesLoad(JNIEnv *env, jobject activity) {
	if (notesClass != NULL) {
		return 1;
	}
	jclass c = loadByName(env, activity, "dev.kaki.keeweb.Notes");
	if (c == NULL) {
		return 0;
	}
	JNINativeMethod m = {"act", "(Ljava/lang/String;)V", (void *)jniAct};
	if ((*env)->RegisterNatives(env, c, &m, 1) != 0) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "could not bind act()");
		return 0;
	}
	notesClass = c;
	return 1;
}

void notesShowC(uintptr_t jenv, uintptr_t jctx, const char *title, const char *user, int hasUser, int hasPass, int hasTotp) {
	JNIEnv *env = (JNIEnv *)jenv;
	if (!notesLoad(env, (jobject)jctx)) {
		return;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, notesClass, "show", "(Landroid/app/Activity;Ljava/lang/String;Ljava/lang/String;ZZZ)V");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return;
	}
	jstring t = (*env)->NewStringUTF(env, title);
	jstring u = (*env)->NewStringUTF(env, user);
	(*env)->CallStaticVoidMethod(env, notesClass, m, (jobject)jctx, t, u, (jboolean)hasUser, (jboolean)hasPass, (jboolean)hasTotp);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "the notification could not be shown");
	}
}

void notesClearC(uintptr_t jenv, uintptr_t jctx) {
	JNIEnv *env = (JNIEnv *)jenv;
	if (!notesLoad(env, (jobject)jctx)) {
		return;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, notesClass, "clear", "(Landroid/content/Context;)V");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return;
	}
	(*env)->CallStaticVoidMethod(env, notesClass, m, (jobject)jctx);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
	}
}

void notesToastC(uintptr_t jenv, uintptr_t jctx, const char *text) {
	JNIEnv *env = (JNIEnv *)jenv;
	if (!notesLoad(env, (jobject)jctx)) {
		return;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, notesClass, "toast", "(Landroid/content/Context;Ljava/lang/String;)V");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return;
	}
	jstring t = (*env)->NewStringUTF(env, text);
	(*env)->CallStaticVoidMethod(env, notesClass, m, (jobject)jctx, t);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
	}
}

int clipSetC(uintptr_t jenv, uintptr_t jctx, const char *text) {
	JNIEnv *env = (JNIEnv *)jenv;
	jobject activity = (jobject)jctx;
	if (clipClass == NULL) {
		clipClass = loadByName(env, activity, "dev.kaki.keeweb.Clip");
		if (clipClass == NULL) {
			return 0;
		}
	}
	jmethodID m = (*env)->GetStaticMethodID(env, clipClass, "set", "(Landroid/content/Context;Ljava/lang/String;)Z");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return 0;
	}
	jstring t = (*env)->NewStringUTF(env, text);
	jboolean ok = (*env)->CallStaticBooleanMethod(env, clipClass, m, activity, t);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		return 0;
	}
	return ok ? 1 : 0;
}

static jclass caretClass;

static void jniMoved(JNIEnv *env, jclass cls, jint delta) {
	goCaretMoved((int)delta);
}

// caretAttachC lets the keyboard of the screen move the caret: dev.kaki.keeweb.Caret listens to the hidden input of Fyne.
void caretAttachC(uintptr_t jenv, uintptr_t jctx) {
	JNIEnv *env = (JNIEnv *)jenv;
	jobject activity = (jobject)jctx;
	if (caretClass == NULL) {
		jclass c = loadByName(env, activity, "dev.kaki.keeweb.Caret");
		if (c == NULL) {
			return;
		}
		JNINativeMethod m = {"moved", "(I)V", (void *)jniMoved};
		if ((*env)->RegisterNatives(env, c, &m, 1) != 0) {
			(*env)->ExceptionClear(env);
			return;
		}
		caretClass = c;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, caretClass, "attach", "(Landroid/app/Activity;)V");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return;
	}
	(*env)->CallStaticVoidMethod(env, caretClass, m, activity);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
	}
}
