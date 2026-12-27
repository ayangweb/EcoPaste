//go:build windows

package windows

import (
	"encoding/binary"
	"errors"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

var sendInputProc = user32.NewProc("SendInput")

const (
	inputKeyboard  = 1
	keyeventfKeyUp = 0x0002

	vkControl = 0x11
	vkV       = 0x56
)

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
