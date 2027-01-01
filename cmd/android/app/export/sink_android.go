//go:build android

package export

/*
#include <jni.h>
#include <stdlib.h>
#include <string.h>

static char *diary_take_exception_message(JNIEnv *env) {
	if (!(*env)->ExceptionCheck(env)) {
		return NULL;
	}
	jthrowable exc = (*env)->ExceptionOccurred(env);
	(*env)->ExceptionClear(env);
	jclass throwableClass = (*env)->FindClass(env, "java/lang/Throwable");
	if (throwableClass == NULL) {
		return NULL;
	}
	jmethodID toString = (*env)->GetMethodID(env, throwableClass, "toString", "()Ljava/lang/String;");
	jstring message = (jstring)(*env)->CallObjectMethod(env, exc, toString);
	(*env)->DeleteLocalRef(env, exc);
	(*env)->DeleteLocalRef(env, throwableClass);
	if (message == NULL || (*env)->ExceptionCheck(env)) {
		return NULL;
	}
	const char *utf = (*env)->GetStringUTFChars(env, message, NULL);
	char *copy = strdup(utf);
	(*env)->ReleaseStringUTFChars(env, message, utf);
	(*env)->DeleteLocalRef(env, message);
	return copy;
}

static char *diary_export_save(jlong vmPtr, jlong ctxPtr, const char *srcPath, const char *displayName, const char *mimeType, char **errorMessage) {
	*errorMessage = NULL;

	JavaVM *vm = (JavaVM *)vmPtr;
	JNIEnv *env = NULL;
	int attached = 0;
	if ((*vm)->GetEnv(vm, (void **)&env, JNI_VERSION_1_6) != JNI_OK) {
		if ((*vm)->AttachCurrentThread(vm, &env, NULL) != JNI_OK || env == NULL) {
			*errorMessage = strdup("could not attach to the JVM");
			return NULL;
		}
		attached = 1;
	}

	char *result = NULL;
	jclass helper = NULL;
	jobject ctxObj = (jobject)ctxPtr;
	jobject classLoader = NULL;
	jclass loaderClass = NULL;
	jclass contextClass = NULL;
	jstring className = NULL;
	jstring jsrc = NULL;
	jstring jname = NULL;
	jstring jmime = NULL;
	jstring jresult = NULL;

	contextClass = (*env)->GetObjectClass(env, ctxObj);
	jmethodID getClassLoader = (*env)->GetMethodID(env, contextClass, "getClassLoader", "()Ljava/lang/ClassLoader;");
	if (getClassLoader == NULL) {
		*errorMessage = diary_take_exception_message(env);
		if (*errorMessage == NULL) {
			*errorMessage = strdup("context.getClassLoader not found");
		}
		goto out;
	}
	classLoader = (*env)->CallObjectMethod(env, ctxObj, getClassLoader);
	loaderClass = (*env)->FindClass(env, "java/lang/ClassLoader");
	jmethodID loadClass = (*env)->GetMethodID(env, loaderClass, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;");
	if (loadClass == NULL) {
		*errorMessage = diary_take_exception_message(env);
		if (*errorMessage == NULL) {
			*errorMessage = strdup("ClassLoader.loadClass not found");
		}
		goto out;
	}
	className = (*env)->NewStringUTF(env, "com/openhealthsuite/diary/ExportHelper");
	helper = (jclass)(*env)->CallObjectMethod(env, classLoader, loadClass, className);
	if (helper == NULL) {
		*errorMessage = diary_take_exception_message(env);
		if (*errorMessage == NULL) {
			*errorMessage = strdup("ExportHelper class not found");
		}
		goto out;
	}

	jmethodID save = (*env)->GetStaticMethodID(env, helper, "saveToDownloads", "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;");
	if (save == NULL) {
		*errorMessage = diary_take_exception_message(env);
		if (*errorMessage == NULL) {
			*errorMessage = strdup("ExportHelper.saveToDownloads not found");
		}
		goto out;
	}

	jsrc = (*env)->NewStringUTF(env, srcPath);
	jname = (*env)->NewStringUTF(env, displayName);
	jmime = (*env)->NewStringUTF(env, mimeType);
	jresult = (jstring)(*env)->CallStaticObjectMethod(env, helper, save, (jobject)ctxPtr, jsrc, jname, jmime);

	if ((*env)->ExceptionCheck(env)) {
		*errorMessage = diary_take_exception_message(env);
		if (*errorMessage == NULL) {
			*errorMessage = strdup("the export helper threw an exception");
		}
		goto out;
	}
	if (jresult == NULL) {
		*errorMessage = strdup("the export helper returned nothing");
		goto out;
	}

	const char *utf = (*env)->GetStringUTFChars(env, jresult, NULL);
	if (utf == NULL) {
		*errorMessage = strdup("could not read the export result");
		goto out;
	}
	result = strdup(utf);
	(*env)->ReleaseStringUTFChars(env, jresult, utf);

out:
	if (className != NULL) {
		(*env)->DeleteLocalRef(env, className);
	}
	if (loaderClass != NULL) {
		(*env)->DeleteLocalRef(env, loaderClass);
	}
	if (classLoader != NULL) {
		(*env)->DeleteLocalRef(env, classLoader);
	}
	if (contextClass != NULL) {
		(*env)->DeleteLocalRef(env, contextClass);
	}
	if (jsrc != NULL) {
		(*env)->DeleteLocalRef(env, jsrc);
	}
	if (jname != NULL) {
		(*env)->DeleteLocalRef(env, jname);
	}
	if (jmime != NULL) {
		(*env)->DeleteLocalRef(env, jmime);
	}
	if (jresult != NULL) {
		(*env)->DeleteLocalRef(env, jresult);
	}
	if (helper != NULL) {
		(*env)->DeleteLocalRef(env, helper);
	}
	if (attached) {
		(*vm)->DetachCurrentThread(vm);
	}
	return result;
}
*/
import "C"

import (
	"errors"
	"runtime"
	"unsafe"

	gioapp "gioui.org/app"
)

func DefaultSink() Sink {
	return androidSink{}
}

type androidSink struct{}

func (androidSink) Save(srcPath, displayName, mimeType string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	csrc := C.CString(srcPath)
	defer C.free(unsafe.Pointer(csrc))
	cname := C.CString(displayName)
	defer C.free(unsafe.Pointer(cname))
	cmime := C.CString(mimeType)
	defer C.free(unsafe.Pointer(cmime))

	var errorMessage *C.char
	cresult := C.diary_export_save(C.jlong(gioapp.JavaVM()), C.jlong(gioapp.AppContext()), csrc, cname, cmime, &errorMessage)
	if cresult == nil {
		message := "the export failed"
		if errorMessage != nil {
			message = C.GoString(errorMessage)
			C.free(unsafe.Pointer(errorMessage))
		}
		return "", errors.New(message)
	}
	defer C.free(unsafe.Pointer(cresult))
	return "Downloads/" + C.GoString(cresult), nil
}
