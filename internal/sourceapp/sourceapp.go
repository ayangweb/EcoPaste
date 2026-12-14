// Package sourceapp owns the source-application permission model shared by
// clipboard capture, the global shortcut and the settings window. Permissions
// are persisted in SQLite; this package only defines their vocabulary and
// platform defaults.
package sourceapp

import (
	"runtime"
	"strings"
)

// Mode is how clipboard content from one application is handled. It is a set
// of independent flags so one application can combine restrictions, for
// example blocking captures while still pasting plain text.
type Mode uint8

const (
	// ModeAllowed captures content and allows the global shortcut. It is the
	// fallback for applications without a stored permission.
	ModeAllowed Mode = 0
	// ModeBlockCapture keeps the application's copies out of history.
	ModeBlockCapture Mode = 1 << 0
	// ModeBlockWake ignores the global shortcut while the application is
	// frontmost.
	ModeBlockWake Mode = 1 << 1
	// ModeCopyPlain stores copies from the application as plain text, so
	// formatted text loses its HTML and RTF representations.
	ModeCopyPlain Mode = 1 << 2
	// ModePastePlain writes plain text when pasting into the application, so
	// a rich item reaches it without HTML or RTF formatting.
	ModePastePlain Mode = 1 << 3
	// ModeSkipSensitive keeps secret-like content out of history for this
	// application even when the global setting collects secrets.
	ModeSkipSensitive Mode = 1 << 4
	// ModeBlockCaptureAndWake combines the two blocking restrictions.
	ModeBlockCaptureAndWake Mode = ModeBlockCapture | ModeBlockWake
)

// modeFlags lists every known flag with the name used in storage and in the
// settings window.
var modeFlags = []struct {
	mode Mode
	name string
}{
	{ModeBlockCapture, "blockCapture"},
	{ModeBlockWake, "blockWake"},
	{ModeCopyPlain, "copyPlain"},
	{ModePastePlain, "pastePlain"},
	{ModeSkipSensitive, "skipSensitive"},
}

// allModeFlags is the mask of every known bit.
var allModeFlags = ModeBlockCapture | ModeBlockWake | ModeCopyPlain | ModePastePlain | ModeSkipSensitive

// modeNameSeparator joins combined flags in their stored text form.
const modeNameSeparator = "+"

// Has reports whether mode has every flag in flag set.
func (m Mode) Has(flag Mode) bool {
	return m&flag == flag
}

// String returns the stable text form used by SQLite and the settings window.
// Single flags keep their existing names so stored permissions stay readable.
func (m Mode) String() string {
	switch m {
	case ModeAllowed:
		return "allowed"
	case ModeBlockCapture:
		return "blockCapture"
	case ModeBlockWake:
		return "blockWake"
	case ModeBlockCaptureAndWake:
		return "blockCaptureAndWake"
	case ModeCopyPlain:
		return "copyPlain"
	case ModePastePlain:
		return "pastePlain"
	case ModeSkipSensitive:
		return "skipSensitive"
	}
	names := make([]string, 0, len(modeFlags))
	for _, flag := range modeFlags {
		if m.Has(flag.mode) {
			names = append(names, flag.name)
		}
	}
	return strings.Join(names, modeNameSeparator)
}

// ParseMode parses the text form written by String, including the existing
// single-mode names and combined flags joined by "+". It reports false for
// unknown or empty text.
func ParseMode(value string) (Mode, bool) {
	switch value {
	case "allowed":
		return ModeAllowed, true
	case "blockCaptureAndWake":
		return ModeBlockCaptureAndWake, true
	}
	if value == "" {
		return ModeAllowed, false
	}
	mode := ModeAllowed
	for _, part := range strings.Split(value, modeNameSeparator) {
		flag, ok := flagByName(part)
		if !ok {
			return ModeAllowed, false
		}
		mode |= flag
	}
	return mode, true
}

func flagByName(name string) (Mode, bool) {
	for _, flag := range modeFlags {
		if flag.name == name {
			return flag.mode, true
		}
	}
	return ModeAllowed, false
}

// IsMode reports whether mode only contains known flags. ModeAllowed is the
// empty set and is valid.
func IsMode(mode Mode) bool {
	return mode&^allModeFlags == 0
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
