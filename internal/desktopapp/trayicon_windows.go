//go:build windows

package desktopapp

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

func shellTrayIcon() []byte {
	return shellTrayIconPNG
}

func shellMenuBarMode() desktop.MenuBarMode {
	return desktop.MenuBarAutoHide
}

func prepareOpenClipboardFromMenu(*core.Scope) {}
