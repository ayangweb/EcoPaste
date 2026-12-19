//go:build windows || linux

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/menu"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const hotKeyRegistrationTimeout = 5 * time.Second

// shell owns the window-level desktop integration shared by Windows and
// Linux: the tray icon, global shortcuts and routing into the clipboard panel
// and the settings window. Windows installs it at startup; Linux compiles the
// same code to keep it portable but does not register platform services in
// the shell phase.
type shell struct {
	app              *core.Scope
	shortcuts        settings.Shortcuts
	navigate         func(page string)
	togglePanel      func()
	tray             *desktop.Tray
	paused           func() bool
	onTogglePause    func()
	onCheckUpdates   func()
	onRestart        func()
	wakeBlocked      func() bool
	hotkeyOwner      *core.Scope
	hotkeysSuspended bool
}

func newShell(app *core.Scope, cfg settings.Settings, navigate func(page string), togglePanel func()) *shell {
	s := &shell{
		app:         app,
		shortcuts:   cfg.Shortcuts,
		navigate:    navigate,
		togglePanel: togglePanel,
	}
	s.setTray(cfg.General.TrayIcon)
	s.registerHotKeys(cfg.Shortcuts, "", false, nil)
	return s
}

func (s *shell) setTray(visible bool) {
	if visible {
		if s.tray != nil {
			return
		}
		s.tray = desktop.NewTray(s.app, desktop.TrayOptions{
			Icon:    shellTrayIconPNG,
			Tooltip: "EcoPaste",
			OnClick: func() {
				if s.togglePanel != nil {
					s.togglePanel()
					return
				}
				if s.navigate != nil {
					s.navigate(desktopui.PageHistory)
				}
			},
			Menu: s.trayMenu,
		})
		return
	}
	if s.tray != nil {
		s.tray.Remove()
		s.tray = nil
	}
}

// applyApplicationMenu installs the localized window menu bar. The bar stays
// hidden until Alt is pressed so the settings window keeps the macOS layout.
func (s *shell) applyApplicationMenu(language string) {
	if s == nil || s.app == nil {
		return
	}
	desktop.SetMenuBar(s.app, desktop.MenuBarAutoHide)
	desktop.SetApplicationMenu(s.app, menu.DesktopApplication(language, menu.DesktopActions{
		OpenClipboard: func() {
			if s.navigate != nil {
				s.navigate(desktopui.PageHistory)
			}
		},
		Settings: func() {
			if s.navigate != nil {
				s.navigate(desktopui.PageSettings)
			}
		},
		CheckUpdates: s.onCheckUpdates,
		Restart: func() {
			if s.onRestart != nil {
				s.onRestart()
				return
			}
			desktop.Restart(s.app)
		},
		Quit: s.app.Quit,
	}))
}

// applyDockMenu installs Windows taskbar Jump List quick actions. They mirror
// the primary tray actions so the panel and settings are one click away.
func (s *shell) applyDockMenu(language string) {
	if s == nil || s.app == nil {
		return
	}
	desktop.SetDockMenu(s.app, []desktop.MenuItem{
		{
			Label: i18n.T(i18n.TrayOpenClipboard),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageHistory)
				}
			},
		},
		{
			Label: i18n.T(i18n.TraySettings),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageSettings)
				}
			},
		},
	})
}

func (s *shell) trayMenu() []desktop.MenuItem {
	items := []desktop.MenuItem{
		{
			Label:    i18n.T(i18n.TrayOpenClipboard),
			Shortcut: shortcut.NSGoKey(s.shortcuts.OpenClipboard),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageHistory)
				}
			},
		},
	}
	if s.onTogglePause != nil {
		label := i18n.T(i18n.TrayPause)
		if s.paused != nil && s.paused() {
			label = i18n.T(i18n.TrayResume)
		}
		items = append(items, desktop.MenuItem{Label: label, OnSelect: s.onTogglePause})
	}
	return append(items,
		desktop.MenuItem{
			Label:    i18n.T(i18n.TraySettings),
			Shortcut: shortcut.NSGoKey(s.shortcuts.OpenPreference),
			OnSelect: func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageSettings)
				}
			},
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:    i18n.T(i18n.TrayCheckUpdates),
			Disabled: s.onCheckUpdates == nil,
			OnSelect: func() {
				if s.onCheckUpdates != nil {
					s.onCheckUpdates()
				}
			},
		},
		desktop.MenuItem{Label: i18n.Tf(i18n.TrayVersion, core.App().Version), Disabled: true},
		desktop.MenuItem{
			Label: i18n.T(i18n.TrayRestart),
			OnSelect: func() {
				if s.onRestart != nil {
					s.onRestart()
					return
				}
				desktop.Restart(s.app)
			},
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: s.app.Quit},
	)
}

type shellHotKey struct {
	id     string
	key    string
	handle *desktop.HotKey
}

func shellHotKeyResult(bindings []shellHotKey, changed string) (error, bool) {
	var result error
	pending := false
	for _, binding := range bindings {
		state := binding.handle.State()
		pending = pending || state == desktop.HotKeyPending
		if result != nil || (changed != "" && binding.id != changed) {
			continue
		}
		switch state {
		case desktop.HotKeyTaken:
			result = fmt.Errorf(i18n.T(i18n.ShortcutOccupied), binding.key)
		case desktop.HotKeyUnsupported:
			result = fmt.Errorf(i18n.T(i18n.ShortcutRegister), binding.key)
		}
	}
	return result, pending
}

func shellHotKeyLabel(bindings settings.Shortcuts, changed string) string {
	switch changed {
	case "openClipboard":
		return bindings.OpenClipboard
	case "openPreference":
		return bindings.OpenPreference
	}
	if bindings.OpenClipboard != "" {
		return bindings.OpenClipboard
	}
	return bindings.OpenPreference
}

// registerHotKeys replaces the current owner and reports the platform's
// registration states through done. temporary releases the owner again if the
// recorder is still suspended when the answer arrives.
func (s *shell) registerHotKeys(bindings settings.Shortcuts, changed string, temporary bool, done func(error)) {
	s.releaseHotKeys()
	if s.app == nil {
		if done != nil {
			done(nil)
		}
		return
	}
	var owner *core.Scope
	s.app.Run(func() { owner = s.app.Child() })
	s.hotkeyOwner = owner
	owner.Run(func() {
		registered := make([]shellHotKey, 0, 2)
		add := func(id, key string, action func()) {
			if key == "" {
				return
			}
			handle := desktop.RegisterHotKey(owner, shortcut.NSGoKey(key), action)
			registered = append(registered, shellHotKey{id: id, key: key, handle: handle})
		}
		add("openClipboard", bindings.OpenClipboard, func() {
			if s.wakeBlocked != nil && s.wakeBlocked() {
				return
			}
			if s.togglePanel != nil {
				s.togglePanel()
				return
			}
			if s.navigate != nil {
				s.navigate(desktopui.PageHistory)
			}
		})
		add("openPreference", bindings.OpenPreference, func() {
			if s.navigate != nil {
				s.navigate(desktopui.PageSettings)
			}
		})
		finished := false
		var stopEffect func()
		var stopTimer func() bool
		complete := func(err error) {
			if finished {
				return
			}
			finished = true
			if stopEffect != nil {
				stopEffect()
			}
			if stopTimer != nil {
				stopTimer()
			}
			if s.hotkeyOwner != owner {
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
		stopEffect = owner.Effect(func() {
			err, pending := shellHotKeyResult(registered, changed)
			if pending {
				return
			}
			s.app.Post(func() { complete(err) })
		})
		if len(registered) > 0 {
			stopTimer = owner.AfterFunc(hotKeyRegistrationTimeout, func() {
				complete(fmt.Errorf(i18n.T(i18n.ShortcutRegister), shellHotKeyLabel(bindings, changed)))
			})
		}
	})
}

func (s *shell) releaseHotKeys() {
	if s.hotkeyOwner == nil {
		return
	}
	s.hotkeyOwner.Dispose()
	s.hotkeyOwner = nil
}

// applyShortcuts checks the new bindings against the platform before the
// settings worker accepts them, so occupied shortcuts can be rolled back.
func (s *shell) applyShortcuts(bindings settings.Shortcuts, changed string) error {
	if s.app == nil {
		s.shortcuts = bindings
		return nil
	}
	done := make(chan error, 1)
	s.app.Post(func() {
		s.shortcuts = bindings
		s.registerHotKeys(bindings, changed, true, func(err error) { done <- err })
	})
	timer := time.NewTimer(hotKeyRegistrationTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return fmt.Errorf(i18n.T(i18n.ShortcutRegister), shellHotKeyLabel(bindings, changed))
	}
}

// updateShortcuts re-registers the global shortcuts after the settings change
// and keeps the tray menu labels in sync. HotKeys are owned by a child scope
// because NSGo has no single unregister call; disposing it removes the old set.
func (s *shell) updateShortcuts(bindings settings.Shortcuts) {
	s.shortcuts = bindings
	if s.hotkeysSuspended {
		return
	}
	s.registerHotKeys(bindings, "", false, nil)
}

// setShortcutsSuspended releases the global shortcuts while a shortcut is
// being recorded so the recorder receives keys that would otherwise trigger
// an action. It restores the current bindings when recording ends.
func (s *shell) setShortcutsSuspended(suspended bool) {
	if s.hotkeysSuspended == suspended {
		return
	}
	s.hotkeysSuspended = suspended
	if suspended {
		s.releaseHotKeys()
		return
	}
	s.registerHotKeys(s.shortcuts, "", false, nil)
}
