//go:build windows

package windows

import "testing"

func TestParsePanelHotKey(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  PanelHotKey
		ok    bool
	}{
		{name: "standalone function key", input: "f1", want: PanelHotKey{VirtualKey: 0x70}, ok: true},
		{name: "high function key", input: "F12", want: PanelHotKey{VirtualKey: 0x7B}, ok: true},
		{name: "ctrl alt letter", input: "control+alt+k", want: PanelHotKey{Modifiers: panelModCtrl | panelModAlt, VirtualKey: 'K'}, ok: true},
		{name: "shift digit", input: "control+shift+0", want: PanelHotKey{Modifiers: panelModCtrl | panelModShift, VirtualKey: '0'}, ok: true},
		{name: "shift only letter", input: "shift+a", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: 'A'}, ok: true},
		{name: "shift only digit", input: "shift+1", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: '1'}, ok: true},
		{name: "shift only space", input: "shift+space", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: 0x20}, ok: true},
		{name: "shift only enter", input: "shift+enter", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: 0x0D}, ok: true},
		{name: "shift only punctuation", input: "shift+;", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: 0xBA}, ok: true},
		{name: "shift only numpad", input: "shift+numpadadd", want: PanelHotKey{Modifiers: panelModShift, VirtualKey: 0x6B}, ok: true},
		{name: "space", input: "alt+space", want: PanelHotKey{Modifiers: panelModAlt, VirtualKey: 0x20}, ok: true},
		{name: "arrow", input: "control+up", want: PanelHotKey{Modifiers: panelModCtrl, VirtualKey: 0x26}, ok: true},
		{name: "arrow alias", input: "control+arrowup", want: PanelHotKey{Modifiers: panelModCtrl, VirtualKey: 0x26}, ok: true},
		{name: "escape", input: "alt+escape", want: PanelHotKey{Modifiers: panelModAlt, VirtualKey: 0x1B}, ok: true},
		{name: "punctuation", input: "alt+;", want: PanelHotKey{Modifiers: panelModAlt, VirtualKey: 0xBA}, ok: true},
		{name: "plus alias", input: "alt+plus", want: PanelHotKey{Modifiers: panelModAlt, VirtualKey: 0xBB}, ok: true},
		{name: "literal plus", input: "control++", want: PanelHotKey{Modifiers: panelModCtrl, VirtualKey: 0x6B}, ok: true},
		{name: "command maps to meta", input: "command+alt+k", want: PanelHotKey{Modifiers: panelModWin | panelModAlt, VirtualKey: 'K'}, ok: true},
		{name: "numpad digit", input: "control+numpad0", want: PanelHotKey{Modifiers: panelModCtrl, VirtualKey: 0x60}, ok: true},
		{name: "numpad operator", input: "control+alt+numpadadd", want: PanelHotKey{Modifiers: panelModCtrl | panelModAlt, VirtualKey: 0x6B}, ok: true},
		{name: "empty", input: "", ok: false},
		{name: "missing key", input: "control+", ok: false},
		{name: "unknown key", input: "control+alt+unknown", ok: false},
		{name: "unknown modifier", input: "hyper+k", ok: false},
		{name: "function out of range", input: "f25", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := ParsePanelHotKey(test.input)
			if ok != test.ok || (ok && got != test.want) {
				t.Fatalf("ParsePanelHotKey(%q) = (%+v, %v), want (%+v, %v)", test.input, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestPanelFocusPassesThroughActiveHotKeysOnly(t *testing.T) {
	panel := &PanelFocus{}
	f1, _ := ParsePanelHotKey("f1")
	combo, _ := ParsePanelHotKey("ctrl+alt+k")
	shiftLetter, _ := ParsePanelHotKey("shift+a")
	shiftSpace, _ := ParsePanelHotKey("shift+space")
	hotKeys := []PanelHotKey{f1, combo, shiftLetter, shiftSpace}
	panel.SetPassThroughHotKeys(hotKeys)
	hotKeys[0] = PanelHotKey{VirtualKey: 0x71}

	tests := []struct {
		name string
		mods uint32
		vk   uint32
		want bool
	}{
		{name: "standalone f1", vk: 0x70, want: true},
		{name: "different function key", vk: 0x71, want: false},
		{name: "matching combo", mods: panelModCtrl | panelModAlt, vk: 'K', want: true},
		{name: "missing alt", mods: panelModCtrl, vk: 'K', want: false},
		{name: "extra shift", mods: panelModCtrl | panelModAlt | panelModShift, vk: 'K', want: false},
		{name: "different key", mods: panelModCtrl | panelModAlt, vk: 'J', want: false},
		{name: "shift only letter", mods: panelModShift, vk: 'A', want: true},
		{name: "shift only space", mods: panelModShift, vk: 0x20, want: true},
		{name: "unshifted letter", vk: 'A', want: false},
		{name: "shift letter extra ctrl", mods: panelModCtrl | panelModShift, vk: 'A', want: false},
		{name: "unbound shift letter", mods: panelModShift, vk: 'B', want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			panel.mods = test.mods
			if got := panel.passesThroughHotKey(test.vk); got != test.want {
				t.Fatalf("passesThroughHotKey(0x%X) with mods 0x%X = %v, want %v", test.vk, test.mods, got, test.want)
			}
		})
	}

	panel.SetPassThroughHotKeys([]PanelHotKey{{VirtualKey: 0x71}})
	panel.mods = 0
	if panel.passesThroughHotKey(0x70) {
		t.Fatal("old hotkey still passed through after replacement")
	}
	if !panel.passesThroughHotKey(0x71) {
		t.Fatal("replacement hotkey was not passed through")
	}
}
