//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestShiftOnlyHotKeysRegisterAndRelease(t *testing.T) {
	for _, test := range []struct {
		key string
		vk  uint32
	}{
		{"Shift+Space", 0x20},
		{"Shift+Enter", 0x0D},
		{"Shift+A", 'A'},
	} {
		t.Run(test.key, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			var queue [16]uintptr
			peekMessagePanel.Call(uintptr(unsafe.Pointer(&queue[0])), 0, 0, 0, 0)
			const id, duplicateID = 1623, 1624
			register := func(hotKeyID uintptr) (bool, error) {
				result, _, err := registerHotKeyProc.Call(0, hotKeyID, modShift|modNoRepeat, uintptr(test.vk))
				return result != 0, err
			}
			if ok, err := register(id); !ok {
				if err == syscall.Errno(errHotKeyAlreadyRegistered) {
					t.Skipf("%s is already registered on this desktop", test.key)
				}
				t.Fatalf("RegisterHotKey(%s): %v", test.key, err)
			}
			defer unregisterHotKeyProc.Call(0, id)
			if ok, err := register(duplicateID); ok || err != syscall.Errno(errHotKeyAlreadyRegistered) {
				if ok {
					unregisterHotKeyProc.Call(0, duplicateID)
				}
				t.Fatalf("duplicate %s registration = %v, %v; want occupied", test.key, ok, err)
			}
			if ok, _, err := unregisterHotKeyProc.Call(0, id); ok == 0 {
				t.Fatalf("UnregisterHotKey(%s): %v", test.key, err)
			}
			if ok, err := register(id); !ok {
				t.Fatalf("RegisterHotKey(%s) after release: %v", test.key, err)
			}
		})
	}
}
