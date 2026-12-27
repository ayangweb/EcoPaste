//go:build windows

package desktopapp

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// platformHotKeyRegistrationTimeout returns 0 so Windows keeps the default
// shortcut registration deadline.
func platformHotKeyRegistrationTimeout(*core.Scope) time.Duration {
	return 0
}
