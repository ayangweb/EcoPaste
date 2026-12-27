//go:build windows

package desktopapp

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"
)

// checkWindowsUpdates opens NSGo's built-in updater, which shows the check,
// update offer, download and install flow in NSGo's own native window.
func checkWindowsUpdates(app *core.Scope) {
	updater.Check(app)
}
