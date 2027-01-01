//go:build windows

package windows

import (
	"context"
	"encoding/binary"
	"errors"
	"time"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

var (
	sendInputProc        = user32.NewProc("SendInput")
	getAsyncKeyStateProc = user32.NewProc("GetAsyncKeyState")
)

const (
	inputKeyboard  = 1
	keyeventfKeyUp = 0x0002

	vkControl = 0x11
	vkV       = 0x56

	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
	vkLWin     = 0x5B
	vkRWin     = 0x5C

	modifierPollInterval   = 10 * time.Millisecond
	modifierReleaseTimeout = 600 * time.Millisecond
)

var pasteModifierKeys = [...]uintptr{vkLShift, vkRShift, vkLControl, vkRControl, vkLMenu, vkRMenu, vkLWin, vkRWin}

// ModifierKeysPressed reports whether a common shortcut modifier is held.
func ModifierKeysPressed() bool {
	for _, key := range pasteModifierKeys {
		result, _, _ := getAsyncKeyStateProc.Call(key)
		if int16(result) < 0 {
			return true
		}
	}
	return false
}

// WaitForModifiersReleased waits until the shortcut modifiers are released,
// with a bounded wait so a stuck key state cannot block the paste forever.
func WaitForModifiersReleased(ctx context.Context) error {
	deadline := time.NewTimer(modifierReleaseTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(modifierPollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ModifierKeysPressed() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-ticker.C:
		}
	}
}

// SendPaste injects Ctrl+V into the foreground application.
func SendPaste() error {
	inputs := pasteInputs()
	if len(inputs) == 0 {
		return i18n.Error(i18n.ErrorPasteEvent)
	}
	size := inputSize()
	count := len(inputs) / size
	result, _, _ := sendInputProc.Call(
		uintptr(count),
		uintptr(unsafe.Pointer(&inputs[0])),
		uintptr(size),
	)
	if int(result) != count {
		return errors.New(i18n.T(i18n.ErrorPasteEvent))
	}
	return nil
}

func inputSize() int {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		return 40
	}
	return 28
}

// pasteInputs builds Ctrl down, V down, V up, Ctrl up INPUT records.
func pasteInputs() []byte {
	events := []struct {
		vk    uint16
		flags uint32
	}{
		{vkControl, 0},
		{vkV, 0},
		{vkV, keyeventfKeyUp},
		{vkControl, keyeventfKeyUp},
	}
	size := inputSize()
	buf := make([]byte, size*len(events))
	unionOffset := 4
	if size == 40 {
		unionOffset = 8
	}
	for i, event := range events {
		record := buf[i*size : (i+1)*size]
		binary.LittleEndian.PutUint32(record[0:4], inputKeyboard)
		binary.LittleEndian.PutUint16(record[unionOffset:unionOffset+2], event.vk)
		binary.LittleEndian.PutUint32(record[unionOffset+4:unionOffset+8], event.flags)
	}
	return buf
}
