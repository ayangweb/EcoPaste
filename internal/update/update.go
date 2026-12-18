// Package update exposes the app's single "Check for Updates…" entry point.
package update

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"
)

// CheckNow hands the check to NSGo's built-in updater. It presents the result
// in a localized native alert and, on direct builds, verifies the signed
// release manifest and package, installs the update and restarts the app.
func CheckNow(cx *core.Scope) {
	updater.Check(cx)
}
