//go:build windows

package desktopapp

import (
	"testing"

	nativewindows "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestPanelPassThroughHotKeys(t *testing.T) {
	tests := []struct {
		name     string
		bindings settings.Shortcuts
		want     []nativewindows.PanelHotKey
	}{
		{
			name: "function key and combo",
			bindings: settings.Shortcuts{
				OpenClipboard:  settings.ShortcutBinding{Enabled: true, Keys: "F1"},
				OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: "Control+Alt+K"},
			},
			want: []nativewindows.PanelHotKey{
				{Modifiers: 0, VirtualKey: 0x70},
				{Modifiers: 0x1 | 0x4, VirtualKey: 'K'},
			},
		},
		{
			name: "disabled or blank shortcuts are ignored",
			bindings: settings.Shortcuts{
				OpenClipboard:  settings.ShortcutBinding{Enabled: false, Keys: "F1"},
				OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: " "},
			},
			want: []nativewindows.PanelHotKey{},
		},
		{
			name: "unsupported key is ignored",
			bindings: settings.Shortcuts{
				OpenClipboard: settings.ShortcutBinding{Enabled: true, Keys: "Control+Alt+Unknown"},
			},
			want: []nativewindows.PanelHotKey{},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := panelPassThroughHotKeys(test.bindings)
			if len(got) != len(test.want) {
				t.Fatalf("panelPassThroughHotKeys() = %+v, want %+v", got, test.want)
			}
			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("panelPassThroughHotKeys()[%d] = %+v, want %+v", index, got[index], test.want[index])
				}
			}
		})
	}
}

func TestWindowsPanelFocusHostTracksGlobalShortcuts(t *testing.T) {
	host := newWindowsPanelFocusHost()
	host.setGlobalShortcuts(settings.Shortcuts{
		OpenClipboard: settings.ShortcutBinding{Enabled: true, Keys: "F2"},
	})
	if len(host.hotKeys) != 1 || host.hotKeys[0].VirtualKey != 0x71 {
		t.Fatalf("host hotkeys = %+v, want F2", host.hotKeys)
	}
	host.setGlobalShortcuts(settings.Shortcuts{
		OpenClipboard: settings.ShortcutBinding{Enabled: false, Keys: "F2"},
	})
	if len(host.hotKeys) != 0 {
		t.Fatalf("host hotkeys after disabling = %+v, want empty", host.hotKeys)
	}
}
