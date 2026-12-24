package shortcut

import (
	"reflect"
	"testing"
)

func TestAppBindingsResolveDefaultsOverridesAndDisabled(t *testing.T) {
	overrides := map[string]Override{
		"copy":     {Binding: "Command+Shift+C"},
		"favorite": {Disabled: true},
		"delete":   {Disabled: true},
	}
	resolved := AppBindings(overrides, true)
	if resolved["copy"] != "Command+Shift+C" {
		t.Fatalf("copy = %q", resolved["copy"])
	}
	if resolved["favorite"] != "" || resolved["delete"] != "" {
		t.Fatalf("disabled actions resolved: %+v", resolved)
	}
	if resolved["activate"] != "Enter" || resolved["preview"] != "Space" || resolved["pasteNth"] != "Command+1" {
		t.Fatalf("defaults = %+v", resolved)
	}
	offMac := AppBindings(nil, false)
	if offMac["delete"] != "Delete" {
		t.Fatalf("non-mac delete = %q", offMac["delete"])
	}
}

func TestAppValuesKeepBindingWhileDisabled(t *testing.T) {
	values := AppValues(map[string]Override{
		"copy": {Binding: "Command+Shift+C", Disabled: true},
		"pin":  {Disabled: true},
	}, true)
	copyValue := values["copy"]
	if !copyValue.Custom || copyValue.Enabled || copyValue.Binding != "Command+Shift+C" || copyValue.Default != "Command+C" {
		t.Fatalf("copy value = %+v", copyValue)
	}
	pinValue := values["pin"]
	if pinValue.Custom || pinValue.Enabled || pinValue.Binding != "Command+T" {
		t.Fatalf("pin value = %+v", pinValue)
	}
	if !values["open"].Enabled || values["open"].Custom {
		t.Fatalf("default value = %+v", values["open"])
	}
}

func TestNextOverrideLifecycle(t *testing.T) {
	globals := []string{"Alt+C"}
	override, keep, err := NextOverride(nil, globals, "copy", OpBinding, "Command+Shift+C", true)
	if err != nil || !keep || override.Binding != "Command+Shift+C" || override.Disabled {
		t.Fatalf("custom override = %+v keep=%v err=%v", override, keep, err)
	}
	current := map[string]Override{"copy": override}
	override, keep, err = NextOverride(current, globals, "copy", OpBinding, "command+c", true)
	if err != nil || keep || override != (Override{}) {
		t.Fatalf("reset to default = %+v keep=%v err=%v", override, keep, err)
	}
	override, keep, err = NextOverride(current, globals, "copy", OpBinding, "", true)
	if err != nil || keep {
		t.Fatalf("empty binding should reset: %+v keep=%v err=%v", override, keep, err)
	}
}

func TestNextOverrideEnabledSwitchKeepsBinding(t *testing.T) {
	current := map[string]Override{"copy": {Binding: "Command+Shift+C"}}
	override, keep, err := NextOverride(current, nil, "copy", OpEnabled, false, true)
	if err != nil || !keep || override != (Override{Binding: "Command+Shift+C", Disabled: true}) {
		t.Fatalf("disable custom = %+v keep=%v err=%v", override, keep, err)
	}
	override, keep, err = NextOverride(map[string]Override{"copy": override}, nil, "copy", OpEnabled, true, true)
	if err != nil || !keep || override != (Override{Binding: "Command+Shift+C"}) {
		t.Fatalf("enable custom = %+v keep=%v err=%v", override, keep, err)
	}
	override, keep, err = NextOverride(nil, nil, "activate", OpEnabled, false, true)
	if err != nil || !keep || override != (Override{Disabled: true}) {
		t.Fatalf("disable fixed = %+v keep=%v err=%v", override, keep, err)
	}
	override, keep, err = NextOverride(map[string]Override{"activate": override}, nil, "activate", OpEnabled, true, true)
	if err != nil || keep || override != (Override{}) {
		t.Fatalf("enable fixed = %+v keep=%v err=%v", override, keep, err)
	}
	// Resetting re-enables a disabled action.
	override, keep, err = NextOverride(map[string]Override{"activate": {Disabled: true}}, nil, "activate", OpReset, true, true)
	if err != nil || keep || override != (Override{}) {
		t.Fatalf("reset fixed = %+v keep=%v err=%v", override, keep, err)
	}
}

func TestNextOverrideRejectsConflicts(t *testing.T) {
	if _, _, err := NextOverride(nil, nil, "copy", OpBinding, "Command+V", true); err == nil {
		t.Fatal("duplicate app binding accepted")
	}
	if _, _, err := NextOverride(nil, nil, "copy", OpBinding, "Command+1", true); err == nil {
		t.Fatal("pasteNth digit accepted")
	}
	if _, _, err := NextOverride(nil, nil, "copy", OpBinding, "Control+3", false); err == nil {
		t.Fatal("control pasteNth digit accepted")
	}
	if _, _, err := NextOverride(nil, []string{"Command+Shift+C"}, "copy", OpBinding, "Command+Shift+C", true); err == nil {
		t.Fatal("global collision accepted")
	}
	// A disabled action may keep a conflicting binding; enabling it is rejected.
	disabled := map[string]Override{"copy": {Binding: "Alt+C", Disabled: true}}
	if _, _, err := NextOverride(disabled, []string{"Alt+C"}, "copy", OpEnabled, true, true); err == nil {
		t.Fatal("enabling conflicting binding accepted")
	}
	if override, keep, err := NextOverride(nil, nil, "copy", OpBinding, "Alt+C", true); err != nil || !keep || override.Binding != "Alt+C" {
		t.Fatalf("disabled binding edit = %+v keep=%v err=%v", override, keep, err)
	}
}

func TestNextOverrideRevalidatesFixedEnableAndReset(t *testing.T) {
	current := map[string]Override{"pasteNth": {Disabled: true}, "copy": {Binding: "Command+1"}}
	if _, _, err := NextOverride(current, nil, "pasteNth", OpEnabled, true, true); err == nil {
		t.Fatal("re-enabling conflicting pasteNth accepted")
	}
	// Resetting a disabled copy collides with another action that took over
	// its default binding while it was off.
	current = map[string]Override{"copy": {Disabled: true}, "pin": {Binding: "Command+C"}}
	if _, _, err := NextOverride(current, nil, "copy", OpReset, true, true); err == nil {
		t.Fatal("resetting into an occupied default accepted")
	}
	if _, _, err := NextOverride(current, nil, "copy", OpEnabled, true, true); err == nil {
		t.Fatal("enabling into an occupied default accepted")
	}
}

func TestNextOverrideValidatesFixedActionBinding(t *testing.T) {
	action, _ := ActionByID("activate")
	if err := ValidateOverride(action, Override{Binding: "Command+E"}); err == nil {
		t.Fatal("fixed action binding accepted")
	}
	action, _ = ActionByID("copy")
	if err := ValidateOverride(action, Override{Binding: "C"}); err == nil {
		t.Fatal("invalid binding accepted")
	}
	if err := ValidateOverride(action, Override{Binding: "Command+Shift+C"}); err != nil {
		t.Fatalf("valid binding rejected: %v", err)
	}
	if _, _, err := NextOverride(nil, nil, "activate", OpBinding, "Command+E", true); err == nil {
		t.Fatal("fixed action binding op accepted")
	}
	if _, _, err := NextOverride(nil, nil, "missing", OpBinding, "Command+C", true); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestNextGlobalLifecycle(t *testing.T) {
	action, ok := GlobalActionByID(GlobalOpenClipboard)
	if !ok {
		t.Fatal("missing global action")
	}
	binding, off, err := NextGlobal(action, "Alt+C", false, OpBinding, "Alt+J", []string{"Alt+X"}, nil, false)
	if err != nil || off || binding != "Alt+J" {
		t.Fatalf("custom global = %q off=%v err=%v", binding, off, err)
	}
	binding, off, err = NextGlobal(action, "Alt+J", false, OpEnabled, false, []string{"Alt+X"}, nil, false)
	if err != nil || !off || binding != "Alt+J" {
		t.Fatalf("disable global = %q off=%v err=%v", binding, off, err)
	}
	binding, off, err = NextGlobal(action, "Alt+J", true, OpBinding, "Alt+K", []string{"Alt+X"}, nil, false)
	if err != nil || !off || binding != "Alt+K" {
		t.Fatalf("edit disabled global = %q off=%v err=%v", binding, off, err)
	}
	binding, off, err = NextGlobal(action, "Alt+K", true, OpEnabled, true, []string{"Alt+X"}, nil, false)
	if err != nil || off || binding != "Alt+K" {
		t.Fatalf("enable global = %q off=%v err=%v", binding, off, err)
	}
	binding, off, err = NextGlobal(action, "Alt+K", false, OpReset, true, []string{"Alt+X"}, nil, false)
	if err != nil || off || binding != "Alt+C" {
		t.Fatalf("reset global = %q off=%v err=%v", binding, off, err)
	}
	// A legacy empty value is disabled; toggling it on restores the default.
	binding, off, err = NextGlobal(action, "", false, OpEnabled, true, []string{"Alt+X"}, nil, false)
	if err != nil || off || binding != "Alt+C" {
		t.Fatalf("legacy enable = %q off=%v err=%v", binding, off, err)
	}
	// Editing a legacy disabled value keeps it off but stores the new key.
	binding, off, err = NextGlobal(action, "", false, OpBinding, "Alt+J", []string{"Alt+X"}, nil, false)
	if err != nil || !off || binding != "Alt+J" {
		t.Fatalf("legacy binding edit = %q off=%v err=%v", binding, off, err)
	}
	// Disabling a legacy empty value writes the default with an explicit flag.
	binding, off, err = NextGlobal(action, "", false, OpEnabled, false, []string{"Alt+X"}, nil, false)
	if err != nil || !off || binding != "Alt+C" {
		t.Fatalf("legacy disable = %q off=%v err=%v", binding, off, err)
	}
}

func TestNextGlobalRejectsConflicts(t *testing.T) {
	action, _ := GlobalActionByID(GlobalOpenClipboard)
	if _, _, err := NextGlobal(action, "Alt+C", false, OpBinding, "Alt+X", []string{"Alt+X"}, nil, false); err == nil {
		t.Fatal("duplicate global accepted")
	}
	apps := map[string]Override{"copy": {Binding: "Alt+C"}}
	if _, _, err := NextGlobal(action, "Alt+C", false, OpBinding, "Alt+C", []string{"Alt+X"}, apps, false); err == nil {
		t.Fatal("global colliding with app binding accepted")
	}
	if _, _, err := NextGlobal(action, "Alt+J", false, OpEnabled, true, []string{"Alt+X"}, map[string]Override{"copy": {Binding: "Alt+J"}}, false); err == nil {
		t.Fatal("enabling global colliding with app binding accepted")
	}
	if _, _, err := NextGlobal(action, "Alt+J", false, OpBinding, "Control+1", []string{"Alt+X"}, nil, false); err == nil {
		t.Fatal("global colliding with pasteNth accepted")
	}
	// Disabled global bindings do not collide with other shortcuts.
	if binding, off, err := NextGlobal(action, "Alt+C", true, OpEnabled, false, []string{"Alt+C"}, apps, false); err != nil || !off || binding != "Alt+C" {
		t.Fatalf("disabling conflicting global = %q off=%v err=%v", binding, off, err)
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

func TestActionPathsAndParsing(t *testing.T) {
	cases := []struct {
		id, path string
		scope    Scope
	}{
		{"copy", "shortcuts.app.copy", ScopeApp},
		{GlobalOpenClipboard, "shortcuts.openClipboard", ScopeGlobal},
		{GlobalOpenPreference, "shortcuts.openPreference", ScopeGlobal},
	}
	for _, tc := range cases {
		action, ok := ActionByID(tc.id)
		if !ok || action.Scope != tc.scope {
			t.Fatalf("action %q = %+v ok=%v", tc.id, action, ok)
		}
		if got := ActionPath(tc.id); got != tc.path {
			t.Fatalf("path for %q = %q, want %q", tc.id, got, tc.path)
		}
		for _, item := range []struct {
			path string
			op   Operation
		}{
			{tc.path, OpBinding},
			{tc.path + ".enabled", OpEnabled},
			{tc.path + ".reset", OpReset},
		} {
			parsed, op, ok := ParsePath(item.path)
			if !ok || parsed.ID != tc.id || parsed.Scope != tc.scope || op != item.op {
				t.Fatalf("ParsePath(%q) = %+v %v %v", item.path, parsed, op, ok)
			}
		}
	}
	for _, bad := range []string{"shortcuts.app.unknown", "shortcuts.unknown", "shortcuts.app.copy.foo", "settings.apps.copy"} {
		if _, _, ok := ParsePath(bad); ok {
			t.Fatalf("ParsePath(%q) accepted", bad)
		}
	}
}

func TestActionsHaveUniqueIDsAndDefaults(t *testing.T) {
	seen := map[string]bool{}
	defaults := map[string]string{}
	for _, action := range Actions() {
		if seen[action.ID] {
			t.Fatalf("duplicate action %q", action.ID)
		}
		seen[action.ID] = true
		binding := DefaultBinding(action, true)
		if binding == "" {
			t.Fatalf("action %q has no default", action.ID)
		}
		if action.Scope == ScopeApp {
			if other, ok := defaults[Canonical(binding)]; ok {
				t.Fatalf("app actions %q and %q share %q", other, action.ID, binding)
			}
			defaults[Canonical(binding)] = action.ID
		}
	}
	if !reflect.DeepEqual(Actions(), append(GlobalActions(), AppActions()...)) {
		t.Fatal("Actions ordering drifted")
	}
	if GlobalDefault(GlobalOpenClipboard) != "Alt+C" || GlobalDefault(GlobalOpenPreference) != "Alt+X" {
		t.Fatal("global defaults drifted")
	}
}
