//go:build darwin

package macos

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type settingsPluginLabels struct {
	status      objc.ID
	permissions objc.ID
}

type settingsPluginCommandBinding struct {
	view   *SettingsView
	path   string
	inputs map[string]func() any
}

var settingsPluginCommands = map[objc.ID]*settingsPluginCommandBinding{}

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
	previous := v.currentTab
	v.currentTab = "plugins"
	top := 18.0
	v.lastValues = values
	for _, plugin := range values.Plugins {
		top = v.addPluginCard(document, top, plugin)
	}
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
	commandRows := 0
	for _, command := range plugin.Commands {
		commandRows += len(command.Inputs) + 1
	}
	rows := 4 + len(plugin.Config) + commandRows
	height := float64(rows) * settingsRowHeight
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	for row := 1; row < rows; row++ {
		v.addCardSeparatorOffset(document, cardTop, float64(row)*settingsRowHeight)
	}
	for index, config := range plugin.Config {
		v.addPluginConfigRow(document, cardTop, 4+index, plugin.ID, config)
	}
	row := 4 + len(plugin.Config)
	for _, command := range plugin.Commands {
		getters := map[string]func() any{}
		for _, input := range command.Inputs {
			getters[input.Key] = v.addPluginCommandInputRow(document, cardTop, row, input)
			row++
		}
		v.addPluginCommandRow(document, cardTop, row, plugin.ID, command, getters)
		row++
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

func (v *SettingsView) addPluginConfigRow(document objc.ID, cardTop float64, row int, pluginID string, config presentation.SettingsPluginField) {
	rowTop := settingsRowTop(cardTop, row)
	width := settingsContentWidth - 2*settingsRowInset - pluginConfigControlWidth - 12
	titleY := rowTop + 7
	if config.Description == "" {
		titleY = rowTop + (settingsRowHeight-18)/2
	}
	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(config.Title))
	title.Send(sel("setFont:"), systemFont(13))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	title.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: titleY},
		Size:   CGSize{Width: width, Height: 18},
	})
	document.Send(sel("addSubview:"), title)
	if config.Description != "" {
		desc := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(config.Description))
		desc.Send(sel("setFont:"), systemFont(11))
		desc.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
		desc.Send(sel("setLineBreakMode:"), int64(4))
		desc.Send(sel("setFrame:"), CGRect{
			Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: rowTop + 24},
			Size:   CGSize{Width: width, Height: 14},
		})
		document.Send(sel("addSubview:"), desc)
	}

	id := pluginID
	key := config.Key
	path := presentation.PluginConfigPath(id, key)
	controlX := settingsContentX + settingsContentWidth - settingsRowInset - pluginConfigControlWidth
	getValue := func(s presentation.SettingsValues) any {
		field := pluginConfigField(pluginByID(s.Plugins, id), key)
		if field == nil {
			return nil
		}
		return field.Value
	}
	switch config.Type {
	case "boolean":
		control := objc.ID(class("NSSwitch")).Send(sel("new"))
		control.Send(sel("setControlSize:"), int64(2))
		control.Send(sel("setFrame:"), CGRect{
			Origin: CGPoint{X: controlX + pluginConfigControlWidth - settingsSwitchWidth, Y: rowTop + (settingsRowHeight-settingsSwitchHeight)/2},
			Size:   CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
		})
		control.Send(sel("setTarget:"), settingsTarget)
		control.Send(sel("setAction:"), sel("toggleChanged:"))
		control.Send(sel("setAccessibilityLabel:"), nsString(config.Title))
		v.addField(document, control, &settingsField{
			path: path, kind: "bool", control: control,
			get: func(s presentation.SettingsValues) any { return pluginFieldBool(getValue(s)) },
		})
	case "select":
		options := make([]settingsOption, 0, len(config.Options))
		for _, option := range config.Options {
			options = append(options, settingsOption{Title: option.Label, Value: option.Value})
		}
		control := newSettingsPopup(CGRect{
			Origin: CGPoint{X: controlX, Y: rowTop + (settingsRowHeight-settingsPopupHeight)/2},
			Size:   CGSize{Width: pluginConfigControlWidth, Height: settingsPopupHeight},
		})
		control.Send(sel("setTarget:"), settingsTarget)
		control.Send(sel("setAction:"), sel("popupChanged:"))
		field := &settingsField{
			path: path, kind: "popup", control: control, choices: options,
			get: func(s presentation.SettingsValues) any { return pluginFieldString(getValue(s)) },
		}
		v.addField(document, control, field)
		v.populatePopup(field, pluginFieldString(getValue(v.lastValues)))
		control.Send(sel("setAccessibilityLabel:"), nsString(config.Title))
	case "password", "number", "string", "text":
		var input *textInput
		if config.Type == "password" {
			input = newSecureTextInput(settingsControlHeight)
		} else {
			input = newTextInput(settingsControlHeight)
		}
		input.setFrame(controlX, rowTop+(settingsRowHeight-settingsControlHeight)/2, pluginConfigControlWidth, settingsControlHeight)
		if config.Placeholder != "" {
			input.setPlaceholder(config.Placeholder)
		}
		input.setStringValue(pluginFieldString(getValue(v.lastValues)))
		input.setAccessibilityLabel(config.Title)
		save := func() {
			value := input.stringValue()
			if value == pluginFieldString(getValue(v.lastValues)) {
				return
			}
			v.cx.Emit("change", presentation.SettingsChange{Path: path, Value: value})
		}
		input.setReturnHandler(save)
		input.setEndEditingHandler(save)
		v.addField(document, input.control, &settingsField{
			path: path, kind: "text", control: input.control, input: input,
			get: func(s presentation.SettingsValues) any { return getValue(s) },
		})
	}
}

const pluginConfigControlWidth = 180.0

func pluginConfigField(plugin presentation.SettingsPlugin, key string) *presentation.SettingsPluginField {
	for index := range plugin.Config {
		if plugin.Config[index].Key == key {
			return &plugin.Config[index]
		}
	}
	return nil
}

func pluginFieldString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func pluginFieldBool(value any) bool {
	typed, _ := value.(bool)
	return typed
}

func (v *SettingsView) addPluginCommandInputRow(document objc.ID, cardTop float64, row int, input presentation.SettingsPluginField) func() any {
	rowTop := settingsRowTop(cardTop, row)
	width := settingsContentWidth - 2*settingsRowInset - pluginConfigControlWidth - 12
	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(input.Title))
	title.Send(sel("setFont:"), systemFont(13))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	title.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: rowTop + (settingsRowHeight-18)/2},
		Size:   CGSize{Width: width, Height: 18},
	})
	document.Send(sel("addSubview:"), title)

	controlX := settingsContentX + settingsContentWidth - settingsRowInset - pluginConfigControlWidth
	var field *textInput
	if input.Type == "password" {
		field = newSecureTextInput(settingsControlHeight)
	} else {
		field = newTextInput(settingsControlHeight)
	}
	field.setFrame(controlX, rowTop+(settingsRowHeight-settingsControlHeight)/2, pluginConfigControlWidth, settingsControlHeight)
	if input.Placeholder != "" {
		field.setPlaceholder(input.Placeholder)
	}
	field.setStringValue(pluginFieldString(input.Value))
	field.setAccessibilityLabel(input.Title)
	field.control.Send(sel("setTag:"), int64(len(v.fields)+1))
	document.Send(sel("addSubview:"), field.control)
	field.control.Send(sel("release"))
	v.commandInputs = append(v.commandInputs, field)
	return func() any { return field.stringValue() }
}

func (v *SettingsView) addPluginCommandRow(document objc.ID, cardTop float64, row int, pluginID string, command presentation.SettingsPluginCommand, inputs map[string]func() any) {
	rowTop := settingsRowTop(cardTop, row)
	width := settingsContentWidth - 2*settingsRowInset - 120
	titleY := rowTop + 7
	if command.Description == "" {
		titleY = rowTop + (settingsRowHeight-18)/2
	}
	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(command.Title))
	title.Send(sel("setFont:"), systemFont(13))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	title.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: titleY},
		Size:   CGSize{Width: width, Height: 18},
	})
	document.Send(sel("addSubview:"), title)
	if command.Description != "" {
		desc := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(command.Description))
		desc.Send(sel("setFont:"), systemFont(11))
		desc.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
		desc.Send(sel("setLineBreakMode:"), int64(4))
		desc.Send(sel("setFrame:"), CGRect{
			Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: rowTop + 24},
			Size:   CGSize{Width: width, Height: 14},
		})
		document.Send(sel("addSubview:"), desc)
	}
	button := v.addSettingsButton(document, 0, rowTop+(settingsRowHeight-settingsButtonHeight)/2, settingsButtonSpec{
		Text:      command.Title,
		Action:    "pluginCommandPressed:",
		Variant:   settingsButtonOutline,
		RightEdge: settingsContentX + settingsContentWidth - settingsRowInset,
	})
	settingsPluginCommands[button] = &settingsPluginCommandBinding{
		view:   v,
		path:   presentation.PluginCommandPath(pluginID, command.ID),
		inputs: inputs,
	}
}
