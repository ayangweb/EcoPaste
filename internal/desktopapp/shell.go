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
// Linux: the tray icon, global shortcuts and host navigation into the shared
// interface. Windows installs it at startup; Linux compiles the same code to
// keep it portable but does not register platform services in the shell phase.
type shell struct {
	app           *core.Scope
	shortcuts     settings.Shortcuts
	navigate      func(string)
	tray          *desktop.Tray
	paused        func() bool
	onTogglePause func()
}

func newShell(app *core.Scope, cfg settings.Settings, navigate func(string)) *shell {
	s := &shell{
		app:       app,
		shortcuts: cfg.Shortcuts,
		navigate:  navigate,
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
			OnClick: func() { s.show(desktopui.PageHistory) },
			Menu:    s.trayMenu,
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
			OnSelect: func() { s.show(desktopui.PageHistory) },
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
			OnSelect: func() { s.show(desktopui.PageSettings) },
		},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), OnSelect: s.app.Quit},
	)
}

func (s *shell) registerHotKeys(bindings settings.Shortcuts) {
	for _, binding := range []struct {
		key  string
		page string
	}{
		{bindings.OpenClipboard, desktopui.PageHistory},
		{bindings.OpenPreference, desktopui.PageSettings},
	} {
		key := shortcut.NSGoKey(binding.key)
		if key == "" {
			continue
		}
		key, page := key, binding.page
		desktop.RegisterHotKey(s.app, key, func() { s.show(page) })
	}
}

func (s *shell) show(page string) {
	if s.navigate != nil {
		s.navigate(page)
	}
	if window := s.app.MainWindow(); window != nil {
		window.Focus()
	}
}
