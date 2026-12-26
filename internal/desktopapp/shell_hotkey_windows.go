//go:build windows

package desktopapp

import (
	nativewindows "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/desktop"
)

func (s *shell) registerPlatformHotKeys(settings.Shortcuts, string, bool, func(error), map[string]func(string)) bool {
	return false
}

type windowsNumpadHotKeyHandle struct {
	key   *nativewindows.NumpadHotKey
	state desktop.HotKeyState
}

func (h windowsNumpadHotKeyHandle) State() desktop.HotKeyState { return h.state }

func (h windowsNumpadHotKeyHandle) Release() {
	if h.key != nil {
		h.key.Release()
	}
}

// newNumpadHotKeyRegistrar routes keypad shortcuts to Win32 RegisterHotKey,
// which NSGo v0.7.0 cannot map to keypad virtual keys. Main-row keys and other
// shortcuts keep using NSGo's registration path.
func newNumpadHotKeyRegistrar(*shell) func(string, func()) (shellHotKeyHandle, bool) {
	return func(key string, onPress func()) (shellHotKeyHandle, bool) {
		if !shortcut.UsesNumpadKey(key) {
			return nil, false
		}
		handle, state := nativewindows.RegisterNumpadHotKey(shortcut.NSGoKey(key), onPress)
		result := desktop.HotKeyUnsupported
		switch state {
		case nativewindows.NumpadHotKeyRegistered:
			result = desktop.HotKeyRegistered
		case nativewindows.NumpadHotKeyTaken:
			result = desktop.HotKeyTaken
		}
		return windowsNumpadHotKeyHandle{key: handle, state: result}, true
	}
}
