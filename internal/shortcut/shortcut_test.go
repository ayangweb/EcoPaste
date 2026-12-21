package shortcut

import "testing"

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

func TestKeyVocabulary(t *testing.T) {
	for _, key := range []string{"a", "0", "space", "tab", "enter", "backspace", "delete", "esc",
		"home", "end", "pageup", "pagedown", "arrowup", "arrowdown", "arrowleft", "arrowright",
		"f1", "f12", "f20"} {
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
