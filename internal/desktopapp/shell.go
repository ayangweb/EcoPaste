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
	app           *core.Scope
	shortcuts     settings.Shortcuts
	navigate      func(page string)
	togglePanel   func()
	tray          *desktop.Tray
	paused        func() bool
	onTogglePause func()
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
		desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), OnSelect: s.app.Quit},
	)
}

func (s *shell) registerHotKeys(bindings settings.Shortcuts) {
	openClipboard := shortcut.NSGoKey(bindings.OpenClipboard)
	if openClipboard != "" {
		desktop.RegisterHotKey(s.app, openClipboard, func() {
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
		desktop.RegisterHotKey(s.app, openPreference, func() {
			if s.navigate != nil {
				s.navigate(desktopui.PageSettings)
			}
		})
	}
}
