//go:build linux

package desktopapp

import "github.com/ayangweb/EcoPaste/internal/native/linux"

// sendPaste injects Ctrl+V through XTEST after the panel hides; tests replace
// it to verify paste-sound timing without sending input.
var sendPaste = linux.SendPaste
