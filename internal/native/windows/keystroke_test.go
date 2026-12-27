//go:build windows

package windows

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unsafe"
)

func TestPasteInputLayout(t *testing.T) {
	buf := pasteInputs()
	size := inputSize()
	if size != 40 && size != 28 {
		t.Fatalf("unexpected INPUT size %d", size)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 && size != 40 {
		t.Fatalf("64-bit INPUT size = %d, want 40", size)
	}
	if len(buf) != size*4 {
		t.Fatalf("paste inputs length = %d, want %d", len(buf), size*4)
	}
	unionOffset := 4
	if size == 40 {
		unionOffset = 8
	}
	want := []struct {
		vk    uint16
		flags uint32
	}{
		{vkControl, 0},
		{vkV, 0},
		{vkV, keyeventfKeyUp},
		{vkControl, keyeventfKeyUp},
	}
	for i, event := range want {
		record := buf[i*size : (i+1)*size]
		if typ := binary.LittleEndian.Uint32(record[0:4]); typ != inputKeyboard {
			t.Fatalf("event %d type = %d, want %d", i, typ, inputKeyboard)
		}
		if vk := binary.LittleEndian.Uint16(record[unionOffset : unionOffset+2]); vk != event.vk {
			t.Fatalf("event %d vk = %#x, want %#x", i, vk, event.vk)
		}
		if flags := binary.LittleEndian.Uint32(record[unionOffset+4 : unionOffset+8]); flags != event.flags {
			t.Fatalf("event %d flags = %#x, want %#x", i, flags, event.flags)
		}
	}
}

// TestSendPasteLive is opt-in because it injects a real Ctrl+V into whichever
// window is focused. Only run it with a disposable text field focused.
func TestSendPasteLive(t *testing.T) {
	if os.Getenv("ECOPASTE_KEYSTROKE_LIVE_TEST") != "1" {
		t.Skip("set ECOPASTE_KEYSTROKE_LIVE_TEST=1 with a disposable text field focused")
	}
	id, _ := ForegroundApp()
	lower := strings.ToLower(id)
	if !strings.Contains(lower, "pwsh") && !strings.Contains(lower, "powershell") {
		t.Skipf("foreground app %q is not the test host", id)
	}
	if err := SendPaste(); err != nil {
		t.Fatalf("SendPaste: %v", err)
	}
}
