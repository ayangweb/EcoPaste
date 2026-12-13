//go:build darwin

package macos

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

func emitSettingsChange(sender objc.ID, path string, value any) {
	if v := settingsViews[sender]; v != nil {
		v.cx.Emit("change", presentation.SettingsChange{Path: path, Value: value})
	}
}

func registerSettingsTargets() {
	target, err := objc.RegisterClass("EcoPasteSettingsTarget", class("NSObject"), nil, nil, settingsTargetMethods())
	if err != nil {
		panic(err)
	}
	settingsTarget = objc.ID(target).Send(sel("new"))
}

func settingsTargetMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("toggleChanged:"), Fn: settingsToggleChanged},
		{Cmd: sel("popupChanged:"), Fn: settingsPopupChanged},
		{Cmd: sel("dataDirPressed:"), Fn: settingsDataDirPressed},
		{Cmd: sel("defaultDataDirPressed:"), Fn: settingsDefaultDataDirPressed},
		{Cmd: sel("accessibilityPermissionPressed:"), Fn: settingsAccessibilityPermissionPressed},
		{Cmd: sel("fullDiskAccessPermissionPressed:"), Fn: settingsFullDiskAccessPermissionPressed},
		{Cmd: sel("copyDiagnosticsPressed:"), Fn: settingsCopyDiagnosticsPressed},
		{Cmd: sel("openLogsPressed:"), Fn: settingsOpenLogsPressed},
		{Cmd: sel("exportBackupPressed:"), Fn: settingsExportBackupPressed},
		{Cmd: sel("importBackupPressed:"), Fn: settingsImportBackupPressed},
		{Cmd: sel("openDataDirPressed:"), Fn: settingsOpenDataDirPressed},
		{Cmd: sel("storageUsagePressed:"), Fn: settingsStorageUsagePressed},
		{Cmd: sel("cleanCachePressed:"), Fn: settingsCleanCachePressed},
		{Cmd: sel("updateCheckPressed:"), Fn: settingsUpdateCheckPressed},
		{Cmd: sel("openSourcePressed:"), Fn: settingsOpenSourcePressed},
		{Cmd: sel("openIssuesPressed:"), Fn: settingsOpenIssuesPressed},
		{Cmd: sel("resetSettingsPressed:"), Fn: settingsResetPressed},
		{Cmd: sel("shortcutDeletePressed:"), Fn: settingsShortcutDeletePressed},
	}
}

func settingsShortcutDeletePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if recorder := shortcutDeleteButtons[sender]; recorder != nil {
		recorder.clear()
	}
}

func settingsToggleChanged(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	field := v.fieldFor(sender)
	if field == nil {
		return
	}
	on := send[int64](sender, sel("state")) == 1
	v.cx.Emit("change", presentation.SettingsChange{Path: field.path, Value: on})
}

func settingsPopupChanged(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	field := v.fieldFor(sender)
	if field == nil {
		return
	}
	index := int(send[int64](sender, sel("indexOfSelectedItem")))
	if index < 0 || index >= len(field.options) {
		return
	}
	v.layoutPopup(field)
	suppressSettingsPopupHover(sender)
	v.cx.Emit("change", presentation.SettingsChange{Path: field.path, Value: field.options[index]})
}

func settingsDataDirPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	parent, ok := OpenDataDirectoryPanel(i18n.T(i18n.SettingsChooseDataDir))
	if !ok {
		return
	}
	if !Confirm(i18n.T(i18n.SettingsChangeDataDirTitle),
		i18n.T(i18n.SettingsChangeDataDirBody), i18n.T(i18n.SettingsMigrateRestart)) {
		return
	}
	v.cx.Emit("change", presentation.SettingsChange{Path: "general.dataDir", Value: parent})
}

func settingsDefaultDataDirPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	if !Confirm(i18n.T(i18n.SettingsRestoreDirTitle),
		i18n.T(i18n.SettingsRestoreDirBody), i18n.T(i18n.SettingsMigrateRestart)) {
		return
	}
	v.cx.Emit("change", presentation.SettingsChange{Path: "general.defaultDataDir", Value: true})
}

func settingsAccessibilityPermissionPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if view := settingsViews[sender]; view != nil {
		view.cx.Emit("requestPermission", core.PermissionAccessibility)
	}
}

func settingsFullDiskAccessPermissionPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if view := settingsViews[sender]; view != nil {
		view.cx.Emit("requestPermission", core.PermissionFullDiskAccess)
	}
}

func refreshOpenPermissionLabels() {
	settingsTabMu.Lock()
	views := make([]*SettingsView, 0, len(settingsOpenViews))
	for view := range settingsOpenViews {
		views = append(views, view)
	}
	settingsTabMu.Unlock()
	for _, view := range views {
		if view.currentTab == "general" {
			view.refreshPermissionLabels()
		}
	}
}

func settingsCopyDiagnosticsPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if v := settingsViews[sender]; v != nil {
		v.copyDiagnostics()
	}
}

func settingsOpenLogsPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "logs.open", true)
}

func settingsExportBackupPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "backup.export", true)
}

func settingsImportBackupPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "backup.import", true)
}

func settingsOpenDataDirPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "storage.open", true)
}

func settingsStorageUsagePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "storage.usage", true)
}

func settingsCleanCachePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if settingsViews[sender] == nil {
		return
	}
	if !Confirm(i18n.T(i18n.CleanCacheTitle),
		i18n.T(i18n.CleanCacheBody), i18n.T(i18n.CleanCacheConfirm)) {
		return
	}
	emitSettingsChange(sender, "storage.clean", true)
}

func settingsUpdateCheckPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	emitSettingsChange(sender, "update.check", true)
}

func settingsOpenSourcePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	openSettingsLink(sender, SourceURL)
}

func settingsOpenIssuesPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	openSettingsLink(sender, IssuesURL)
}

func openSettingsLink(sender objc.ID, url string) {
	if err := OpenURL(url); err != nil {
		if view := settingsViews[sender]; view != nil {
			view.notices.show(Notice{Kind: NoticeError, Title: i18n.T(i18n.ErrorOpenLink), Message: err.Error()}, time.Now())
		}
	}
}

func settingsResetPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if settingsViews[sender] == nil {
		return
	}
	if !Confirm(i18n.T(i18n.SettingsResetTitle),
		i18n.T(i18n.SettingsResetBody), i18n.T(i18n.SettingsResetConfirm)) {
		return
	}
	emitSettingsChange(sender, "settings.reset", true)
}
