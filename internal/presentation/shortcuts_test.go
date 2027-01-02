package presentation

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestShortcutInUseScopesFixedKeysAndAliases(t *testing.T) {
	items := BuildSettingsShortcuts(settings.Default().Shortcuts)
	checks := []struct {
		path  string
		value string
		want  bool
	}{
		{path: "shortcuts.openClipboard", value: "Alt+X", want: true},
		{path: "shortcuts.window.copy", value: "Alt+X", want: false},
		{path: "shortcuts.window.copy", value: shortcut.Primary("Alt+C"), want: true},
		{path: "shortcuts.window.copy", value: "Backspace", want: true},
		{path: "shortcuts.window.copy", value: "Delete", want: true},
		{path: "shortcuts.window.copy", value: "ArrowDown", want: true},
		{path: "shortcuts.window.copy", value: "ArrowLeft", want: true},
		{path: "shortcuts.window.copy", value: "ArrowRight", want: true},
		{path: "shortcuts.window.copy", value: shortcut.Primary("ArrowDown"), want: true},
		{path: "shortcuts.window.copy", value: "Home", want: true},
		{path: "shortcuts.window.copy", value: shortcut.Primary("ArrowUp"), want: true},
		{path: "shortcuts.window.copy", value: "End", want: true},
		{path: "shortcuts.window.copy", value: "PageUp", want: true},
		{path: "shortcuts.window.copy", value: "PageDown", want: true},
		{path: "shortcuts.window.copy", value: "Space", want: true},
		{path: "shortcuts.window.copy", value: shortcut.Primary("1"), want: true},
		{path: "shortcuts.window.copy", value: shortcut.Primary("Shift+1"), want: false},
		{path: "shortcuts.window.copy", value: "", want: false},
	}
	for _, tc := range checks {
		if got := ShortcutInUse(items, tc.path, tc.value); got != tc.want {
			t.Errorf("ShortcutInUse(%q, %q) = %v, want %v", tc.path, tc.value, got, tc.want)
		}
	}

	custom := settings.Default().Shortcuts
	custom.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+D"}
	custom.Window.MoveUp = settings.ShortcutBinding{Enabled: true, Keys: "W"}
	custom.Window.PreviousCollection = settings.ShortcutBinding{Enabled: true, Keys: "A"}
	customItems := BuildSettingsShortcuts(custom)
	if !ShortcutInUse(customItems, "shortcuts.window.copy", "Alt+D") {
		t.Error("custom delete key not reported as in use")
	}
	if ShortcutInUse(customItems, "shortcuts.window.copy", "Backspace") {
		t.Error("old Delete alias still reserved after customizing Delete")
	}
	if ShortcutInUse(customItems, "shortcuts.window.copy", "ArrowUp") {
		t.Error("replaced MoveUp default still reserved after customizing it")
	}
	if !ShortcutInUse(customItems, "shortcuts.window.copy", "W") || !ShortcutInUse(customItems, "shortcuts.window.copy", "a") {
		t.Error("custom navigation letters not reported as in use")
	}
	if ShortcutInUse(items, "shortcuts.window.copy", "W") {
		t.Error("unassigned bare letter reported as in use")
	}
}

func TestPanelShortcutsFromSettingsReflectsSwitches(t *testing.T) {
	defaults := DefaultPanelShortcuts()
	if defaults.IsZero() || !defaults.PasteEnabled || defaults.Paste != "Enter" || !defaults.DeleteEnabled || defaults.Delete != "Backspace" ||
		!defaults.CloseEnabled || !defaults.PreviewEnabled || !defaults.MoveUpEnabled || !defaults.MoveDownEnabled ||
		!defaults.JumpFirstEnabled || !defaults.JumpLastEnabled || !defaults.PageUpEnabled || !defaults.PageDownEnabled ||
		!defaults.PreviousCollectionEnabled || !defaults.NextCollectionEnabled ||
		defaults.MoveUp != "ArrowUp" || defaults.MoveDown != "ArrowDown" ||
		defaults.PreviousCollection != "ArrowLeft" || defaults.NextCollection != "ArrowRight" {
		t.Fatalf("defaults = %+v", defaults)
	}

	custom := settings.Default().Shortcuts
	custom.Window.Paste.Enabled = false
	custom.Window.Delete = settings.ShortcutBinding{Enabled: true, Keys: "Alt+D"}
	custom.Window.Copy = settings.ShortcutBinding{Enabled: false, Keys: shortcut.Primary("C")}
	custom.Window.Close = settings.ShortcutBinding{Enabled: false, Keys: "Esc"}
	custom.Window.MoveUp = settings.ShortcutBinding{Enabled: false, Keys: "W"}
	custom.Window.MoveDown = settings.ShortcutBinding{Enabled: true, Keys: "S"}
	custom.Window.PreviousCollection = settings.ShortcutBinding{Enabled: false, Keys: "Control+PageUp"}
	custom.Window.NextCollection = settings.ShortcutBinding{Enabled: false, Keys: "Control+PageDown"}
	custom.Window.JumpLast.Enabled = false
	custom.Window.MoveToGroup = settings.ShortcutBinding{Keys: "Alt+G"}
	got := PanelShortcutsFromSettings(custom)
	if got.PreviousCollectionEnabled || got.NextCollectionEnabled ||
		got.PreviousCollection != "Control+PageUp" || got.NextCollection != "Control+PageDown" {
		t.Errorf("disabled collection navigation did not follow settings: %+v", got)
	}
	if got.MoveUpEnabled || got.MoveUp != "W" || !got.MoveDownEnabled || got.MoveDown != "S" {
		t.Errorf("item navigation keys did not follow settings: up=%v/%q down=%v/%q", got.MoveUpEnabled, got.MoveUp, got.MoveDownEnabled, got.MoveDown)
	}
	if got.MoveToGroupEnabled || got.MoveToGroup != "Alt+G" {
		t.Errorf("move group = enabled %v keys %q, want disabled Alt+G", got.MoveToGroupEnabled, got.MoveToGroup)
	}
	if got.PasteEnabled || got.Paste != "Enter" {
		t.Errorf("paste = enabled %v keys %q, want disabled Enter", got.PasteEnabled, got.Paste)
	}
	if !got.DeleteEnabled || got.Delete != "Alt+D" {
		t.Errorf("delete = enabled %v keys %q, want Alt+D", got.DeleteEnabled, got.Delete)
	}
	if got.CopyEnabled || !got.CopyPlainEnabled {
		t.Errorf("copy enabled = %v/%v, want copy off and copy plain on", got.CopyEnabled, got.CopyPlainEnabled)
	}
	if got.CloseEnabled {
		t.Error("close should be disabled")
	}
	if got.PreviewEnabled != settings.Default().Shortcuts.Window.Preview.Enabled {
		t.Error("preview switch did not follow settings")
	}
	if got.MoveUpEnabled || got.JumpLastEnabled {
		t.Error("disabled navigation switches did not follow settings")
	}
	if !got.MoveDownEnabled || !got.JumpFirstEnabled || !got.PageUpEnabled || !got.PageDownEnabled {
		t.Error("enabled navigation switches did not stay enabled")
	}
}
