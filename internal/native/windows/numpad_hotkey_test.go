//go:build windows

package windows

import "testing"

func TestParseNumpadHotKey(t *testing.T) {
	cases := []struct {
		key       string
		mods, vk  uint32
		supported bool
	}{
		{key: "control+alt+numpad0", mods: modControl | modAlt, vk: 0x60, supported: true},
		{key: "alt+numpad9", mods: modAlt, vk: 0x69, supported: true},
		{key: "shift+numpad0", mods: modShift, vk: 0x60, supported: true},
		{key: "shift+numpadadd", mods: modShift, vk: 0x6B, supported: true},
		{key: "shift+control+numpadmultiply", mods: modShift | modControl, vk: 0x6A, supported: true},
		{key: "alt+numpadadd", mods: modAlt, vk: 0x6B, supported: true},
		{key: "alt+numpadsubtract", mods: modAlt, vk: 0x6D, supported: true},
		{key: "alt+numpaddecimal", mods: modAlt, vk: 0x6E, supported: true},
		{key: "alt+numpaddivide", mods: modAlt, vk: 0x6F, supported: true},
		{key: "command+numpad5", mods: modWin, vk: 0x65, supported: true},
		{key: "alt+0"},
		{key: "alt+numpadenter"},
		{key: "hyper+numpad0"},
		{key: "numpad0"},
		{key: ""},
	}
	for _, tc := range cases {
		mods, vk, ok := parseNumpadHotKey(tc.key)
		if ok != tc.supported || (ok && (mods != tc.mods || vk != tc.vk)) {
			t.Errorf("parseNumpadHotKey(%q) = (%#x, %#x, %t), want (%#x, %#x, %t)",
				tc.key, mods, vk, ok, tc.mods, tc.vk, tc.supported)
		}
	}
}

func TestNumpadHotKeyUnsupportedDoesNotStartThread(t *testing.T) {
	h, state := RegisterNumpadHotKey("alt+0", func() { t.Fatal("unsupported hotkey fired") })
	if state != NumpadHotKeyUnsupported || h.State() != NumpadHotKeyUnsupported {
		t.Fatalf("state = %v, handle = %v, want unsupported", state, h.State())
	}
	h.Release()
}

func TestNumpadHotKeyReportsTakenAndReleases(t *testing.T) {
	const key = "control+alt+shift+numpad9"
	first, state := RegisterNumpadHotKey(key, func() {})
	if state == NumpadHotKeyTaken {
		t.Skip("test keypad shortcut is already registered on this desktop")
	}
	if state != NumpadHotKeyRegistered {
		t.Fatalf("first registration state = %v, want registered", state)
	}
	defer first.Release()

	second, state := RegisterNumpadHotKey(key, func() {})
	if state != NumpadHotKeyTaken || second.State() != NumpadHotKeyTaken {
		second.Release()
		t.Fatalf("duplicate registration state = %v, handle = %v, want taken", state, second.State())
	}
	second.Release()

	first.Release()
	third, state := RegisterNumpadHotKey(key, func() {})
	if state != NumpadHotKeyRegistered {
		t.Fatalf("registration after release state = %v, want registered", state)
	}
	third.Release()
}
