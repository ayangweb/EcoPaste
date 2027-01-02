package shortcut

import (
	"errors"
	"slices"
	"testing"
)

func TestShiftOnlyShortcutsRecordAndCanonicalizeInBothScopes(t *testing.T) {
	for _, scope := range []Scope{ScopeGlobal, ScopeWindow} {
		for _, key := range []string{"A", "C", "Space", "Enter", "Tab", "Delete", "ArrowUp", "1", ";", "/", "=", "Numpad0", "NumpadAdd", "F1", "F12", "F13", "F20"} {
			t.Run(string(scope)+"/"+key, func(t *testing.T) {
				want := "Shift+" + key
				var recording Recording
				recording.UpdateModifiers([]string{"shift"})
				if got := recording.CompleteFor(scope); got != "" {
					t.Fatalf("modifier alone completed as %q", got)
				}
				recording.Press(key)
				if got := recording.CompleteFor(scope); got != want {
					t.Fatalf("recording = %q, want %q", got, want)
				}
				if got, err := Canonical(" shift + "+key, scope); err != nil || got != want {
					t.Fatalf("Canonical = %q, %v; want %q", got, err, want)
				}
				recording.Release(key)
				if got := recording.CompleteFor(scope); got != "" {
					t.Fatalf("released key completed as %q", got)
				}
			})
		}
	}
}

func TestRangeSelectionKeysRemainReserved(t *testing.T) {
	for _, action := range []Action{MoveUp, MoveDown} {
		key := DefaultKeys(action)
		if got := ReservedKeys(action, key); !slices.Contains(got, key) || !slices.Contains(got, "Shift+"+key) {
			t.Errorf("%s reserved keys = %v, want navigation and range selection", action, got)
		}
	}
	custom := map[Action]string{MoveUp: "J", MoveDown: "K"}
	for action, want := range map[Action]string{MoveUp: "Shift+ArrowUp", MoveDown: "Shift+ArrowDown"} {
		got := ReservedKeys(action, custom[action])
		if !slices.Contains(got, custom[action]) || !slices.Contains(got, want) {
			t.Errorf("custom %s reserved keys = %v, want %s and %s", action, got, custom[action], want)
		}
	}
	for _, fixed := range []string{"Shift+ArrowUp", "Shift+ArrowDown", "shift + arrowup"} {
		if !IsRangeSelectionKey(fixed) {
			t.Errorf("IsRangeSelectionKey(%q) = false", fixed)
		}
	}
	for _, other := range []string{"Shift+J", "ArrowUp", "Ctrl+ArrowUp"} {
		if IsRangeSelectionKey(other) {
			t.Errorf("IsRangeSelectionKey(%q) = true", other)
		}
	}
}

func TestRecordingAcceptsShiftAfterKey(t *testing.T) {
	var recording Recording
	recording.Press("C")
	recording.UpdateModifiers([]string{"shift"})
	if got := recording.Complete(); got != "Shift+C" {
		t.Fatalf("key before Shift recorded %q, want Shift+C", got)
	}
}

func TestShiftSupportKeepsStandaloneKeyBoundaries(t *testing.T) {
	for _, scope := range []Scope{ScopeGlobal, ScopeWindow} {
		for _, key := range []string{"1", ";", "Numpad0", "F13", "F20"} {
			if _, err := Canonical(key, scope); !errors.Is(err, ErrMissingModifier) {
				t.Errorf("Canonical(%q, %s) error = %v, want missing modifier", key, scope, err)
			}
			var recording Recording
			recording.Press(key)
			if got := recording.CompleteFor(scope); got != "" {
				t.Errorf("bare key %q recorded %q in %s", key, got, scope)
			}
		}
		for _, key := range []string{"F1", "F12"} {
			if got, err := Canonical(key, scope); err != nil || got != key {
				t.Errorf("standalone %s in %s = %q, %v", key, scope, got, err)
			}
		}
	}
	// Window shortcuts also allow single letters for WASD / Vim-style navigation,
	// while global shortcuts still require at least one modifier.
	if _, err := Canonical("A", ScopeGlobal); !errors.Is(err, ErrMissingModifier) {
		t.Errorf("global bare letter error = %v, want missing modifier", err)
	}
	if got, err := Canonical("A", ScopeWindow); err != nil || got != "A" {
		t.Errorf("window bare letter = %q, %v; want A", got, err)
	}
	var letter Recording
	letter.Press("A")
	if got := letter.CompleteFor(ScopeWindow); got != "A" {
		t.Errorf("window bare letter recorded %q, want A", got)
	}
	if got := letter.CompleteFor(ScopeGlobal); got != "" {
		t.Errorf("global bare letter recorded %q, want empty", got)
	}
	for _, scope := range []Scope{ScopeGlobal, ScopeWindow} {
		for _, key := range []string{"Nope", "F21", "!"} {
			if _, err := Canonical("Shift+"+key, scope); !errors.Is(err, ErrUnsupportedKey) {
				t.Errorf("Shift+%s in %s error = %v, want unsupported key", key, scope, err)
			}
			var recording Recording
			recording.UpdateModifiers([]string{"shift"})
			recording.Press(key)
			if got := recording.CompleteFor(scope); got != "" {
				t.Errorf("unsupported key %q recorded %q in %s", key, got, scope)
			}
		}
	}
}
