//go:build windows

package desktopapp

import "github.com/ayangweb/EcoPaste/internal/native/windows"

// sendPaste is the native keystroke injection used after hiding the panel;
// tests replace it to verify paste-sound timing without sending input.
var sendPaste = windows.SendPaste
