package menu

import (
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/desktop/locales"
)

// editAndWindowMenus returns the Edit and Window submenus shared by the macOS
// application menu and the Windows/Linux desktop menu bar.
func editAndWindowMenus(language string) (desktop.MenuItem, desktop.MenuItem) {
	msgs := locales.In(language)
	edit := desktop.MenuItem{Label: msgs.Edit(), Items: []desktop.MenuItem{
		{Role: desktop.MenuUndo},
		{Role: desktop.MenuRedo},
		{Separator: true},
		{Role: desktop.MenuCut},
		{Role: desktop.MenuCopy},
		{Role: desktop.MenuPaste},
		{Role: desktop.MenuSelectAll},
	}}
	window := desktop.MenuItem{Label: msgs.Window(), Items: []desktop.MenuItem{
		{Role: desktop.MenuMinimize},
		{Role: desktop.MenuZoom},
		{Separator: true},
		{Role: desktop.MenuToggleFullScreen},
		{Separator: true},
		{Role: desktop.MenuClose},
	}}
	return edit, window
}
