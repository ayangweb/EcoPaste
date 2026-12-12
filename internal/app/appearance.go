package app

import (
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

// applyAppearance maps the stored theme to the appearance NSGo forces on
// every app window. "auto" follows the system again.
func applyAppearance(app *core.Scope, theme settings.Theme) {
	switch theme {
	case settings.ThemeLight:
		app.SetAppearance(core.AppearanceLight)
	case settings.ThemeDark:
		app.SetAppearance(core.AppearanceDark)
	default:
		app.SetAppearance(core.AppearanceSystem)
	}
}
