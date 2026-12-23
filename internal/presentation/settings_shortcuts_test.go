package presentation

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestAppShortcutValuesDefaults(t *testing.T) {
	mac := AppShortcutValues(nil, true)
	copyValue := mac["copy"]
	if copyValue.Binding != "Command+C" || copyValue.Default != "Command+C" || !copyValue.Enabled || copyValue.Custom {
		t.Fatalf("mac copy = %+v", copyValue)
	}
	if mac["delete"].Binding != "Backspace" || mac["delete"].Enabled == false {
		t.Fatalf("mac delete = %+v", mac["delete"])
	}
	windows := AppShortcutValues(nil, false)
	if windows["delete"].Binding != "Delete" || windows["paste"].Binding != "Control+V" {
		t.Fatalf("windows values = %+v / %+v", windows["delete"], windows["paste"])
	}
	if len(mac) != len(shortcut.AppActions()) {
		t.Fatalf("missing actions: %d", len(mac))
	}
}

func TestAppShortcutValuesOverrides(t *testing.T) {
	values := AppShortcutValues(map[string]shortcut.AppOverride{
		"copy":     {Binding: "Command+Shift+C"},
		"favorite": {Disabled: true},
		"paste":    {Binding: "Command+V"},
	}, true)
	if got := values["copy"]; got.Binding != "Command+Shift+C" || !got.Custom || !got.Enabled {
		t.Fatalf("custom copy = %+v", got)
	}
	if got := values["favorite"]; got.Binding != "" || got.Enabled || got.Default != "Command+D" {
		t.Fatalf("disabled favorite = %+v", got)
	}
	// Recording the default spelling again is not a customization.
	if got := values["paste"]; got.Binding != "Command+V" || got.Custom {
		t.Fatalf("default-equivalent paste = %+v", got)
	}
	if got := values["delete"]; !got.Enabled || got.Custom {
		t.Fatalf("untouched fixed action = %+v", got)
	}
}
