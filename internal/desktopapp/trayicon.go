//go:build windows || linux

package desktopapp

import _ "embed"

// shellTrayIconPNG is EcoPaste's tray mark shared by the Windows and Linux
// builds. NSGo draws it in the notification area or StatusNotifierItem host.
//
//go:embed assets/tray.png
var shellTrayIconPNG []byte
