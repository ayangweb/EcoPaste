//go:build windows

package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"
)

// checkWindowsUpdates asks NSGo's updater for a newer release. Production
// builds hand the check to WinSparkle through updater.Check, which shows the
// result, downloads, verifies and installs the release in its own windows.
// Development builds carry no updater, so the settings window explains that in
// a toast like macOS.
func checkWindowsUpdates(app *core.Scope) (desktopui.UpdateCheck, error) {
	if core.UpdaterStatus(app).Managed == core.UpdaterDevelopment {
		return desktopui.UpdateCheck{Development: true}, nil
	}
	app.Post(func() { updater.Check(app) })
	return desktopui.UpdateCheck{}, nil
}

// checkWindowsUpdatesFromShell runs the tray and application menu entry. A
// production build opens WinSparkle's own windows directly; a development
// build opens the settings window's About page so its toast is visible.
func checkWindowsUpdatesFromShell(app *core.Scope, showDevelopment func()) {
	if core.UpdaterStatus(app).Managed == core.UpdaterDevelopment {
		showDevelopment()
		return
	}
	updater.Check(app)
}
