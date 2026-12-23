//go:build linux

package desktopapp

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// shellTrayIcon leaves the image out on Linux on purpose: NSGo then publishes
// the app ID as the StatusNotifierItem IconName. Xfce's indicator plugin goes
// through ayatana-indicator-application, which ignores IconPixmap and renders
// a missing-icon glyph when IconName is empty; the installed hicolor icon
// under the app ID resolves there and on Plasma and GNOME AppIndicator hosts.
func shellTrayIcon() []byte {
	return nil
}

// shellMenuBarMode hides the application menu bar until Alt or F10 reveals
// it, matching Windows and keeping the native window title bar in place.
// NSGo v0.7.0 hides an auto-hiding bar on the surface press before its menu
// widget receives the click, so a revealed bar cannot be opened with the mouse.
func shellMenuBarMode() desktop.MenuBarMode {
	return desktop.MenuBarAutoHide
}

// prepareOpenClipboardFromMenu hides settings before the panel opens. xfwm4
// hands focus back to the settings window after a menu action while the panel
// is opening without a live input timestamp, and NSGo hides the panel as soon
// as it loses focus; with settings hidden the panel keeps the keyboard.
func prepareOpenClipboardFromMenu(app *core.Scope) {
	if app == nil {
		return
	}
	if window := app.MainWindow(); window != nil && window.Visible() {
		window.Hide()
	}
}
