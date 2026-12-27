// Package menu builds EcoPaste's native application menu bar.
package menu

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Application returns the menu bar in language. Settings opens the
// preference window and Check for Updates starts an update check; each
// is left out when nil.
func Application(language string, settings, checkUpdates func()) []desktop.MenuItem {
	appItems := make([]desktop.MenuItem, 0, 9)
	appItems = append(appItems,
		desktop.MenuItem{Role: desktop.MenuAbout},
		desktop.MenuItem{Separator: true},
	)
	if checkUpdates != nil {
		appItems = append(appItems,
			desktop.MenuItem{Label: i18n.T(i18n.TrayCheckUpdates), OnSelect: checkUpdates})
	}
	if settings != nil {
		appItems = append(appItems,
			desktop.MenuItem{Label: i18n.T(i18n.TraySettings), Shortcut: "meta+,", OnSelect: settings},
		)
	}
	if checkUpdates != nil || settings != nil {
		appItems = append(appItems, desktop.MenuItem{Separator: true})
	}
	appItems = append(appItems,
		desktop.MenuItem{Role: desktop.MenuHide},
		desktop.MenuItem{Role: desktop.MenuHideOthers},
		desktop.MenuItem{Role: desktop.MenuShowAll},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{Role: desktop.MenuQuit},
	)
	edit, window := editAndWindowMenus(language)
	return []desktop.MenuItem{
		{Items: appItems},
		edit,
		window,
	}
}
