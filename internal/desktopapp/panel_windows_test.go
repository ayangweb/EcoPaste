//go:build windows

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	nativewindows "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPanelFramesUseFixedWindowSizes(t *testing.T) {
	frame := core.WindowFrame{X: 100, Y: 200, Width: 3191, Height: 4253, Move: true}

	mainFrame, capsuleFrame := panelFrames(frame, true)
	if want := (core.WindowFrame{X: 100, Y: 252, Width: 420, Height: 560, Move: true}); mainFrame != want {
		t.Fatalf("main frame = %+v, want %+v", mainFrame, want)
	}
	if want := (core.WindowFrame{X: 100, Y: 200, Width: 420, Height: 42, Move: true}); capsuleFrame != want {
		t.Fatalf("capsule frame = %+v, want %+v", capsuleFrame, want)
	}

	mainFrame, capsuleFrame = panelFrames(frame, false)
	if want := (core.WindowFrame{X: 100, Y: 200, Width: 420, Height: 560, Move: true}); mainFrame != want {
		t.Fatalf("main frame without capsule = %+v, want %+v", mainFrame, want)
	}
	if capsuleFrame != (core.WindowFrame{}) {
		t.Fatalf("capsule frame without capsule = %+v, want zero", capsuleFrame)
	}
}

func TestPanelFrameRememberWithCapsuleKeepsMainWindowAtSavedPosition(t *testing.T) {
	displays := []core.DisplayInfo{testDisplay(0, 0, 1920, 1080)}
	size := panelPlacementSize()
	size.Height += desktopui.PanelCapsuleHeight + desktopui.PanelCapsuleGap
	saved := &storage.WindowFrame{X: 300, Y: 200, Width: 420, Height: 560}

	frame := panelFrame("remember", size, panelFallbackHeight(), core.Point{X: 1200, Y: 700}, displays, saved)
	mainFrame, capsuleFrame := panelFrames(frame, true)
	if mainFrame != (core.WindowFrame{X: 300, Y: 200, Width: 420, Height: 560, Move: true}) {
		t.Fatalf("main frame = %+v, want saved main window at (300, 200)", mainFrame)
	}
	if capsuleFrame != (core.WindowFrame{X: 300, Y: 148, Width: 420, Height: 42, Move: true}) {
		t.Fatalf("capsule frame = %+v, want capsule above main at (300, 148)", capsuleFrame)
	}
}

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
			name: "shift only shortcuts",
			bindings: settings.Shortcuts{
				OpenClipboard:  settings.ShortcutBinding{Enabled: true, Keys: "Shift+A"},
				OpenPreference: settings.ShortcutBinding{Enabled: true, Keys: "Shift+Space"},
			},
			want: []nativewindows.PanelHotKey{
				{Modifiers: 0x2, VirtualKey: 'A'},
				{Modifiers: 0x2, VirtualKey: 0x20},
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

func TestWindowsPanelFocusHostTracksEligibleCommandKeys(t *testing.T) {
	host := newWindowsPanelFocusHost()
	host.setPanelCommandKeys([]string{"Shift+A", "Shift+;"})
	want := []nativewindows.PanelHotKey{
		{Modifiers: 0x2, VirtualKey: 'A'},
		{Modifiers: 0x2, VirtualKey: 0xBA},
	}
	if len(host.commandKeys) != len(want) {
		t.Fatalf("command keys = %+v, want %+v", host.commandKeys, want)
	}
	for index := range want {
		if host.commandKeys[index] != want[index] {
			t.Fatalf("command key %d = %+v, want %+v", index, host.commandKeys[index], want[index])
		}
	}
	host.setPanelCommandKeys(nil)
	if len(host.commandKeys) != 0 {
		t.Fatalf("command keys still forwarded after the editor claimed them: %+v", host.commandKeys)
	}
}
