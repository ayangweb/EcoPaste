//go:build windows || linux

package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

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
	s.registerHotKeys(cfg.Shortcuts)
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
		desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), OnSelect: s.app.Quit},
	)
}

func (s *shell) registerHotKeys(bindings settings.Shortcuts) {
	s.releaseHotKeys()
	if s.app == nil {
		return
	}
	var owner *core.Scope
	s.app.Run(func() { owner = s.app.Child() })
	s.hotkeyOwner = owner
	owner.Run(func() {
		openClipboard := shortcut.NSGoKey(bindings.OpenClipboard)
		if openClipboard != "" {
			desktop.RegisterHotKey(owner, openClipboard, func() {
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
		}
		openPreference := shortcut.NSGoKey(bindings.OpenPreference)
		if openPreference != "" {
			desktop.RegisterHotKey(owner, openPreference, func() {
				if s.navigate != nil {
					s.navigate(desktopui.PageSettings)
				}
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

// updateShortcuts re-registers the global shortcuts after the settings change
// and keeps the tray menu labels in sync. HotKeys are owned by a child scope
// because NSGo has no single unregister call; disposing it removes the old set.
func (s *shell) updateShortcuts(bindings settings.Shortcuts) {
	s.shortcuts = bindings
	if s.hotkeysSuspended {
		return
	}
	s.registerHotKeys(bindings)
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
	s.registerHotKeys(s.shortcuts)
}
