package shortcut

import (
	"reflect"
	"testing"
)

func TestAppBindingsResolvePlatformDefaults(t *testing.T) {
	mac := AppBindings(nil, true)
	if mac["paste"] != "Command+V" || mac["copy"] != "Command+C" || mac["copyPlain"] != "Command+Alt+C" {
		t.Fatalf("mac bindings = %v", mac)
	}
	if mac["delete"] != "Backspace" || mac["activate"] != "Enter" || mac["preview"] != "Space" {
		t.Fatalf("mac fixed bindings = %v", mac)
	}
	windows := AppBindings(nil, false)
	if windows["paste"] != "Control+V" || windows["delete"] != "Delete" || windows["shortcutHelp"] != "Control+K" {
		t.Fatalf("windows bindings = %v", windows)
	}
	if windows["pasteNth"] != "Control+1" || mac["pasteNth"] != "Command+1" {
		t.Fatalf("pasteNth bindings = %v / %v", mac["pasteNth"], windows["pasteNth"])
	}
}

func TestAppBindingsApplyOverrides(t *testing.T) {
	overrides := map[string]AppOverride{
		"copy":     {Binding: "Command+Shift+C"},
		"preview":  {Disabled: true},
		"pasteNth": {Disabled: true},
		"favorite": {Disabled: true},
		"newGroup": {},
	}
	bindings := AppBindings(overrides, true)
	if bindings["copy"] != "Command+Shift+C" {
		t.Fatalf("custom copy = %q", bindings["copy"])
	}
	if bindings["preview"] != "" || bindings["favorite"] != "" || bindings["pasteNth"] != "" {
		t.Fatalf("disabled actions kept bindings: %v", bindings)
	}
	if bindings["newGroup"] != "Command+N" {
		t.Fatalf("zero override should keep default, got %q", bindings["newGroup"])
	}
}

func TestNextAppOverrideLifecycle(t *testing.T) {
	var globals []string
	override, keep, err := NextAppOverride(nil, globals, "copy", "Command+Shift+C", true)
	if err != nil || !keep || override.Binding != "Command+Shift+C" {
		t.Fatalf("custom = %+v keep=%v err=%v", override, keep, err)
	}
	current := map[string]AppOverride{"copy": override}

	// Recording the default again drops the override.
	override, keep, err = NextAppOverride(current, globals, "copy", "command+c", true)
	if err != nil || keep || override != (AppOverride{}) {
		t.Fatalf("default reset = %+v keep=%v err=%v", override, keep, err)
	}

	// Clearing disables a customizable action.
	override, keep, err = NextAppOverride(current, globals, "copy", "", true)
	if err != nil || !keep || !override.Disabled || override.Binding != "" {
		t.Fatalf("clear = %+v keep=%v err=%v", override, keep, err)
	}

	// Fixed actions only flip their enabled state.
	if _, keep, err := NextAppOverride(nil, globals, "activate", true, true); err != nil || keep {
		t.Fatalf("enable fixed: keep=%v err=%v", keep, err)
	}
	override, keep, err = NextAppOverride(nil, globals, "activate", false, true)
	if err != nil || !keep || !override.Disabled {
		t.Fatalf("disable fixed = %+v keep=%v err=%v", override, keep, err)
	}
	if _, _, err := NextAppOverride(nil, globals, "activate", "Command+E", true); err == nil {
		t.Fatal("fixed action accepted a custom binding")
	}
}

func TestNextAppOverrideRejectsConflicts(t *testing.T) {
	if _, _, err := NextAppOverride(nil, nil, "copy", "Command+V", true); err == nil {
		t.Fatal("copy took paste's default binding")
	}
	if _, _, err := NextAppOverride(nil, nil, "copy", "Command+1", true); err == nil {
		t.Fatal("custom binding entered pasteNth's digit family")
	}
	if _, _, err := NextAppOverride(nil, nil, "copy", "Control+3", false); err == nil {
		t.Fatal("pasteNth digit conflict missed on Windows")
	}
	if _, _, err := NextAppOverride(nil, []string{"Command+Shift+C"}, "copy", "Command+Shift+C", true); err == nil {
		t.Fatal("custom binding duplicated a global shortcut")
	}
	// Defaults do not conflict with each other on any platform.
	if _, conflict := AppBindingConflict(nil, true); conflict {
		t.Fatal("macOS defaults reported a conflict")
	}
	if _, conflict := AppBindingConflict(nil, false); conflict {
		t.Fatal("Windows defaults reported a conflict")
	}
}

func TestNextAppOverrideRevalidatesFixedEnable(t *testing.T) {
	// With pasteNth off, copy may take Mod+1; turning pasteNth back on must
	// then fail instead of silently shadowing copy.
	current := map[string]AppOverride{"pasteNth": {Disabled: true}, "copy": {Binding: "Command+1"}}
	if _, conflict := AppBindingConflict(current, true); conflict {
		t.Fatal("disabled pasteNth should not conflict")
	}
	if _, _, err := NextAppOverride(current, nil, "pasteNth", true, true); err == nil {
		t.Fatal("re-enabling pasteNth shadowed an existing binding")
	}
}

func TestNextAppOverrideValidatesFixedActionBinding(t *testing.T) {
	action, _ := AppActionByID("activate")
	if err := ValidateAppOverride(action, AppOverride{Binding: "Command+E"}); err == nil {
		t.Fatal("fixed action accepted a binding")
	}
	action, _ = AppActionByID("copy")
	if err := ValidateAppOverride(action, AppOverride{Binding: "C"}); err == nil {
		t.Fatal("custom binding without a primary modifier was accepted")
	}
	if err := ValidateAppOverride(action, AppOverride{Binding: "Command+Shift+C"}); err != nil {
		t.Fatalf("valid binding rejected: %v", err)
	}
	if _, _, err := NextAppOverride(nil, nil, "missing", "Command+C", true); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestCanonicalAndEqual(t *testing.T) {
	cases := []struct {
		left, right string
		equal       bool
	}{
		{"Command+Shift+C", "shift+cmd+c", true},
		{"Command+Alt+C", "option+command+c", true},
		{"Control+Alt+C", "ctrl+alt+C", true},
		{"Meta+a", "command+a", true},
		{"Command+1", "Control+1", false},
		{"Esc", "Escape", true},
		{"ArrowUp", "up", true},
		{"Enter", "Return", true},
	}
	for _, tc := range cases {
		if got := Equal(tc.left, tc.right); got != tc.equal {
			t.Errorf("Equal(%q, %q) = %v, want %v", tc.left, tc.right, got, tc.equal)
		}
	}
	if got := Canonical("alt + Cmd + shift+c"); got != "command+alt+shift+c" {
		t.Fatalf("Canonical = %q", got)
	}
}

func TestNormalizeBindingRules(t *testing.T) {
	for _, valid := range []string{"", "Command+C", "Alt+Shift+C", "F5", "Alt+ArrowUp"} {
		if _, err := NormalizeBinding(valid); err != nil {
			t.Errorf("NormalizeBinding(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{"C", "Shift+C", "Command+Unknown", "Hyper+C", "Command+"} {
		if _, err := NormalizeBinding(invalid); err == nil {
			t.Errorf("NormalizeBinding(%q) accepted", invalid)
		}
	}
}

func TestActionMatchesPasteNthFamily(t *testing.T) {
	if !ActionMatches("pasteNth", "Command+1", "command+0") {
		t.Fatal("pasteNth should match every digit")
	}
	if ActionMatches("pasteNth", "Command+1", "Command+ArrowUp") {
		t.Fatal("pasteNth matched a non-digit")
	}
	if ActionMatches("copy", "", "Command+C") {
		t.Fatal("disabled binding matched")
	}
	if !ActionMatches("copy", "Command+C", "cmd+c") {
		t.Fatal("copy did not match its alias")
	}
}

func TestAppActionPaths(t *testing.T) {
	if got := AppActionPath("copy"); got != "shortcuts.app.copy" {
		t.Fatalf("path = %q", got)
	}
	if id, ok := AppActionIDFromPath("shortcuts.app.copy"); !ok || id != "copy" {
		t.Fatalf("id = %q ok=%v", id, ok)
	}
	if _, ok := AppActionIDFromPath("shortcuts.app.unknown"); ok {
		t.Fatal("unknown action path accepted")
	}
	if _, ok := AppActionIDFromPath("shortcuts.openClipboard"); ok {
		t.Fatal("global shortcut path parsed as in-app action")
	}
}

func TestAppActionsHaveUniqueIDsAndDefaults(t *testing.T) {
	seen := map[string]bool{}
	defaults := map[string]string{}
	for _, action := range AppActions() {
		if seen[action.ID] {
			t.Fatalf("duplicate action %q", action.ID)
		}
		seen[action.ID] = true
		binding := DefaultBinding(action, true)
		if binding == "" {
			t.Fatalf("action %q has no default", action.ID)
		}
		if other, ok := defaults[Canonical(binding)]; ok {
			t.Fatalf("actions %q and %q share %q", other, action.ID, binding)
		}
		defaults[Canonical(binding)] = action.ID
	}
	if !reflect.DeepEqual(AppActionPath("copy"), "shortcuts.app.copy") {
		t.Fatal("path helper drifted")
	}
}
