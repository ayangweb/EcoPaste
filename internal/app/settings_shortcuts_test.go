package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestNormalizeShortcut(t *testing.T) {
	valid := []string{"Alt+C", "Command+Shift+K", "Control+Alt+Delete", "F5", "Alt+ArrowUp"}
	for _, value := range valid {
		if got, err := normalizeShortcut(value); err != nil || got != value {
			t.Errorf("normalizeShortcut(%q) = %q, %v", value, got, err)
		}
	}
	invalid := []string{"C", "Shift+C", "Hyper+C", "Alt+Nope", "Command+Shift+"}
	for _, value := range invalid {
		if _, err := normalizeShortcut(value); err == nil {
			t.Errorf("normalizeShortcut(%q) accepted an invalid shortcut", value)
		}
	}
	if got, err := normalizeShortcut("  "); err != nil || got != "" {
		t.Errorf("empty shortcut = %q, %v", got, err)
	}
}

func TestSettingsModelAppliesGlobalShortcutLifecycle(t *testing.T) {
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
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Command+Shift+K" {
		t.Errorf("open clipboard = %q", got)
	}
	if changed != 1 {
		t.Errorf("changed = %d", changed)
	}
	if err := model.Apply("shortcuts.openPreference", " command+shift+k "); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	// Clearing a binding restores the default rather than leaving it empty.
	if err := model.Apply("shortcuts.openClipboard", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Alt+C" {
		t.Errorf("reset shortcut = %q", got)
	}
	// Disabling keeps the stored binding; editing while off keeps it off.
	if err := model.Apply("shortcuts.openClipboard", "Alt+J"); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.openClipboard.enabled", false); err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot().Shortcuts
	if got.OpenClipboard != "Alt+J" || !got.GlobalDisabled["openClipboard"] {
		t.Fatalf("disabled global = %+v", got)
	}
	if active := got.ActiveGlobals(); len(active) != 1 || active[0] != "Alt+X" {
		t.Fatalf("active globals = %v", active)
	}
	if err := model.Apply("shortcuts.openClipboard", "Alt+K"); err != nil {
		t.Fatal(err)
	}
	got = store.Snapshot().Shortcuts
	if got.OpenClipboard != "Alt+K" || !got.GlobalDisabled["openClipboard"] {
		t.Fatalf("edit while disabled = %+v", got)
	}
	if err := model.Apply("shortcuts.openClipboard.enabled", true); err != nil {
		t.Fatal(err)
	}
	got = store.Snapshot().Shortcuts
	if got.OpenClipboard != "Alt+K" || got.GlobalDisabled["openClipboard"] {
		t.Fatalf("enabled global = %+v", got)
	}
	if err := model.Apply("shortcuts.openClipboard.reset", true); err != nil {
		t.Fatal(err)
	}
	got = store.Snapshot().Shortcuts
	if got.OpenClipboard != "Alt+C" || got.GlobalDisabled["openClipboard"] {
		t.Fatalf("global reset = %+v", got)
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
		attempts = append(attempts, current)
		if current == "Command+Shift+K" {
			return errors.New("快捷键已被占用")
		}
		return nil
	}
	before := store.Snapshot().Shortcuts.OpenClipboard
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err == nil {
		t.Fatal("rebind failure was ignored")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != before {
		t.Errorf("shortcut = %q, want rollback to %q", got, before)
	}
	if len(attempts) != 2 || attempts[0] != "Command+Shift+K" || attempts[1] != before {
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
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Alt+V" {
		t.Fatalf("rollback overwrote the newer store choice: %q", got)
	}
	if attempts != 1 {
		t.Fatalf("stale rollback registered another binding: %d attempts", attempts)
	}
}

func TestSettingsModelAppliesInAppShortcutOverrides(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	changed := 0
	model.onChanged = func() { changed++ }

	if err := model.Apply("shortcuts.app.copy", "Command+Shift+C"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["copy"].Binding; got != "Command+Shift+C" {
		t.Fatalf("copy override = %q", got)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	// Recording the platform default again removes the stored override.
	if err := model.Apply("shortcuts.app.copy", "Command+C"); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Snapshot().Shortcuts.App["copy"]; ok {
		t.Fatal("default binding was stored as an override")
	}
	// The switch turns an action off without discarding its custom binding.
	if err := model.Apply("shortcuts.app.copy", "Command+Shift+C"); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.app.copy.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["copy"]; !got.Disabled || got.Binding != "Command+Shift+C" {
		t.Fatalf("disabled copy override = %+v", got)
	}
	if binding := shortcut.AppBindings(store.Snapshot().Shortcuts.App, true)["copy"]; binding != "" {
		t.Fatalf("disabled copy still resolves to %q", binding)
	}
	if err := model.Apply("shortcuts.app.copy.enabled", true); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["copy"]; got.Disabled || got.Binding != "Command+Shift+C" {
		t.Fatalf("re-enabled copy override = %+v", got)
	}
	if err := model.Apply("shortcuts.app.copy.reset", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Snapshot().Shortcuts.App["copy"]; ok {
		t.Fatal("reset copy kept its override")
	}

	// Fixed actions can only be toggled or reset, never bound.
	if err := model.Apply("shortcuts.app.activate", "Command+E"); err == nil {
		t.Fatal("fixed action binding accepted")
	}
	if err := model.Apply("shortcuts.app.activate.enabled", false); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.App["activate"]; !got.Disabled || got.Binding != "" {
		t.Fatalf("disabled activate override = %+v", got)
	}
	if err := model.Apply("shortcuts.app.activate.reset", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Snapshot().Shortcuts.App["activate"]; ok {
		t.Fatal("reset fixed action kept its override")
	}

	// Conflicts with another enabled in-app action or global shortcut fail.
	if err := model.Apply("shortcuts.app.copy", "Command+D"); err == nil {
		t.Fatal("duplicate copy/favorite shortcut was accepted")
	}
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.app.copy", "Command+Shift+K"); err == nil {
		t.Fatal("in-app shortcut shadowing a global one was accepted")
	}
	// A disabled global no longer blocks an in-app binding, and turning it
	// back on must report the collision instead of silently shadowing it.
	if err := model.Apply("shortcuts.openClipboard.reset", true); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.openClipboard.enabled", false); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("shortcuts.app.copy", "Alt+C"); err != nil {
		t.Fatalf("disabled global blocked in-app binding: %v", err)
	}
	if err := model.Apply("shortcuts.openClipboard.enabled", true); err == nil {
		t.Fatal("re-enabling global shadowed by in-app shortcut was accepted")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Alt+C" {
		t.Fatalf("rejected enable changed stored binding: %q", got)
	}
	if got := store.Snapshot().Shortcuts.GlobalDisabled["openClipboard"]; !got {
		t.Fatal("rejected enable turned the global shortcut on")
	}
}
