package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestGlobalShortcutValuesAndLegacyEmpty(t *testing.T) {
	values := Default().Shortcuts.ShortcutValues(false)
	clipboard := values[shortcut.GlobalOpenClipboard]
	if clipboard.Binding != "Alt+C" || !clipboard.Enabled || clipboard.Custom {
		t.Fatalf("default global value = %+v", clipboard)
	}
	legacy := Shortcuts{OpenClipboard: ""}.ShortcutValues(false)[shortcut.GlobalOpenClipboard]
	if legacy.Binding != "Alt+C" || legacy.Enabled || legacy.Custom {
		t.Fatalf("legacy empty global = %+v", legacy)
	}
	custom := Shortcuts{OpenClipboard: "Alt+J", GlobalDisabled: map[string]bool{"openClipboard": true}}.ShortcutValues(false)[shortcut.GlobalOpenClipboard]
	if custom.Binding != "Alt+J" || custom.Enabled || !custom.Custom {
		t.Fatalf("disabled custom global = %+v", custom)
	}
}

func TestShortcutValuesKeepAppBindingWhileDisabled(t *testing.T) {
	values := Shortcuts{App: map[string]shortcut.Override{
		"copy": {Binding: "Command+Shift+C", Disabled: true},
	}}.ShortcutValues(true)
	if got := values["copy"]; got.Binding != "Command+Shift+C" || got.Enabled || !got.Custom {
		t.Fatalf("disabled custom copy = %+v", got)
	}
	if got := values["delete"]; got.Binding != "Backspace" || !got.Enabled || got.Custom {
		t.Fatalf("mac delete = %+v", got)
	}
	if len(values) != len(shortcut.Actions()) {
		t.Fatalf("values = %d, want %d", len(values), len(shortcut.Actions()))
	}
}

func TestGlobalShortcutDisablePersistsAndPrunes(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{
		"openClipboard":  "Alt+J",
		"globalDisabled": map[string]any{"openClipboard": true},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.ActiveGlobals(); len(got) != 1 || got[0] != "Alt+X" {
		t.Fatalf("active globals = %v", got)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{
		"globalDisabled": map[string]any{"openClipboard": false},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.ActiveGlobals(); len(got) != 2 || got[0] != "Alt+J" {
		t.Fatalf("re-enabled globals = %v", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "globalDisabled") {
		t.Fatalf("settings.json kept globalDisabled after re-enable: %s", data)
	}
}

func TestGlobalShortcutValidationAllowsDisabledDuplicates(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"globalDisabled": map[string]any{"openPreference": true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"openPreference": "Alt+C"}}); err != nil {
		t.Fatalf("disabled duplicate rejected: %v", err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"globalDisabled": map[string]any{"openPreference": false}}}); err == nil {
		t.Fatal("enabled duplicate accepted")
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"globalDisabled": map[string]any{"unknown": true}}}); err == nil {
		t.Fatal("unknown global action accepted")
	}
}
