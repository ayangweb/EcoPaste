//go:build linux

package desktopapp

import (
	"os"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// linuxDisplayKind identifies the display protocol Linux integration code
// should assume. XWayland counts as Wayland: X11 desktop-wide operations
// cannot observe native Wayland clients even when GDK draws through X11.
type linuxDisplayKind string

const (
	linuxDisplayX11      linuxDisplayKind = "x11"
	linuxDisplayWayland  linuxDisplayKind = "wayland"
	linuxDisplayXWayland linuxDisplayKind = "xwayland"
)

// detectLinuxDisplay classifies the session from NSGo's active GDK backend and
// the session environment. Only a native X11 session supports desktop-wide
// X11 APIs such as XFixes, XTEST and EWMH window control.
func detectLinuxDisplay(displayServer string, getenv func(string) string) linuxDisplayKind {
	if strings.EqualFold(strings.TrimSpace(displayServer), "wayland") {
		return linuxDisplayWayland
	}
	if strings.TrimSpace(getenv("WAYLAND_DISPLAY")) != "" ||
		strings.EqualFold(strings.TrimSpace(getenv("XDG_SESSION_TYPE")), "wayland") {
		return linuxDisplayXWayland
	}
	return linuxDisplayX11
}

// nativeX11 reports whether the display is X11 without a Wayland session
// alongside it. The zero value is treated as X11 so tests and partially
// initialized runtimes keep the established X11 behavior.
func (k linuxDisplayKind) nativeX11() bool {
	return k == "" || k == linuxDisplayX11
}

func linuxNativeX11(cx *core.Scope) bool {
	if cx == nil {
		return false
	}
	return detectLinuxDisplay(cx.Env().DisplayServer(), os.Getenv).nativeX11()
}
