//go:build darwin

package macos

import (
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// SystemVersion is the macOS version and build reported by NSProcessInfo.
type SystemVersion struct {
	Version string
	Build   string
}

// OperatingSystemVersion returns the running macOS version.
func OperatingSystemVersion() SystemVersion {
	var text string
	apple.WithAutoreleasePool(func() {
		info := objc.ID(class("NSProcessInfo")).Send(sel("processInfo"))
		text = goString(info.Send(sel("operatingSystemVersionString")))
	})
	version, build := parseSystemVersion(text)
	return SystemVersion{Version: version, Build: build}
}

// parseSystemVersion accepts NSProcessInfo's "Version 15.1 (Build 24B83)"
// form and degrades to the raw string when the format changes.
func parseSystemVersion(text string) (version, build string) {
	text = strings.TrimSpace(text)
	if text == "Version" {
		text = ""
	} else if strings.HasPrefix(text, "Version ") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "Version "))
	}
	if index := strings.LastIndex(text, " (Build "); index >= 0 && strings.HasSuffix(text, ")") {
		version = strings.TrimSpace(text[:index])
		build = strings.TrimSpace(text[index+len(" (Build ") : len(text)-1])
		return version, build
	}
	return text, ""
}
