//go:build darwin

package macos

import "testing"

func TestFormatShortcutGlyphs(t *testing.T) {
	cases := map[string]string{
		"Command+C":           "⌘ C",
		"Control+Alt+Shift+K": "⌃⌥⇧ K",
		"Alt+ArrowUp":         "⌥ ↑",
		"Space":               "␣",
		"Home":                "Home",
		"End":                 "End",
		"F5":                  "F5",
		"":                    "",
	}
	for value, want := range cases {
		if got := formatShortcutGlyphs(value); got != want {
			t.Errorf("formatShortcutGlyphs(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestShortcutRecordingDisplayShowsModifiersBeforeKey(t *testing.T) {
	var recording shortcutRecording
	recording.updateModifiers([]string{"command"})
	if got := recording.display(); got != "⌘" {
		t.Fatalf("modifier display = %q", got)
	}
	recording.press("C")
	if got := recording.display(); got != "⌘ C" {
		t.Fatalf("combo display = %q", got)
	}
}

func TestShortcutRecordingDisplayAcceptsKeyBeforeModifier(t *testing.T) {
	var recording shortcutRecording
	recording.press("C")
	if got := recording.display(); got != "C" {
		t.Fatalf("key display = %q", got)
	}
	recording.updateModifiers([]string{"alt"})
	if got := recording.display(); got != "⌥ C" {
		t.Fatalf("key-first combo display = %q", got)
	}
}

func TestShortcutRecordingDisplayAfterRelease(t *testing.T) {
	var recording shortcutRecording
	recording.press("C")
	recording.release("C")
	if got := recording.display(); got != "" {
		t.Fatalf("display after release = %q", got)
	}
}
