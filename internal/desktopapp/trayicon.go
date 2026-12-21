//go:build windows || linux

package desktopapp

import _ "embed"

// shellTrayIconPNG is EcoPaste's tray mark for the Windows notification area.
// Linux publishes its installed icon name instead; see shellTrayIcon.
//
//go:embed assets/tray.png
var shellTrayIconPNG []byte

// appIconPNG is the application icon shown in the About page hero.
//
//go:embed assets/app.png
var appIconPNG []byte
