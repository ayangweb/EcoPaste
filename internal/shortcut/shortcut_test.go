package shortcut

import (
	"errors"
	"slices"
	"testing"
)

func TestNSGoKeyNormalizesStoredNames(t *testing.T) {
	for input, want := range map[string]string{
		"Alt+C":                 "alt+c",
		" control + shift + k ": "control+shift+k",
		"Alt+ArrowUp":           "alt+up",
		"Esc":                   "escape",
		"":                      "",
	} {
		if got := NSGoKey(input); got != want {
			t.Errorf("NSGoKey(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRecordingShowsModifiersBeforeKey(t *testing.T) {
	var recording Recording
	recording.UpdateModifiers([]string{"command"})
	if got := recording.Modifiers(); len(got) != 1 || got[0] != "command" {
		t.Fatalf("modifiers = %v", got)
	}
	recording.Press("C")
	if value := recording.Complete(); value != "Command+C" {
		t.Fatalf("complete = %q", value)
	}
}

func TestRecordingAcceptsKeyBeforeModifier(t *testing.T) {
	var recording Recording
	recording.Press("C")
	if value := recording.Complete(); value != "" {
		t.Fatalf("single key should not complete: %q", value)
	}
	recording.UpdateModifiers([]string{"alt"})
	if value := recording.Complete(); value != "Alt+C" {
		t.Fatalf("complete = %q", value)
	}
}

func TestRecordingReleaseClearsKey(t *testing.T) {
	var recording Recording
	recording.Press("C")
	recording.Release("C")
	if recording.Key() != "" {
		t.Fatalf("key after release = %q", recording.Key())
	}
}

func TestRecordingKeepsKeyWhileAddingModifiers(t *testing.T) {
	var recording Recording
	recording.UpdateModifiers([]string{"shift"})
	recording.Press("C")
	if value := recording.Complete(); value != "" {
		t.Fatalf("shift+C should be invalid: %q", value)
	}
	recording.UpdateModifiers([]string{"command", "shift"})
	if value := recording.Complete(); value != "Command+Shift+C" {
		t.Fatalf("complete = %q", value)
	}
}

func TestRecordingFunctionKeyAlone(t *testing.T) {
	var recording Recording
	recording.Press("F5")
	if value := recording.Complete(); value != "F5" {
		t.Fatalf("complete = %q", value)
	}

	recording = Recording{}
	recording.Press("C")
	if value := recording.Complete(); value != "" {
		t.Fatalf("single letter should be rejected: %q", value)
	}
}

func TestRecordingStorageNames(t *testing.T) {
	var recording Recording
	recording.UpdateModifiers([]string{"alt"})
	recording.Press("ArrowUp")
	if value := recording.Complete(); value != "Alt+ArrowUp" {
		t.Fatalf("complete = %q", value)
	}
}

func TestRecordingRepeatDoesNotToggleKey(t *testing.T) {
	var recording Recording
	recording.Press("C")
	recording.Press("C")
	if recording.Key() != "C" {
		t.Fatalf("key after repeat = %q", recording.Key())
	}
}

func TestModifiersReduced(t *testing.T) {
	if !ModifiersReduced([]string{"alt", "shift"}, []string{"alt"}) {
		t.Fatal("removing shift should count as reduced")
	}
	if ModifiersReduced([]string{"alt"}, []string{"alt", "shift"}) {
		t.Fatal("adding shift should not count as reduced")
	}
	if ModifiersReduced([]string{"alt"}, []string{"alt"}) {
		t.Fatal("unchanged modifiers should not count as reduced")
	}
}

func TestNumpadKeysStayDistinctFromMainRowKeys(t *testing.T) {
	for code, want := range map[string]string{
		"Numpad0":        "numpad0",
		"Numpad9":        "numpad9",
		"NumpadAdd":      "numpadadd",
		"NumpadSubtract": "numpadsubtract",
		"NumpadMultiply": "numpadmultiply",
		"NumpadDivide":   "numpaddivide",
		"NumpadDecimal":  "numpaddecimal",
	} {
		if got, ok := NumpadCodeKey(code); !ok || got != want {
			t.Errorf("NumpadCodeKey(%q) = %q, %t, want %q", code, got, ok, want)
		}
	}
	for _, code := range []string{"Digit0", "NumpadEnter", ""} {
		if got, ok := NumpadCodeKey(code); ok || got != "" {
			t.Errorf("NumpadCodeKey(%q) = %q, %t, want not a numpad key", code, got, ok)
		}
	}
	if !UsesNumpadKey("Control+Alt+Numpad0") || !UsesNumpadKey("Alt+NumpadAdd") {
		t.Fatal("numpad shortcuts were not recognized")
	}
	if UsesNumpadKey("Control+Alt+0") || UsesNumpadKey("Alt+C") || UsesNumpadKey("") {
		t.Fatal("main-row or empty shortcut was treated as a numpad shortcut")
	}
	if Same("Alt+Numpad0", "Alt+0") {
		t.Fatal("numpad digit must not collide with the main-row digit")
	}
	var recording Recording
	recording.UpdateModifiers([]string{"alt"})
	recording.Press("numpadadd")
	if got := recording.Complete(); got != "Alt+NumpadAdd" {
		t.Fatalf("recorded numpad shortcut = %q, want Alt+NumpadAdd", got)
	}
}

func TestKeyVocabulary(t *testing.T) {
	for _, key := range []string{"a", "0", "space", "tab", "enter", "backspace", "delete", "esc",
		"home", "end", "pageup", "pagedown", "arrowup", "arrowdown", "arrowleft", "arrowright",
		"f1", "f12", "f20", "numpad0", "numpad9", "numpadadd", "numpadsubtract",
		"numpadmultiply", "numpaddivide", "numpaddecimal"} {
		if !IsSupportedKey(key) {
			t.Errorf("%q should be supported", key)
		}
	}
	for _, key := range []string{"", "f21", "F5", "media"} {
		if IsSupportedKey(key) {
			t.Errorf("%q should not be supported", key)
		}
	}
	for _, key := range []string{"f1", "f12"} {
		if !IsStandaloneKey(key) {
			t.Errorf("%q should stand alone", key)
		}
	}
	if IsStandaloneKey("f13") || IsStandaloneKey("c") {
		t.Error("non-function or F13+ key reported standalone")
	}
	if !IsModifier("Alt") || !IsModifier("shift") || IsModifier("meta") {
		t.Error("modifier vocabulary mismatch")
	}
	if !Same(" Alt+C ", "alt+c") || Same("Alt+C", "Alt+V") {
		t.Error("shortcut equality mismatch")
	}
}

func TestWindowStandaloneKeysAndRecording(t *testing.T) {
	for _, key := range []string{"Space", "Enter", "Tab", "Backspace", "Delete", "Esc", "ArrowUp", "J", "K", "W", "A", "S", "D"} {
		var recording Recording
		recording.Press(key)
		if got := recording.CompleteFor(ScopeWindow); got != key {
			t.Errorf("window standalone %q recorded %q", key, got)
		}
		if got := recording.Complete(); got != "" {
			t.Errorf("global recording accepted standalone %q: %q", key, got)
		}
	}
	var letter Recording
	letter.Press("c")
	if got := letter.CompleteFor(ScopeWindow); got != "C" {
		t.Fatalf("window recording rejected bare letter: %q", got)
	}
}

func TestCanonicalAndValidationErrors(t *testing.T) {
	if got, err := Canonical("shift+command+k", ScopeGlobal); err != nil || got != "Command+Shift+K" {
		t.Fatalf("Canonical = %q, %v", got, err)
	}
	if got, err := Canonical("alt+d", ScopeWindow); err != nil || got != "Alt+D" {
		t.Fatalf("window Canonical = %q, %v", got, err)
	}
	if got, err := Canonical("Space", ScopeWindow); err != nil || got != "Space" {
		t.Fatalf("window standalone Canonical = %q, %v", got, err)
	}
	if got, err := Canonical("w", ScopeWindow); err != nil || got != "W" {
		t.Fatalf("window letter Canonical = %q, %v", got, err)
	}
	for input, want := range map[string]string{
		"alt+numpad0":           "Alt+Numpad0",
		"control+shift+numpad9": "Control+Shift+Numpad9",
		"control+alt+numpadadd": "Control+Alt+NumpadAdd",
		"alt+numpadsubtract":    "Alt+NumpadSubtract",
		"alt+numpadmultiply":    "Alt+NumpadMultiply",
		"alt+numpaddivide":      "Alt+NumpadDivide",
		"alt+numpaddecimal":     "Alt+NumpadDecimal",
	} {
		if got, err := Canonical(input, ScopeGlobal); err != nil || got != want {
			t.Fatalf("Canonical(%q) = %q, %v, want %q", input, got, err, want)
		}
	}
	cases := []struct {
		value string
		scope Scope
		want  error
	}{
		{value: "", scope: ScopeGlobal, want: ErrMissingKey},
		{value: "C", scope: ScopeGlobal, want: ErrMissingModifier},
		{value: "Shift+C", scope: ScopeGlobal, want: ErrNeedsPrimaryMod},
		{value: "Hyper+C", scope: ScopeGlobal, want: ErrUnsupportedMod},
		{value: "Alt+Nope", scope: ScopeGlobal, want: ErrUnsupportedKey},
		{value: "Space", scope: ScopeGlobal, want: ErrMissingModifier},
	}
	for _, tc := range cases {
		if _, err := Canonical(tc.value, tc.scope); !errors.Is(err, tc.want) {
			t.Errorf("Canonical(%q, %v) error = %v, want %v", tc.value, tc.scope, err, tc.want)
		}
	}
}

func TestReservedKeysIncludeDefaultAliasesOnly(t *testing.T) {
	paste := ReservedKeys(Paste, DefaultKeys(Paste))
	if !slices.Contains(paste, Primary("V")) {
		t.Errorf("default paste reserved keys = %v, missing %q", paste, Primary("V"))
	}
	custom := ReservedKeys(Paste, "Alt+J")
	if slices.Contains(custom, Primary("V")) {
		t.Errorf("custom paste still reserves primary V: %v", custom)
	}
	deleteKeys := ReservedKeys(Delete, DefaultKeys(Delete))
	if !slices.Contains(deleteKeys, "Backspace") || !slices.Contains(deleteKeys, "Delete") {
		t.Errorf("default delete reserved keys = %v, want Backspace and Delete", deleteKeys)
	}
	digits := ReservedKeys(PasteNth, DefaultKeys(PasteNth))
	if len(digits) != 10 || !slices.Contains(digits, Primary("1")) || !slices.Contains(digits, Primary("0")) {
		t.Errorf("pasteNth reserved keys = %v, want primary 1..0", digits)
	}
	first := ReservedKeys(JumpFirst, DefaultKeys(JumpFirst))
	if !slices.Contains(first, "Home") || !slices.Contains(first, Primary("ArrowUp")) {
		t.Errorf("default jumpFirst reserved keys = %v, want Home and primary Up", first)
	}
	last := ReservedKeys(JumpLast, DefaultKeys(JumpLast))
	if !slices.Contains(last, "End") || !slices.Contains(last, Primary("ArrowDown")) {
		t.Errorf("default jumpLast reserved keys = %v, want End and primary Down", last)
	}
}

func TestReservedKeysForUsesGivenPrimaryModifier(t *testing.T) {
	digits := ReservedKeysFor(PasteNth, DefaultKeys(PasteNth), "Control")
	if len(digits) != 10 || digits[0] != "Control+1" || digits[9] != "Control+0" {
		t.Errorf("pasteNth reserved keys = %v, want Control+1..0", digits)
	}
	paste := ReservedKeysFor(Paste, DefaultKeys(Paste), "Control")
	if !slices.Contains(paste, "Control+V") {
		t.Errorf("default paste reserved keys = %v, missing Control+V", paste)
	}
	last := ReservedKeysFor(JumpLast, DefaultKeys(JumpLast), "Control")
	if !slices.Contains(last, "Control+ArrowDown") {
		t.Errorf("default jumpLast reserved keys = %v, missing Control+ArrowDown", last)
	}
}

func TestDefinitionsMarkFixedActions(t *testing.T) {
	for _, action := range []Action{PasteNth, Preview, Close, JumpFirst, JumpLast, PageUp, PageDown} {
		definition, ok := DefinitionFor(action)
		if !ok || definition.Customizable || definition.Scope != ScopeWindow {
			t.Errorf("%s should be a fixed window action, got %+v, %v", action, definition, ok)
		}
	}
	for _, action := range []Action{Paste, Delete, Copy, CopyPlain, Open, Favorite, Pin, Note, MoveUp, MoveDown, PreviousCollection, NextCollection, Search, PinWindow, NewGroup, ShortcutHelp} {
		definition, ok := DefinitionFor(action)
		if !ok || !definition.Customizable || definition.Scope != ScopeWindow {
			t.Errorf("%s definition = %+v, %v; want customizable window action", action, definition, ok)
		}
	}
}
