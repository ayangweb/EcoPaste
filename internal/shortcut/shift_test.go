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
		for _, key := range []string{"A", "1", ";", "Numpad0", "F13", "F20"} {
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
