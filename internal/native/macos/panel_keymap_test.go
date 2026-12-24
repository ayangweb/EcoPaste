//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func panelKeymapWith(overrides map[string]shortcut.AppOverride) panelKeymap {
	return newPanelKeymap(shortcut.AppBindings(overrides, true))
}

func TestKeymapDefaultBindingsMatchKeyPresses(t *testing.T) {
	km := defaultPanelKeymap()
	text := presentation.HistoryRow{ID: "a", Kind: "text"}
	cases := []struct {
		name  string
		key   uint16
		flags uint64
		row   presentation.HistoryRow
		want  string
	}{
		{"copy default", keyC, commandModifier, text, "copy"},
		{"plain c stays typing", keyC, 0, text, ""},
		{"paste default activates", keyV, commandModifier, text, "activate"},
		{"shortcut help", keyK, commandModifier, text, "shortcutHelp"},
		{"favorite", keyD, commandModifier, text, "toggleFavorite"},
		{"return activates", keyReturn, 0, text, "activate"},
		{"escape hides", keyEscape, 0, text, "hide"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action, handled := historyKeyActionWith(km, tc.key, tc.flags, tc.row)
			if handled != (tc.want != "") || action != tc.want {
				t.Errorf("historyKeyActionWith() = %q, %v; want %q", action, handled, tc.want)
			}
		})
	}
}

func TestKeymapCustomBindingReplacesDefault(t *testing.T) {
	km := panelKeymapWith(map[string]shortcut.AppOverride{
		"copy": {Binding: "Command+Shift+C"},
	})
	text := presentation.HistoryRow{ID: "a", Kind: "text"}
	if action, handled := historyKeyActionWith(km, keyC, commandModifier|shiftModifier, text); !handled || action != "copy" {
		t.Fatalf("custom combo = %q, %v", action, handled)
	}
	if action, handled := historyKeyActionWith(km, keyC, commandModifier, text); handled {
		t.Fatalf("old combo still handled: %q", action)
	}
	// Paste still honors its own binding, and the format-preserving alias
	// only stays active while paste keeps its default.
	if action, handled := historyKeyActionWith(km, keyV, commandModifier|alternateModifier, text); !handled || action != "activate" {
		t.Fatalf("option-command-V alias = %q, %v", action, handled)
	}
}

func TestKeymapDisabledActionsStopResponding(t *testing.T) {
	km := panelKeymapWith(map[string]shortcut.AppOverride{
		"activate": {Disabled: true},
		"preview":  {Disabled: true},
		"delete":   {Disabled: true},
		"pasteNth": {Disabled: true},
		"paste":    {Disabled: true},
		"open":     {Disabled: true},
	})
	text := presentation.HistoryRow{ID: "a", Kind: "text"}
	url := presentation.HistoryRow{ID: "b", Kind: "text", SubKind: "url"}
	for name, check := range map[string]func() (string, bool){
		"return":        func() (string, bool) { return historyKeyActionWith(km, keyReturn, 0, text) },
		"keypad enter":  func() (string, bool) { return historyKeyActionWith(km, keyEnter, 0, text) },
		"space":         func() (string, bool) { return historyKeyActionWith(km, keySpace, 0, text) },
		"backspace":     func() (string, bool) { return historyKeyActionWith(km, keyDelete, 0, text) },
		"forward del":   func() (string, bool) { return historyKeyActionWith(km, keyForwardDelete, 0, text) },
		"command V":     func() (string, bool) { return historyKeyActionWith(km, keyV, commandModifier, text) },
		"command O":     func() (string, bool) { return historyKeyActionWith(km, keyO, commandModifier, url) },
		"search return": func() (string, bool) { return searchModeKeyActionWith(km, keyReturn, 0, false) },
		"search delete": func() (string, bool) { return searchModeKeyActionWith(km, keyDelete, 0, true) },
		"preview keys":  func() (string, bool) { return previewKeyActionWith(km, keySpace, 0, text) },
	} {
		if action, handled := check(); handled {
			t.Errorf("disabled %s still handled as %q", name, action)
		}
	}
	if km.pasteNthDigit(key1, commandModifier) {
		t.Error("disabled pasteNth still matched Command+1")
	}
	// Escape and navigation stay fixed regardless of settings.
	if action, handled := historyKeyActionWith(km, keyEscape, 0, text); !handled || action != "hide" {
		t.Errorf("escape = %q, %v", action, handled)
	}
}

func TestKeymapCustomPasteAndPasteNthFamily(t *testing.T) {
	km := panelKeymapWith(map[string]shortcut.AppOverride{"paste": {Binding: "Command+E"}})
	text := presentation.HistoryRow{Kind: "text"}
	if action, handled := historyKeyActionWith(km, keyE, commandModifier, text); !handled || action != "activate" {
		t.Fatalf("custom paste = %q, %v", action, handled)
	}
	if _, handled := historyKeyActionWith(km, keyV, commandModifier, text); handled {
		t.Fatal("Command+V still activates after paste moved")
	}
	if _, handled := historyKeyActionWith(km, keyV, commandModifier|alternateModifier, text); handled {
		t.Fatal("format-preserving alias must drop once paste is customized")
	}
	if !km.pasteNthDigit(key1, commandModifier) || !km.pasteNthDigit(key0, commandModifier) {
		t.Fatal("pasteNth family did not match default digits")
	}
	if km.pasteNthDigit(key1, commandModifier|shiftModifier) {
		t.Fatal("pasteNth matched with an extra modifier")
	}
	if km.pasteNthDigit(keyF, commandModifier) {
		t.Fatal("pasteNth matched a non-digit")
	}
}

func TestKeymapOpenAndCopyPlainRowRules(t *testing.T) {
	km := defaultPanelKeymap()
	files := presentation.HistoryRow{Kind: "files"}
	if action, handled := historyKeyActionWith(km, keyO, commandModifier, files); !handled || action != "reveal" {
		t.Fatalf("open files = %q, %v", action, handled)
	}
	if _, handled := historyKeyActionWith(km, keyO, commandModifier, presentation.HistoryRow{Kind: "text"}); handled {
		t.Fatal("open plain text was handled")
	}
}

func TestContextMenuAcceleratorHonorsKeymap(t *testing.T) {
	km := panelKeymapWith(map[string]shortcut.AppOverride{
		"copy":     {Binding: "Command+Shift+C"},
		"favorite": {Disabled: true},
	})
	key, modifiers := contextMenuAcceleratorWith(km, "menuCopy:")
	if key != "c" || modifiers != commandModifier|shiftModifier {
		t.Fatalf("custom menu accelerator = %q %d", key, modifiers)
	}
	if key, _ := contextMenuAcceleratorWith(km, "menuFavorite:"); key != "" {
		t.Fatalf("disabled action still shows accelerator %q", key)
	}
	if key, modifiers := contextMenuAcceleratorWith(km, "menuPaste:"); key != keyEquivalentReturn || modifiers != 0 {
		t.Fatalf("default paste accelerator = %q %d", key, modifiers)
	}
}

func TestShortcutHelpReflectsKeymap(t *testing.T) {
	km := panelKeymapWith(map[string]shortcut.AppOverride{
		"copy":   {Binding: "Command+Shift+C"},
		"delete": {Disabled: true},
	})
	items := shortcutHelpItemsWith(km)
	if got := items[3].Keys; got != "⌘⇧ C" {
		t.Errorf("custom copy glyphs = %q", got)
	}
	if got := items[8].Keys; got == "" || got == "⌫" {
		t.Errorf("disabled delete glyphs = %q", got)
	}
	if got := pasteNthGlyphs(km.binding("pasteNth")); got != "⌘1–0" {
		t.Errorf("pasteNth glyphs = %q", got)
	}
	if got := appShortcutGlyphs(""); got == "" || got == "⌘ C" {
		t.Errorf("disabled glyphs = %q", got)
	}
}

func TestNewPanelKeymapFallsBackToDefaults(t *testing.T) {
	km := newPanelKeymap(nil)
	if got := km.binding("copy"); got != "Command+C" {
		t.Fatalf("nil bindings copy = %q", got)
	}
	var empty panelKeymap
	if got := empty.binding("paste"); got != "Command+V" {
		t.Fatalf("nil keymap paste = %q", got)
	}
}
