//go:build linux

package desktopapp

import "testing"

func TestLinuxPortalShiftOnlyTriggers(t *testing.T) {
	tests := []struct{ value, trigger string }{
		{"Shift+A", "SHIFT+a"},
		{"Shift+1", "SHIFT+1"},
		{"Shift+Space", "SHIFT+space"},
		{"Shift+Enter", "SHIFT+Return"},
		{"Shift+Tab", "SHIFT+Tab"},
		{"Shift+;", "SHIFT+semicolon"},
		{"Shift+F12", "SHIFT+F12"},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			trigger, ok := linuxPortalTrigger(test.value)
			if !ok || trigger != test.trigger {
				t.Fatalf("linuxPortalTrigger(%q) = %q, %v; want %q, true", test.value, trigger, ok, test.trigger)
			}
			firstID := portalShortcutID("openClipboard", trigger)
			if again := portalShortcutID("openClipboard", trigger); again != firstID {
				t.Fatalf("unchanged Shift trigger changed ID: %q != %q", again, firstID)
			}
			if unshifted := portalShortcutID("openClipboard", trigger[len("SHIFT+"):]); unshifted == firstID {
				t.Fatalf("Shift trigger and unshifted trigger share ID %q", firstID)
			}
		})
	}
}
