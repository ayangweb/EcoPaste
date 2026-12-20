//go:build darwin

package macos

import (
	"strings"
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
		{Cmd: sel("previewSoundPressed:"), Fn: settingsPreviewSoundPressed},
		{Cmd: sel("dataDirPressed:"), Fn: settingsDataDirPressed},
		{Cmd: sel("defaultDataDirPressed:"), Fn: settingsDefaultDataDirPressed},
		{Cmd: sel("accessibilityPermissionPressed:"), Fn: settingsAccessibilityPermissionPressed},
		{Cmd: sel("fullDiskAccessPermissionPressed:"), Fn: settingsFullDiskAccessPermissionPressed},
		{Cmd: sel("copyDiagnosticsPressed:"), Fn: settingsCopyDiagnosticsPressed},
		{Cmd: sel("openLogsPressed:"), Fn: settingsOpenLogsPressed},
		{Cmd: sel("exportBackupPressed:"), Fn: settingsExportBackupPressed},
		{Cmd: sel("importBackupPressed:"), Fn: settingsImportBackupPressed},
		{Cmd: sel("openDataDirPressed:"), Fn: settingsOpenDataDirPressed},
		{Cmd: sel("updateCheckPressed:"), Fn: settingsUpdateCheckPressed},
		{Cmd: sel("openSourcePressed:"), Fn: settingsOpenSourcePressed},
		{Cmd: sel("openIssuesPressed:"), Fn: settingsOpenIssuesPressed},
		{Cmd: sel("shortcutDeletePressed:"), Fn: settingsShortcutDeletePressed},
		{Cmd: sel("pluginCommandPressed:"), Fn: settingsPluginCommandPressed},
		{Cmd: sel("pluginActionPressed:"), Fn: settingsPluginActionPressed},
		{Cmd: sel("pluginDetailPressed:"), Fn: settingsPluginDetailPressed},
		{Cmd: sel("pluginBackPressed:"), Fn: settingsPluginBackPressed},
		{Cmd: sel("pluginFilterChanged:"), Fn: settingsPluginFilterChanged},
		{Cmd: sel("pluginSearchChanged:"), Fn: settingsPluginSearchChanged},
	}
}

func settingsShortcutDeletePressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if recorder := shortcutDeleteButtons[sender]; recorder != nil {
		recorder.clear()
	}
}

func settingsPluginCommandPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	view := settingsViews[sender]
	binding := settingsPluginCommands[sender]
	if view == nil || binding == nil {
		return
	}
	input := make(map[string]any, len(binding.inputs))
	for key, get := range binding.inputs {
		input[key] = get()
	}
	view.cx.Emit("change", presentation.SettingsChange{Path: binding.path, Value: input})
}

func settingsPluginActionPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	binding := settingsPluginActions[sender]
	if binding == nil || binding.view == nil {
		return
	}
	view := binding.view
	if binding.action == "uninstall" {
		name := pluginByID(view.lastValues.Plugins, binding.id).Name
		if name == "" {
			name = pluginCatalogByID(view.lastValues.PluginCatalog, binding.id).Name
		}
		if name == "" {
			name = binding.id
		}
		if !Confirm(i18n.T(i18n.SettingsPluginsUninstallConfirmTitle), name, i18n.T(i18n.SettingsPluginsUninstallConfirmAction)) {
			return
		}
	}
	view.cx.Emit("change", presentation.SettingsChange{Path: binding.path, Value: nil})
}

func pluginCatalogByID(items []presentation.SettingsPluginCatalogItem, id string) presentation.SettingsPluginCatalogItem {
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	return presentation.SettingsPluginCatalogItem{ID: id}
}

func settingsPluginDetailPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	binding := settingsPluginOpenButtons[sender]
	if binding == nil || binding.view == nil {
		return
	}
	binding.view.openPluginDetail(binding.id)
}

func settingsPluginBackPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if view := settingsViews[sender]; view != nil {
		view.closePluginDetail()
	}
}

func settingsPluginFilterChanged(_ objc.ID, _ objc.SEL, sender objc.ID) {
	view := settingsViews[sender]
	if view == nil {
		return
	}
	filter := int(send[int64](sender, sel("selectedSegment")))
	if filter < settingsPluginFilterAll || filter > settingsPluginFilterAvailable || filter == view.pluginFilter {
		return
	}
	view.pluginFilter = filter
	view.rerenderPluginsList(view.lastValues)
}

func settingsPluginSearchChanged(_ objc.ID, _ objc.SEL, sender objc.ID) {
	view := settingsViews[sender]
	if view == nil {
		return
	}
	query := strings.TrimSpace(goString(sender.Send(sel("stringValue"))))
	if query == view.pluginQuery {
		return
	}
	view.pluginQuery = query
	view.rerenderPluginsList(view.lastValues)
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
	if on {
		if id, ok := presentation.ParsePluginEnabledPath(field.path); ok {
			plugin := pluginByID(v.lastValues.Plugins, id)
			name := plugin.Name
			if name == "" {
				name = id
			}
			body := name + "\n\n" + pluginPermissionsText(plugin)
			if !Confirm(i18n.T(i18n.SettingsPluginsConfirmTitle), body, i18n.T(i18n.SettingsPluginsConfirmAction)) {
				sender.Send(sel("setState:"), int64(0))
				return
			}
		}
	}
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
	suppressSettingsPopupHover(sender)
	if field.sound != nil && v.handleSoundCommand(field, field.options[index]) {
		return
	}
	v.layoutPopup(field)
	v.cx.Emit("change", presentation.SettingsChange{Path: field.path, Value: field.options[index]})
}

func settingsDataDirPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	chooseDataDirectory(func(parent string, ok bool) {
		if !ok {
			return
		}
		if !Confirm(i18n.T(i18n.SettingsChangeDataDirTitle),
			i18n.T(i18n.SettingsChangeDataDirBody), i18n.T(i18n.SettingsMigrateConfirm)) {
			return
		}
		v.cx.Emit("change", presentation.SettingsChange{Path: "general.dataDir", Value: parent})
	})
}

var chooseDataDirectory = func(completion func(string, bool)) {
	OpenDataDirectoryPanel(i18n.T(i18n.SettingsChooseDataDir), completion)
}

func settingsDefaultDataDirPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	v := settingsViews[sender]
	if v == nil {
		return
	}
	if !Confirm(i18n.T(i18n.SettingsRestoreDirTitle),
		i18n.T(i18n.SettingsRestoreDirBody), i18n.T(i18n.SettingsMigrateConfirm)) {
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
		v.cx.Emit("copyDiagnostics", true)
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
