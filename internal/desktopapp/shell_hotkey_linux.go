//go:build linux

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// registerPlatformHotKeys registers Wayland shortcuts through EcoPaste's own
// GlobalShortcuts portal client. NSGo assigns a fresh numeric shortcut ID on
// every registration, which makes GNOME treat every rebind (including the
// restore after cancelling shortcut recording) as new shortcuts and prompt
// again. Stable portal IDs keep existing grants across rebinds while leaving
// X11 and Windows on NSGo's registration path.
func newNumpadHotKeyRegistrar(*shell) func(string, func()) (shellHotKeyHandle, bool) {
	return func(string, func()) (shellHotKeyHandle, bool) { return nil, false }
}

func (s *shell) registerPlatformHotKeys(bindings settings.Shortcuts, changed string, temporary bool, done func(error), actions map[string]func(activationToken string)) bool {
	if !linuxWaylandSession(s.app.Env().DisplayServer(), os.Getenv) {
		return false
	}
	shortcuts := make([]portalHotKeyBinding, 0, 3)
	add := func(action, key, description string) {
		if key == "" {
			return
		}
		trigger, ok := linuxPortalTrigger(key)
		binding := portalHotKeyBinding{Action: action, Key: key, Trigger: trigger, Description: description}
		if ok {
			binding.ID = portalShortcutID(action, trigger)
		}
		shortcuts = append(shortcuts, binding)
	}
	add("openClipboard", bindings.OpenClipboard.ActiveKey(), i18n.T(i18n.SettingsOpenClipboard))
	add("openPreference", bindings.OpenPreference.ActiveKey(), i18n.T(i18n.SettingsOpenPreference))
	add("pastePlain", bindings.PastePlain.ActiveKey(), i18n.T(i18n.SettingsShortcutPastePlain))
	if len(shortcuts) == 0 {
		if done != nil {
			done(nil)
		}
		return true
	}
	reg := linuxPortalHotKeysClient.newRegistration(s.app, shortcuts, actions)
	registered := make([]shellHotKey, 0, len(reg.entries))
	for _, entry := range reg.entries {
		registered = append(registered, shellHotKey{id: entry.binding.Action, key: entry.binding.Key, handle: entry.handle})
	}
	s.hotkeyPlatform = reg
	s.hotkeyPlatformRelease = reg.release
	finished := false
	var timer *time.Timer
	var complete func(error)
	complete = func(err error) {
		if finished {
			return
		}
		finished = true
		if timer != nil {
			timer.Stop()
		}
		if s.hotkeyPlatform != reg {
			if done != nil {
				done(context.Canceled)
			}
			return
		}
		if temporary && s.hotkeysSuspended {
			s.releaseHotKeys()
		}
		if done != nil {
			done(err)
			return
		}
		if err != nil {
			slog.Error("register global shortcut", "module", "desktopapp.hotkey", "error", err)
		}
	}
	check := func() {
		if finished || s.hotkeyPlatform != reg {
			return
		}
		err, pending := shellHotKeyResult(registered, changed)
		if pending {
			return
		}
		complete(err)
	}
	reg.onChange = func() { s.app.Post(check) }
	timer = time.AfterFunc(s.hotKeyTimeout(), func() {
		s.app.Post(func() {
			complete(fmt.Errorf(i18n.T(i18n.ShortcutRegister), shellHotKeyLabel(bindings, changed)))
		})
	})
	reg.start()
	return true
}
