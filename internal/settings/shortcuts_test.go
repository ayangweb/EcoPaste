package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestShortcutBindingUnmarshalJSON(t *testing.T) {
	cases := []struct {
		name string
		data string
		want ShortcutBinding
	}{
		{name: "legacy string", data: `"Alt+C"`, want: ShortcutBinding{Enabled: true, Keys: "Alt+C"}},
		{name: "empty legacy string", data: `""`, want: ShortcutBinding{}},
		{name: "object", data: `{"enabled":false,"keys":"Alt+J"}`, want: ShortcutBinding{Keys: "Alt+J"}},
		{name: "null", data: `null`, want: ShortcutBinding{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got ShortcutBinding
			if err := json.Unmarshal([]byte(tc.data), &got); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if got != tc.want {
				t.Fatalf("binding = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestShortcutDefaultsCoverDefinitions(t *testing.T) {
	defaults := defaultShortcuts()
	for _, definition := range shortcut.Definitions() {
		binding := defaults.Binding(definition.Action)
		if binding.Enabled != (definition.DefaultKeys != "") || binding.Keys != definition.DefaultKeys {
			t.Errorf("%s default = %+v, want default keys %q", definition.Action, binding, definition.DefaultKeys)
		}
	}
}

func TestUnassignedMoveShortcutPreservesConfiguredBindings(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	keys := shortcut.Primary("Shift+M")
	data, err := json.Marshal(map[string]any{
		"appearance": map[string]any{"theme": ThemeDark},
		"shortcuts": map[string]any{"window": map[string]any{
			"copy": ShortcutBinding{Enabled: true, Keys: keys},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Snapshot()
	if got.Appearance.Theme != ThemeDark || got.Shortcuts.Window.Copy != (ShortcutBinding{Enabled: true, Keys: keys}) {
		t.Fatal("an omitted move shortcut reset configured settings")
	}
	if got.Shortcuts.Window.MoveToGroup != (ShortcutBinding{}) {
		t.Fatalf("omitted move shortcut = %+v, want unassigned", got.Shortcuts.Window.MoveToGroup)
	}
}

func TestParseShortcutPath(t *testing.T) {
	valid := []struct {
		path string
		want ShortcutTarget
	}{
		{path: "shortcuts.openClipboard", want: ShortcutTarget{Scope: shortcut.ScopeGlobal, Action: shortcut.OpenClipboard}},
		{path: "shortcuts.openPreference.enabled", want: ShortcutTarget{Scope: shortcut.ScopeGlobal, Action: shortcut.OpenPreference, Enabled: true}},
		{path: "shortcuts.window.delete", want: ShortcutTarget{Scope: shortcut.ScopeWindow, Action: shortcut.Delete}},
		{path: "shortcuts.window.preview.enabled", want: ShortcutTarget{Scope: shortcut.ScopeWindow, Action: shortcut.Preview, Enabled: true}},
		{path: "shortcuts.window.moveUp", want: ShortcutTarget{Scope: shortcut.ScopeWindow, Action: shortcut.MoveUp}},
		{path: "shortcuts.window.jumpLast.enabled", want: ShortcutTarget{Scope: shortcut.ScopeWindow, Action: shortcut.JumpLast, Enabled: true}},
		{path: "shortcuts.window.moveToGroup", want: ShortcutTarget{Scope: shortcut.ScopeWindow, Action: shortcut.MoveToGroup}},
	}
	for _, tc := range valid {
		got, ok := ParseShortcutPath(tc.path)
		if !ok || got != tc.want {
			t.Errorf("ParseShortcutPath(%q) = %+v, %v; want %+v", tc.path, got, ok, tc.want)
		}
	}
	for _, path := range []string{
		"shortcuts", "shortcuts.paste", "shortcuts.window.openClipboard", "shortcuts.openPreference.enabled.extra",
		"general.openClipboard", "shortcuts.window.",
	} {
		if _, ok := ParseShortcutPath(path); ok {
			t.Errorf("ParseShortcutPath(%q) accepted an invalid path", path)
		}
	}
}

func TestBuildShortcutChangeValidatesBindingsAndConflicts(t *testing.T) {
	current := Default()
	if change, err := BuildShortcutChange(current, "shortcuts.window.delete", "Alt+D"); err != nil {
		t.Fatalf("custom delete: %v", err)
	} else if got := change.Next.Window.Delete; !got.Enabled || got.Keys != "Alt+D" {
		t.Fatalf("custom delete next = %+v", got)
	}
	if change, err := BuildShortcutChange(current, "shortcuts.window.delete.enabled", false); err != nil {
		t.Fatalf("disable delete: %v", err)
	} else if got := change.Next.Window.Delete; got.Enabled || got.Keys != "Backspace" {
		t.Fatalf("disabled delete next = %+v, want disabled Backspace", got)
	}

	disabled := Default()
	disabled.Shortcuts.Window.Delete.Enabled = false
	change, err := BuildShortcutChange(disabled, "shortcuts.window.delete.enabled", true)
	if err != nil || !change.Next.Window.Delete.Enabled {
		t.Fatalf("re-enable delete = %+v, %v", change.Next.Window.Delete, err)
	}

	cleared, err := BuildShortcutChange(current, "shortcuts.window.copy", "")
	if err != nil {
		t.Fatalf("clear copy: %v", err)
	}
	if got := cleared.Next.Window.Copy; got.Enabled || got.Keys != "" {
		t.Fatalf("cleared copy = %+v, want disabled empty binding", got)
	}
	clearedSettings := current
	clearedSettings.Shortcuts.Window.Copy = cleared.Next.Window.Copy
	if _, err := BuildShortcutChange(clearedSettings, "shortcuts.window.copy.enabled", true); !errors.Is(err, shortcut.ErrMissingKey) {
		t.Fatalf("enabling cleared copy error = %v, want ErrMissingKey", err)
	}

	if _, err := BuildShortcutChange(current, "shortcuts.window.preview", "Alt+P"); !errors.Is(err, shortcut.ErrNotCustomizable) {
		t.Fatalf("fixed preview edit error = %v, want ErrNotCustomizable", err)
	}
	if change, err := BuildShortcutChange(current, "shortcuts.window.moveUp.enabled", false); err != nil {
		t.Fatalf("disable move up: %v", err)
	} else if change.Next.Window.MoveUp.Enabled {
		t.Fatalf("disabled move up next = %+v", change.Next.Window.MoveUp)
	}
	if change, err := BuildShortcutChange(current, "shortcuts.window.moveUp", "Alt+P"); err != nil {
		t.Fatalf("custom move up: %v", err)
	} else if got := change.Next.Window.MoveUp; !got.Enabled || got.Keys != "Alt+P" {
		t.Fatalf("custom move up next = %+v", got)
	}
	if change, err := BuildShortcutChange(current, "shortcuts.window.moveUp", "W"); err != nil {
		t.Fatalf("standalone move up letter: %v", err)
	} else if got := change.Next.Window.MoveUp; !got.Enabled || got.Keys != "W" {
		t.Fatalf("standalone move up next = %+v", got)
	}
	if _, err := BuildShortcutChange(current, "shortcuts.openClipboard", "C"); !errors.Is(err, shortcut.ErrMissingModifier) {
		t.Fatalf("global bare key error = %v, want ErrMissingModifier", err)
	}

	custom := Default()
	custom.Shortcuts.Window.Delete = ShortcutBinding{Enabled: true, Keys: "Alt+D"}
	if _, err := BuildShortcutChange(custom, "shortcuts.window.copy", "Alt+D"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("copy conflict error = %v, want ErrConflict", err)
	}
	for _, value := range []string{"ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown", shortcut.Primary("ArrowUp"), shortcut.Primary("ArrowDown")} {
		if _, err := BuildShortcutChange(current, "shortcuts.window.copy", value); !errors.Is(err, shortcut.ErrConflict) {
			t.Errorf("assigning fixed navigation key %q error = %v, want ErrConflict", value, err)
		}
	}
	if _, err := BuildShortcutChange(current, "shortcuts.window.copy", "Delete"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("default delete alias conflict error = %v, want ErrConflict", err)
	}
}

func TestStorePersistsWindowShortcutChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	moveChange, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.moveToGroup", "Alt+G")
	if err != nil {
		t.Fatalf("custom move group: %v", err)
	}
	if _, err := store.Update(moveChange.Patch); err != nil {
		t.Fatalf("persist move group: %v", err)
	}
	moveEnable, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.moveToGroup.enabled", true)
	if err != nil {
		t.Fatalf("enable move group: %v", err)
	}
	if _, err := store.Update(moveEnable.Patch); err != nil {
		t.Fatalf("persist move group switch: %v", err)
	}
	change, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.delete", "Alt+D")
	if err != nil {
		t.Fatalf("BuildShortcutChange: %v", err)
	}
	if _, err := store.Update(change.Patch); err != nil {
		t.Fatalf("Update: %v", err)
	}
	change, err = BuildShortcutChange(store.Snapshot(), "shortcuts.window.delete.enabled", false)
	if err != nil {
		t.Fatalf("BuildShortcutChange disabled: %v", err)
	}
	if _, err := store.Update(change.Patch); err != nil {
		t.Fatalf("Update disabled: %v", err)
	}
	change, err = BuildShortcutChange(store.Snapshot(), "shortcuts.window.moveUp.enabled", false)
	if err != nil {
		t.Fatalf("BuildShortcutChange move up disabled: %v", err)
	}
	if _, err := store.Update(change.Patch); err != nil {
		t.Fatalf("Update move up disabled: %v", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := reopened.Snapshot().Shortcuts.Window.MoveToGroup; got != (ShortcutBinding{Enabled: true, Keys: "Alt+G"}) {
		t.Fatalf("persisted move group = %+v", got)
	}
	if got := reopened.Snapshot().Shortcuts.Window.Delete; got != (ShortcutBinding{Keys: "Alt+D"}) {
		t.Fatalf("persisted delete = %+v, want disabled Alt+D", got)
	}
	if got := reopened.Snapshot().Shortcuts.Window.Preview; got != (ShortcutBinding{Enabled: true, Keys: "Space"}) {
		t.Fatalf("unrelated preview changed = %+v", got)
	}
	if got := reopened.Snapshot().Shortcuts.Window.MoveUp; got != (ShortcutBinding{Enabled: false, Keys: "ArrowUp"}) {
		t.Fatalf("persisted move up = %+v, want disabled ArrowUp", got)
	}
}
