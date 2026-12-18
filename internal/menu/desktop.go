package menu

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/desktop/locales"
)

// DesktopActions are the application-level commands offered by the Windows
// and Linux menu bar. A nil command is left out of the menu.
type DesktopActions struct {
	OpenClipboard func()
	Settings      func()
	CheckUpdates  func()
	Restart       func()
	Quit          func()
}

// DesktopApplication returns the menu bar used on Windows and Linux. Unlike
// macOS's app menu, the first menu needs a visible label, and the platform
// leaves out macOS-only roles such as Hide Others; the remaining commands and
// the Edit and Window roles match Application.
func DesktopApplication(language string, actions DesktopActions) []desktop.MenuItem {
	msgs := locales.In(language)
	var appItems []desktop.MenuItem
	if actions.OpenClipboard != nil {
		appItems = append(appItems,
			desktop.MenuItem{Label: i18n.T(i18n.TrayOpenClipboard), OnSelect: actions.OpenClipboard})
	}
	if actions.CheckUpdates != nil {
		appItems = append(appItems,
			desktop.MenuItem{Label: i18n.T(i18n.TrayCheckUpdates), OnSelect: actions.CheckUpdates})
	}
	if actions.Settings != nil {
		appItems = append(appItems,
			desktop.MenuItem{Label: i18n.T(i18n.TraySettings), Shortcut: "mod+,", OnSelect: actions.Settings})
	}
	if actions.Restart != nil || actions.Quit != nil {
		if len(appItems) > 0 {
			appItems = append(appItems, desktop.MenuItem{Separator: true})
		}
		if actions.Restart != nil {
			appItems = append(appItems,
				desktop.MenuItem{Label: i18n.T(i18n.TrayRestart), OnSelect: actions.Restart})
		}
		if actions.Quit != nil {
			appItems = append(appItems,
				desktop.MenuItem{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: actions.Quit})
		}
	}
	return []desktop.MenuItem{
		{Label: "EcoPaste", Items: appItems},
		{Label: msgs.Edit(), Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo},
			{Role: desktop.MenuRedo},
			{Separator: true},
			{Role: desktop.MenuCut},
			{Role: desktop.MenuCopy},
			{Role: desktop.MenuPaste},
			{Role: desktop.MenuSelectAll},
		}},
		{Label: msgs.Window(), Items: []desktop.MenuItem{
			{Role: desktop.MenuMinimize},
			{Role: desktop.MenuZoom},
			{Separator: true},
			{Role: desktop.MenuToggleFullScreen},
			{Separator: true},
			{Role: desktop.MenuClose},
		}},
	}
}
