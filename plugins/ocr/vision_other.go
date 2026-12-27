//go:build !darwin || !cgo

package main

import "errors"

func nativeAvailable() bool { return false }

func recognizeNative(string, string) (string, error) {
	return "", errors.New("系统原生 OCR 仅在启用 cgo 的 macOS 构建中可用")
}
