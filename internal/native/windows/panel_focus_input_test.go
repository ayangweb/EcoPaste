//go:build windows

package windows

import "testing"

func TestSpaceForwardsAsKeyNotChar(t *testing.T) {
	panel := &PanelFocus{}
	if panel.forwardsKeyAsChar(0x20) {
		t.Fatal("space must be forwarded as a key so NSGo's keymap can toggle the preview")
	}
	if isTextCandidateKey(0x20) {
		t.Fatal("space must not trigger the IME real-activation path")
	}
	for _, vk := range []uint32{'A', '1', 0xBA, 0xDC} {
		if !panel.forwardsKeyAsChar(vk) {
			t.Fatalf("text key 0x%X stopped using direct WM_CHAR forwarding", vk)
		}
	}
}

func TestShiftTextForwardsAsKeyOnlyForEligibleCommands(t *testing.T) {
	panel := &PanelFocus{mods: panelModShift}
	keys := []PanelHotKey{{Modifiers: panelModShift, VirtualKey: 'A'}}
	panel.SetCommandKeys(keys)
	keys[0].VirtualKey = 'B'
	if panel.forwardsKeyAsChar('A') {
		t.Fatal("eligible Shift+A command bypasses the panel keymap as WM_CHAR")
	}
	for _, vk := range []uint32{'B', '1', 0xBA, 0xDC} {
		if !panel.forwardsKeyAsChar(vk) {
			t.Fatalf("unbound Shift+0x%X no longer uses foreground-layout WM_CHAR forwarding", vk)
		}
	}
	panel.SetCommandKeys(nil)
	if !panel.forwardsKeyAsChar('A') {
		t.Fatal("Shift+A did not return to foreground-layout text after the editor claimed it")
	}
}

func TestShiftNumpadCommandsForwardAsKeysOnlyWhileEligible(t *testing.T) {
	for _, name := range []string{"numpad0", "numpad1", "numpad2", "numpad3", "numpad4", "numpad5", "numpad6", "numpad7", "numpad8", "numpad9",
		"numpadadd", "numpadsubtract", "numpadmultiply", "numpaddivide", "numpaddecimal"} {
		t.Run(name, func(t *testing.T) {
			key, ok := ParsePanelHotKey("shift+" + name)
			if !ok {
				t.Fatal("supported keypad command could not be parsed")
			}
			panel := &PanelFocus{mods: panelModShift}
			if !panel.forwardsKeyAsChar(key.VirtualKey) {
				t.Fatal("unbound keypad text bypasses the foreground layout")
			}
			panel.SetCommandKeys([]PanelHotKey{key})
			if panel.forwardsKeyAsChar(key.VirtualKey) {
				t.Fatal("eligible keypad command bypasses the panel keymap")
			}
			panel.mods = 0
			if !panel.forwardsKeyAsChar(key.VirtualKey) {
				t.Fatal("unshifted keypad text bypasses the foreground layout")
			}
			panel.mods = panelModShift
			panel.SetCommandKeys(nil)
			if !panel.forwardsKeyAsChar(key.VirtualKey) {
				t.Fatal("keypad command did not return to text forwarding after withdrawal")
			}
		})
	}
}
