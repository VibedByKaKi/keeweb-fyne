//go:build android

#include <android/log.h>
#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

// The calls into dev.kaki.keeweb.Bio. The class is not in the system class loader, so it is loaded through the one of
// the activity. The Java side is added to the APK by the build.

static jclass bioClass;

static void jniDone(JNIEnv *env, jclass cls, jlong id, jbyteArray data, jstring err) {
	void *buf = NULL;
	int n = 0;
	char *e = NULL;
	if (data != NULL) {
		n = (*env)->GetArrayLength(env, data);
		buf = malloc(n + 1);
		if (buf != NULL) {
			(*env)->GetByteArrayRegion(env, data, 0, n, (jbyte *)buf);
		} else {
			n = 0;
		}
	}
	if (err != NULL) {
		const char *s = (*env)->GetStringUTFChars(env, err, NULL);
		if (s != NULL) {
			e = strdup(s);
			(*env)->ReleaseStringUTFChars(env, err, s);
		}
	}
	goBioDone((long long)id, buf, n, e);
}

static int bioLoad(JNIEnv *env, jobject activity) {
	if (bioClass != NULL) {
		return 1;
	}
	jclass actCls = (*env)->GetObjectClass(env, activity);
	jmethodID getLoader = (*env)->GetMethodID(env, actCls, "getClassLoader", "()Ljava/lang/ClassLoader;");
	jobject loader = (*env)->CallObjectMethod(env, activity, getLoader);
	jclass loaderCls = (*env)->GetObjectClass(env, loader);
	jmethodID loadClass = (*env)->GetMethodID(env, loaderCls, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;");
	jstring name = (*env)->NewStringUTF(env, "dev.kaki.keeweb.Bio");
	jclass c = (jclass)(*env)->CallObjectMethod(env, loader, loadClass, name);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "fingerprint: dev.kaki.keeweb.Bio is not in the app");
		return 0;
	}
	jclass ref = (jclass)(*env)->NewGlobalRef(env, c);
	JNINativeMethod m = {"done", "(J[BLjava/lang/String;)V", (void *)jniDone};
	if ((*env)->RegisterNatives(env, ref, &m, 1) != 0) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "fingerprint: could not bind done()");
		return 0;
	}
	bioClass = ref;
	__android_log_print(ANDROID_LOG_INFO, "keeweb", "fingerprint: the Java side is loaded");
	return 1;
}

int bioAvailableC(uintptr_t jenv, uintptr_t jctx) {
	JNIEnv *env = (JNIEnv *)jenv;
	jobject activity = (jobject)jctx;
	if (!bioLoad(env, activity)) {
		return 0;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, bioClass, "available", "(Landroid/content/Context;)Z");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return 0;
	}
	jboolean r = (*env)->CallStaticBooleanMethod(env, bioClass, m, activity);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		__android_log_print(ANDROID_LOG_WARN, "keeweb", "fingerprint: available() threw");
		return 0;
	}
	__android_log_print(ANDROID_LOG_INFO, "keeweb", "fingerprint: available() is %d", (int)r);
	return r ? 1 : 0;
}

static int bioCall(uintptr_t jenv, uintptr_t jctx, const char *method, const char *alias, const void *data, int n, long long id) {
	JNIEnv *env = (JNIEnv *)jenv;
	jobject activity = (jobject)jctx;
	if (!bioLoad(env, activity)) {
		return 0;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, bioClass, method, "(Landroid/app/Activity;Ljava/lang/String;[BJ)V");
	if (m == NULL) {
		(*env)->ExceptionClear(env);
		return 0;
	}
	jstring a = (*env)->NewStringUTF(env, alias);
	jbyteArray arr = (*env)->NewByteArray(env, n);
	(*env)->SetByteArrayRegion(env, arr, 0, n, (const jbyte *)data);
	(*env)->CallStaticVoidMethod(env, bioClass, m, activity, a, arr, (jlong)id);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		return 0;
	}
	return 1;
}

int bioSealC(uintptr_t jenv, uintptr_t jctx, const char *alias, const void *data, int n, long long id) {
	return bioCall(jenv, jctx, "seal", alias, data, n, id);
}

int bioOpenC(uintptr_t jenv, uintptr_t jctx, const char *alias, const void *data, int n, long long id) {
	return bioCall(jenv, jctx, "open", alias, data, n, id);
}

void bioDeleteC(uintptr_t jenv, uintptr_t jctx, const char *alias) {
	JNIEnv *env = (JNIEnv *)jenv;
	if (!bioLoad(env, (jobject)jctx)) {
		return;
	}
	jmethodID m = (*env)->GetStaticMethodID(env, bioClass, "delete", "(Ljava/lang/String;)V");
	jstring a = (*env)->NewStringUTF(env, alias);
	(*env)->CallStaticVoidMethod(env, bioClass, m, a);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
	}
}
