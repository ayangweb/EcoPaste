package app

import _ "embed"

// trayIconPNG is EcoPaste's menu bar icon, the "p" mark embedded as a PNG
// and drawn as a template image so the menu bar tints it like the system's
// own icons.
//
//go:embed assets/tray-mac.png
var trayIconPNG []byte

func trayIcon() []byte {
	return trayIconPNG
}
