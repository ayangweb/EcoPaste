//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type settingsPluginLabels struct {
	status      objc.ID
	permissions objc.ID
}

func (v *SettingsView) buildPluginsPage() {
	document := v.newPage("plugins")
	empty := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.SettingsPluginsEmpty)))
	empty.Send(sel("setFont:"), systemFont(13))
	empty.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	empty.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + 4, Y: 24},
		Size:   CGSize{Width: settingsContentWidth - 8, Height: 18},
	})
	document.Send(sel("addSubview:"), empty)
	v.bindString(empty, i18n.SettingsPluginsEmpty)
	v.pluginsDocument = document
	v.finishPage(document)
}

// applyPlugins builds the plugin list the first time plugin data arrives. The
// page is created with every window, but plugin discovery finishes before the
// settings model is loaded, so the list normally renders in one pass.
func (v *SettingsView) applyPlugins(values presentation.SettingsValues) {
	if v.pluginsRendered || v.pluginsDocument == 0 || len(values.Plugins) == 0 {
		return
	}
	v.pluginsRendered = true
	document := v.pluginsDocument
	subviews := send[objc.ID](document, sel("subviews"))
	for index := int(send[uint](subviews, sel("count"))) - 1; index >= 0; index-- {
		view := send[objc.ID](subviews, sel("objectAtIndex:"), uint(index))
		view.Send(sel("removeFromSuperview"))
	}
	top := 18.0
	for _, plugin := range values.Plugins {
		top = v.addPluginCard(document, top, plugin)
	}
	previous := v.currentTab
	v.currentTab = "plugins"
	v.finishPage(document)
	v.currentTab = previous
	if previous == "plugins" {
		v.resizeWindow(true)
	}
}

func (v *SettingsView) addPluginCard(document objc.ID, top float64, plugin presentation.SettingsPlugin) float64 {
	title := plugin.Name
	if title == "" {
		title = plugin.ID
	}
	if plugin.Version != "" {
		title += " · v" + plugin.Version
	}
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(title))
	label.Send(sel("setFont:"), settingsSectionFont())
	label.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	label.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + 4, Y: top},
		Size:   CGSize{Width: settingsContentWidth - 8, Height: 16},
	})
	document.Send(sel("addSubview:"), label)

	cardTop := top + 24
	height := 4 * settingsRowHeight
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	for row := 1; row < 4; row++ {
		v.addCardSeparatorOffset(document, cardTop, float64(row)*settingsRowHeight)
	}

	description := plugin.Description
	if description == "" {
		description = "—"
	}
	desc := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(description))
	desc.Send(sel("setFont:"), systemFont(12))
	desc.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	desc.Send(sel("setLineBreakMode:"), int64(0))
	desc.Send(sel("setMaximumNumberOfLines:"), int64(2))
	desc.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: settingsRowTop(cardTop, 0) + 6},
		Size:   CGSize{Width: settingsContentWidth - 2*settingsRowInset, Height: settingsRowHeight - 12},
	})
	document.Send(sel("addSubview:"), desc)

	status := v.addDynamicRowLabel(document, settingsRowTop(cardTop, 1), pluginStatusText(plugin))
	permissions := v.addDynamicRowLabel(document, settingsRowTop(cardTop, 2), pluginPermissionsText(plugin))
	v.pluginLabels[plugin.ID] = settingsPluginLabels{status: status, permissions: permissions}

	id := plugin.ID
	v.addLabelText(document, settingsRowTop(cardTop, 3), settingsContentWidth-2*settingsRowInset-100,
		func() string { return i18n.T(i18n.SettingsPluginsEnable) })
	control := objc.ID(class("NSSwitch")).Send(sel("new"))
	control.Send(sel("setControlSize:"), int64(2))
	control.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{
			X: settingsContentX + settingsContentWidth - settingsRowInset - settingsSwitchWidth,
			Y: settingsRowTop(cardTop, 3) + (settingsRowHeight-settingsSwitchHeight)/2,
		},
		Size: CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
	})
	control.Send(sel("setTarget:"), settingsTarget)
	control.Send(sel("setAction:"), sel("toggleChanged:"))
	control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsEnable)))
	v.bindText(func() {
		control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsEnable)))
	})
	v.addField(document, control, &settingsField{
		path: presentation.PluginEnabledPath(id), kind: "bool", control: control,
		get: func(s presentation.SettingsValues) any { return pluginByID(s.Plugins, id).Enabled },
	})
	return cardTop + height + settingsGroupGap
}

func (v *SettingsView) addDynamicRowLabel(content objc.ID, rowTop float64, text string) objc.ID {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(text))
	label.Send(sel("setFont:"), systemFont(13))
	label.Send(sel("setLineBreakMode:"), int64(4))
	label.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: rowTop + (settingsRowHeight-18)/2},
		Size:   CGSize{Width: settingsContentWidth - 2*settingsRowInset, Height: 18},
	})
	content.Send(sel("addSubview:"), label)
	return label
}

func (v *SettingsView) refreshPluginLabels(values presentation.SettingsValues) {
	for _, plugin := range values.Plugins {
		labels, ok := v.pluginLabels[plugin.ID]
		if !ok {
			continue
		}
		labels.status.Send(sel("setStringValue:"), nsString(pluginStatusText(plugin)))
		labels.permissions.Send(sel("setStringValue:"), nsString(pluginPermissionsText(plugin)))
	}
}

func pluginByID(plugins []presentation.SettingsPlugin, id string) presentation.SettingsPlugin {
	for _, plugin := range plugins {
		if plugin.ID == id {
			return plugin
		}
	}
	return presentation.SettingsPlugin{ID: id}
}

func pluginStatusText(plugin presentation.SettingsPlugin) string {
	state := i18n.T(i18n.Key("settings.plugins.state." + plugin.State))
	text := i18n.T(i18n.SettingsPluginsStatus) + ": " + state
	if plugin.Error != "" {
		text += " — " + plugin.Error
	}
	return text
}

func pluginPermissionsText(plugin presentation.SettingsPlugin) string {
	prefix := i18n.T(i18n.SettingsPluginsPermissions) + ": "
	if len(plugin.Permissions) == 0 {
		return prefix + i18n.T(i18n.SettingsPluginsNoPermission)
	}
	names := make([]string, 0, len(plugin.Permissions))
	for _, permission := range plugin.Permissions {
		key := i18n.Key("settings.plugins.permission." + permission)
		name := i18n.T(key)
		if name == string(key) {
			name = permission
		}
		names = append(names, name)
	}
	return prefix + strings.Join(names, "、")
}
