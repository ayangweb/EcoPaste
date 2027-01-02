package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestShortcutCanonicalValidation(t *testing.T) {
	valid := []string{"Alt+C", "Command+Shift+K", "Control+Alt+Delete", "F5", "Alt+ArrowUp", "Shift+C", "Shift+Space", "Shift+Enter"}
	for _, value := range valid {
		if got, err := shortcut.Canonical(value, shortcut.ScopeGlobal); err != nil || got != value {
			t.Errorf("Canonical(%q) = %q, %v", value, got, err)
		}
	}
	invalid := []string{"C", "Space", "Hyper+C", "Alt+Nope", "Command+Shift+", ""}
	for _, value := range invalid {
		if _, err := shortcut.Canonical(value, shortcut.ScopeGlobal); err == nil {
			t.Errorf("Canonical(%q) accepted an invalid shortcut", value)
		}
	}
}

func TestSettingsModelAppliesShortcutAndRejectsDuplicate(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	changed := 0
	model.onShortcutsChanged = func(string) error { changed++; return nil }
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; !got.Enabled || got.Keys != "Command+Shift+K" {
		t.Errorf("open clipboard = %+v", got)
	}
	if changed != 1 {
		t.Errorf("changed = %d", changed)
	}
	if err := model.Apply("shortcuts.openPreference", " command+shift+k "); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if err := model.Apply("shortcuts.openClipboard", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got.Enabled || got.Keys != "" {
		t.Errorf("cleared shortcut = %+v", got)
	}
}

func TestSettingsModelAppliesWindowShortcutSwitchAndCustomKey(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	changed := 0
	model.onChanged = func() { changed++ }
	model.onShortcutsChanged = func(string) error {
		t.Error("window shortcut edit re-registered global hotkeys")
		return nil
	}

	if err := model.Apply("shortcuts.window.paste", "Alt+J"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.Window.Paste; !got.Enabled || got.Keys != "Alt+J" {
		t.Fatalf("paste binding = %+v", got)
	}
	if err := model.Apply("shortcuts.window.delete.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.Window.Delete; got.Enabled || got.Keys != "Backspace" {
		t.Fatalf("disabled delete binding = %+v, want key retained", got)
	}
	if err := model.Apply("shortcuts.window.delete.enabled", true); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.Window.Delete; !got.Enabled || got.Keys != "Backspace" {
		t.Fatalf("re-enabled delete binding = %+v", got)
	}
	if changed != 3 {
		t.Fatalf("window change notifications = %d, want 3", changed)
	}

	if err := model.Apply("shortcuts.window.preview", "Alt+P"); err == nil || err.Error() != i18n.T(i18n.ShortcutFixed) {
		t.Fatalf("fixed preview edit = %v, want fixed message", err)
	}
	if err := model.Apply("shortcuts.window.paste", "Backspace"); err == nil || err.Error() != i18n.T(i18n.ShortcutInUse) {
		t.Fatalf("window conflict = %v, want in-use message", err)
	}
	if err := model.Apply("shortcuts.window.copy", ""); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.window.copy.enabled", true); err == nil || err.Error() != i18n.T(i18n.ShortcutMissingKey) {
		t.Fatalf("enabling cleared shortcut = %v, want missing-key message", err)
	}
}

func TestSettingsModelRollsBackShortcutWhenRebindFails(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	attempts := make([]string, 0, 2)
	model.onShortcutsChanged = func(changed string) error {
		if changed != "openClipboard" {
			t.Errorf("changed key = %q", changed)
		}
		current := store.Snapshot().Shortcuts.OpenClipboard
		attempts = append(attempts, current.Keys)
		if current.Keys == "Shift+Space" {
			return errors.New("快捷键已被占用")
		}
		return nil
	}
	before := store.Snapshot().Shortcuts.OpenClipboard
	if err := model.Apply("shortcuts.openClipboard", "Shift+Space"); err == nil {
		t.Fatal("rebind failure was ignored")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != before {
		t.Errorf("shortcut = %+v, want rollback to %+v", got, before)
	}
	if len(attempts) != 2 || attempts[0] != "Shift+Space" || attempts[1] != before.Keys {
		t.Errorf("rebind attempts = %v", attempts)
	}
}

func TestSettingsModelFailedShortcutKeepsNewerStoreChoice(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	attempts := 0
	model.onShortcutsChanged = func(string) error {
		attempts++
		if _, err := store.Update(map[string]any{"shortcuts": map[string]any{
			"openClipboard": "Alt+V",
		}}); err != nil {
			t.Fatal(err)
		}
		return errors.New("registration superseded")
	}
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err == nil {
		t.Fatal("superseded registration was accepted")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got.Keys != "Alt+V" {
		t.Fatalf("rollback overwrote the newer store choice: %+v", got)
	}
	if attempts != 1 {
		t.Fatalf("stale rollback registered another binding: %d attempts", attempts)
	}
}
