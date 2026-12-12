// Package sourceapp owns the source-application permission model shared by
// clipboard capture, the global shortcut and the settings window. Permissions
// are persisted in SQLite; this package only defines their vocabulary and
// platform defaults.
package sourceapp

import "runtime"

// Mode is how clipboard content from one application is handled.
type Mode string

const (
	// ModeAllowed captures content and allows the global shortcut. It is the
	// fallback for applications without a stored permission.
	ModeAllowed Mode = "allowed"
	// ModeBlockCapture keeps the application's copies out of history.
	ModeBlockCapture Mode = "blockCapture"
	// ModeBlockWake ignores the global shortcut while the application is
	// frontmost.
	ModeBlockWake Mode = "blockWake"
	// ModeBlockCaptureAndWake applies both restrictions at once.
	ModeBlockCaptureAndWake Mode = "blockCaptureAndWake"
)

// IsMode reports whether mode is one of the four supported states.
func IsMode(mode Mode) bool {
	switch mode {
	case ModeAllowed, ModeBlockCapture, ModeBlockWake, ModeBlockCaptureAndWake:
		return true
	}
	return false
}

// Origin records who owns the stored permission. A system row is seeded by
// the app and was never changed by the user; a user row keeps the user's
// explicit choice, including "allowed" for an application that the platform
// blocks by default.
type Origin string

const (
	OriginSystem Origin = "system"
	OriginUser   Origin = "user"
)

// IsOrigin reports whether origin is a known permission source.
func IsOrigin(origin Origin) bool {
	return origin == OriginSystem || origin == OriginUser
}

// AppInfo is the platform-independent identity of one desktop application.
// Platform layers discover it from their own application registry.
type AppInfo struct {
	BundleID string
	Name     string
	Path     string
}

// Permission is one application's effective handling and where it came from.
type Permission struct {
	AppID  string
	Mode   Mode
	Origin Origin
}

const (
	keychainAccessBundleID = "com.apple.keychainaccess"
	passwordsBundleID      = "com.apple.Passwords"
)

// Defaults returns the permissions seeded on every installation. macOS keeps
// its password managers out of clipboard history by default; other platforms
// have no preconfigured application.
func Defaults() []Permission {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return []Permission{
		{AppID: keychainAccessBundleID, Mode: ModeBlockCapture, Origin: OriginSystem},
		{AppID: passwordsBundleID, Mode: ModeBlockCapture, Origin: OriginSystem},
	}
}

// DefaultMode returns the platform mode for an application before any user
// override. It is used to describe system defaults, not as a runtime fallback
// for stored records.
func DefaultMode(id string) Mode {
	if runtime.GOOS == "darwin" {
		switch id {
		case keychainAccessBundleID, passwordsBundleID:
			return ModeBlockCapture
		}
	}
	return ModeAllowed
}
