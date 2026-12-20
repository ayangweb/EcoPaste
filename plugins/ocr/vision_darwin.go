//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Vision -framework Foundation
#include <stdlib.h>
#include "vision_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// nativeAvailable reports whether the host build includes Apple Vision OCR.
func nativeAvailable() bool { return true }

// recognizeNative runs Apple's Vision text recognition on the image file.
func recognizeNative(path, languages string) (string, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	cLanguages := C.CString(languages)
	defer C.free(unsafe.Pointer(cLanguages))
	var cError *C.char
	result := C.ecopaste_ocr_recognize(cPath, cLanguages, &cError)
	if result == nil {
		message := "Vision OCR failed"
		if cError != nil {
			message = C.GoString(cError)
			C.free(unsafe.Pointer(cError))
		}
		return "", errors.New(message)
	}
	defer C.free(unsafe.Pointer(result))
	return C.GoString(result), nil
}
