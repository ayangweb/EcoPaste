//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func TestSettingsAppsDiff(t *testing.T) {
	base := []presentation.SettingsApp{{ID: "a", Name: "A", Mode: sourceapp.ModeAllowed}, {ID: "b", Name: "B", Mode: sourceapp.ModeAllowed}}
	toggled := []presentation.SettingsApp{{ID: "a", Name: "A", Mode: sourceapp.ModeBlockCapture}, {ID: "b", Name: "B", Mode: sourceapp.ModeAllowed}}
	added := append(append([]presentation.SettingsApp(nil), base...), presentation.SettingsApp{ID: "c", Name: "C"})

	if settingsAppsEqual(base, toggled) {
		t.Fatal("mode change must not compare equal")
	}
	if !settingsAppsSameIdentity(base, toggled) {
		t.Fatal("mode change should keep the same identity")
	}
	if settingsAppsSameIdentity(base, added) {
		t.Fatal("added app should change identity")
	}
	rows := settingsAppChangedRows(base, toggled)
	if len(rows) != 1 || rows[0] != 0 {
		t.Fatalf("changed rows = %v; want [0]", rows)
	}
}
