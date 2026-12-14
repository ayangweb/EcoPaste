//go:build darwin

package macos

import (
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

func (v *SettingsView) copyDiagnostics() {
	state := PermissionStatuses()
	report := formatDiagnosticReport(diagnosticVersion(), diagnosticSystemVersion(),
		v.lastValues.DataDir, state.Accessibility, state.FullDiskAccess)
	if writePlainText(report) {
		v.notices.show(Notice{Kind: NoticeSuccess, Title: i18n.T(i18n.SettingsCopied)}, time.Now())
	} else {
		v.notices.show(Notice{Kind: NoticeError, Title: i18n.T(i18n.SettingsCopyFailed)}, time.Now())
	}
}

func diagnosticVersion() string {
	version := core.App().Version
	if version == "" {
		version = i18n.T(i18n.SettingsDevBuild)
	}
	return "EcoPaste " + version
}

func diagnosticSystemVersion() string {
	info := objc.ID(class("NSProcessInfo")).Send(sel("processInfo"))
	text := goString(info.Send(sel("operatingSystemVersionString")))
	if text == "" {
		return i18n.T(i18n.SettingsMacOSUnknown)
	}
	return "macOS " + strings.TrimPrefix(text, "Version ")
}

func formatDiagnosticReport(version, system, dataDir string, accessibility, fullDisk core.PermissionStatus) string {
	return i18n.Tf(i18n.SettingsReport, version, system, dataDir,
		permissionText(accessibility), permissionText(fullDisk))
}

func permissionText(status core.PermissionStatus) string {
	key := i18n.PermissionUnknown
	switch status {
	case core.PermissionGranted:
		key = i18n.PermissionGranted
	case core.PermissionDenied:
		key = i18n.PermissionNotGranted
	case core.PermissionNotAsked:
		key = i18n.PermissionNotAsked
	case core.PermissionUnavailable:
		key = i18n.PermissionUnavailable
	case core.PermissionLimited:
		key = i18n.PermissionLimited
	case core.PermissionNotGated:
		key = i18n.PermissionNotGated
	}
	return i18n.T(key)
}

func writePlainText(text string) bool {
	pasteboard := generalPasteboard()
	pasteboard.Send(sel("clearContents"))
	return pasteboard.Send(sel("setString:forType:"), nsString(text), nsString(TypeString)) != 0
}
