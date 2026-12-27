//go:build linux

package desktopapp

import (
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// waylandHotKeyRegistrationTimeout leaves room for the XDG GlobalShortcuts
// portal confirmation dialog (GNOME shows "Add Keyboard Shortcuts") that the
// user has to answer by hand before the bindings become active.
const waylandHotKeyRegistrationTimeout = 2 * time.Minute

// linuxHotKeyRegistrationTimeout returns the registration deadline for the
// Linux session, or 0 when the default applies. Wayland sessions register
// through the GlobalShortcuts portal because NSGo's X11 grabs are unavailable
// there; the compositor may keep the request pending on a confirmation dialog
// for as long as the user needs to answer it.
func linuxHotKeyRegistrationTimeout(displayServer string, getenv func(string) string) time.Duration {
	if linuxWaylandSession(displayServer, getenv) {
		return waylandHotKeyRegistrationTimeout
	}
	return 0
}

func linuxWaylandSession(displayServer string, getenv func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(displayServer), "wayland") ||
		strings.TrimSpace(getenv("WAYLAND_DISPLAY")) != "" ||
		strings.EqualFold(strings.TrimSpace(getenv("XDG_SESSION_TYPE")), "wayland") ||
		strings.Contains(strings.ToLower(getenv("GDK_BACKEND")), "wayland")
}

func platformHotKeyRegistrationTimeout(app *core.Scope) time.Duration {
	if app == nil {
		return 0
	}
	return linuxHotKeyRegistrationTimeout(app.Env().DisplayServer(), os.Getenv)
}
