//go:build darwin

package update

import (
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

// ConfigureUpdaterHTTP installs the NSURLSession transport NSGo's updater
// needs to read the release manifest on macOS in v0.7.0. Call it once in
// main before nsgo.Run, ahead of the automatic check nsgo.Run starts.
//
// NSGo v0.7.0 installs its URLSession client only for downloading an update
// package (apple.EnableHTTPToFile); the in-memory HTTP client the manifest
// is read through stays nil unless one of NSGo's image, audio or media
// services is enabled, so a native AppKit app like EcoPaste fails every
// check with "updater: no HTTP client". NSGo v0.7.1 replaces
// EnableHTTPToFile with EnableUpdateHTTP, which installs both; remove this
// call and internal/native/macos/updater_http.go once go.mod reaches that
// release.
func ConfigureUpdaterHTTP() {
	core.SetUpdaterHTTP(macos.UpdaterHTTP)
}
