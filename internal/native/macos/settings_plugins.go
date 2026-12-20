//go:build darwin

package macos

import (
	"fmt"
	"slices"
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

type settingsPluginActionBinding struct {
	view   *SettingsView
	path   string
	id     string
	action string
}

var (
	settingsPluginCommands = map[objc.ID]*settingsPluginCommandBinding{}
	settingsPluginActions  = map[objc.ID]*settingsPluginActionBinding{}
)

func newPluginLabel(text string, x, y, width, height float64, font objc.ID, color objc.ID, lines int64) objc.ID {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(text))
	label.Send(sel("setFont:"), font)
	if color != 0 {
		label.Send(sel("setTextColor:"), color)
	}
	if lines > 1 {
		label.Send(sel("setLineBreakMode:"), int64(4))
		label.Send(sel("setMaximumNumberOfLines:"), lines)
	} else {
		label.Send(sel("setLineBreakMode:"), int64(4))
		label.Send(sel("setMaximumNumberOfLines:"), int64(1))
	}
	label.Send(sel("setFrame:"), CGRect{Origin: CGPoint{X: x, Y: y}, Size: CGSize{Width: width, Height: height}})
	return label
}

func (v *SettingsView) buildPluginsPage() {
	document := v.newPage("plugins")
	v.pluginLabels = map[string]settingsPluginLabels{}
	empty := newPluginLabel(i18n.T(i18n.SettingsPluginsEmpty), settingsContentX+4, 24, settingsContentWidth-8, 18, systemFont(13), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
	document.Send(sel("addSubview:"), empty)
	v.pluginsDocument = document
	v.finishPage(document)
}

func pluginsStructureSignature(values presentation.SettingsValues) string {
	var b strings.Builder
	for _, plugin := range values.Plugins {
		fmt.Fprintf(&b, "P|%s|%s|%s|%s|%v|", plugin.ID, plugin.Name, plugin.Version, plugin.Description, plugin.Permissions)
		for _, field := range plugin.Config {
			fmt.Fprintf(&b, "C|%s|%s|%s|%s|%s|%v|%v|%v|", field.Key, field.Type, field.Title, field.Description, field.Placeholder, field.Required, field.Min, field.Max)
			for _, option := range field.Options {
				fmt.Fprintf(&b, "o|%s|%s|", option.Value, option.Label)
			}
		}
		for _, command := range plugin.Commands {
			fmt.Fprintf(&b, "K|%s|%s|%s|", command.ID, command.Title, command.Description)
			for _, input := range command.Inputs {
				fmt.Fprintf(&b, "i|%s|%s|%s|%s|%s|%v|", input.Key, input.Type, input.Title, input.Description, input.Placeholder, input.Required)
			}
		}
	}
	for _, item := range values.PluginCatalog {
		fmt.Fprintf(&b, "G|%s|%s|%s|%v|%s|%s|", item.ID, item.Name, item.Description, item.Installed, item.InstalledVersion, item.AvailableVersion)
	}
	return b.String()
}

// applyPlugins renders the installed plugin list and official catalog, and
// rebuilds the page only when its structure changes (install/uninstall/update)
// so editing config inputs does not lose focus.
func (v *SettingsView) applyPlugins(values presentation.SettingsValues) {
	if v.pluginsDocument == 0 {
		return
	}
	signature := pluginsStructureSignature(values)
	if v.pluginsRendered && signature == v.pluginsSignature {
		return
	}
	v.pluginsSignature = signature
	v.pluginsRendered = true
	document := v.pluginsDocument
	subviews := send[objc.ID](document, sel("subviews"))
	for index := int(send[uint](subviews, sel("count"))) - 1; index >= 0; index-- {
		view := send[objc.ID](subviews, sel("objectAtIndex:"), uint(index))
		view.Send(sel("removeFromSuperview"))
	}
	v.cleanupPluginControls()
	previous := v.currentTab
	v.currentTab = "plugins"
	top := 18.0
	v.addDynamicSectionLabel(document, top, i18n.T(i18n.SettingsPluginsInstalled))
	top += 24
	if len(values.Plugins) == 0 {
		addSettingsListCard(document, CGRect{
			Origin: CGPoint{X: settingsContentX, Y: top},
			Size:   CGSize{Width: settingsContentWidth, Height: settingsRowHeight},
		})
		empty := newPluginLabel(i18n.T(i18n.SettingsPluginsEmpty), settingsContentX+settingsRowInset, top+(settingsRowHeight-18)/2,
			settingsContentWidth-2*settingsRowInset, 18, systemFont(13), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		document.Send(sel("addSubview:"), empty)
		top += settingsRowHeight + settingsGroupGap
	}
	for _, plugin := range values.Plugins {
		top = v.addPluginCard(document, top, plugin)
	}
	v.addDynamicSectionLabel(document, top, i18n.T(i18n.SettingsPluginsCatalog))
	top += 24
	if len(values.PluginCatalog) == 0 {
		addSettingsListCard(document, CGRect{
			Origin: CGPoint{X: settingsContentX, Y: top},
			Size:   CGSize{Width: settingsContentWidth, Height: settingsRowHeight},
		})
		emptyCatalog := newPluginLabel(i18n.T(i18n.SettingsPluginsCatalogEmptyLocal), settingsContentX+settingsRowInset, top+(settingsRowHeight-18)/2,
			settingsContentWidth-2*settingsRowInset, 18, systemFont(13), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		document.Send(sel("addSubview:"), emptyCatalog)
		top += settingsRowHeight + settingsGroupGap
	}
	for _, item := range values.PluginCatalog {
		top = v.addPluginCatalogCard(document, top, item)
	}
	v.finishPage(document)
	v.currentTab = previous
	if previous == "plugins" {
		v.resizeWindow(true)
	}
}

func (v *SettingsView) cleanupPluginControls() {
	for _, field := range v.fields {
		if field.tab != "plugins" || field.kind == "removed" {
			continue
		}
		if field.control != 0 {
			field.control.Send(sel("removeFromSuperview"))
			delete(settingsViews, field.control)
		}
		if field.kind == "popup" && field.control != 0 {
			discardSettingsPopup(field.control)
		}
		if field.input != nil {
			field.input.dispose()
			field.input = nil
		}
		field.control = 0
		field.kind = "removed"
	}
	for control, binding := range settingsPluginCommands {
		if binding.view == v {
			delete(settingsPluginCommands, control)
		}
	}
	for control, binding := range settingsPluginActions {
		if binding.view == v {
			delete(settingsPluginActions, control)
		}
	}
	for _, input := range v.commandInputs {
		if input != nil {
			input.control.Send(sel("removeFromSuperview"))
			input.dispose()
		}
	}
	v.commandInputs = nil
	for _, button := range v.pluginButtons {
		discardSettingsButton(button)
		delete(settingsViews, button)
	}
	v.buttons = slices.DeleteFunc(v.buttons, func(button objc.ID) bool {
		return settingsButtons[button] == nil
	})
	v.pluginButtons = nil
	v.pluginLabels = map[string]settingsPluginLabels{}
}

func (v *SettingsView) addDynamicSectionLabel(document objc.ID, top float64, text string) {
	label := newPluginLabel(text, settingsContentX+4, top, settingsContentWidth-8, 16, settingsSectionFont(),
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
	document.Send(sel("addSubview:"), label)
}

func (v *SettingsView) addPluginCatalogCard(document objc.ID, top float64, item presentation.SettingsPluginCatalogItem) float64 {
	const cardHeight = 76.0
	cardTop := top
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: cardHeight},
	})
	title := item.Name
	if title == "" {
		title = item.ID
	}
	if item.Installed && item.InstalledVersion != "" {
		title += " · v" + item.InstalledVersion
	}
	reserved := 100.0
	if item.Installed && item.AvailableVersion != "" {
		reserved = 156.0
	} else if item.Installed {
		reserved = 90.0
	}
	textWidth := settingsContentWidth - 2*settingsRowInset - reserved
	titleLabel := newPluginLabel(title, settingsContentX+settingsRowInset, cardTop+10, textWidth, 18, systemFont(13), 0, 1)
	document.Send(sel("addSubview:"), titleLabel)
	desc := item.Description
	if desc == "" {
		desc = "—"
	}
	descLabel := newPluginLabel(desc, settingsContentX+settingsRowInset, cardTop+30, textWidth, 34, systemFont(11),
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 2)
	document.Send(sel("addSubview:"), descLabel)
	right := settingsContentX + settingsContentWidth - settingsRowInset
	buttonY := cardTop + (cardHeight-settingsButtonHeight)/2
	if item.Installed {
		uninstall := v.addPluginActionButton(document, right, buttonY, i18n.T(i18n.SettingsPluginsUninstall), item.ID, "uninstall")
		if item.AvailableVersion != "" {
			uninstallFrame := send[CGRect](uninstall, sel("frame"))
			label := i18n.T(i18n.SettingsPluginsReinstall)
			if item.AvailableVersion != item.InstalledVersion {
				label = i18n.T(i18n.SettingsPluginsUpdate)
			}
			v.addPluginActionButton(document, uninstallFrame.Origin.X-8, buttonY, label, item.ID, "install")
		}
	} else {
		v.addPluginActionButton(document, right, buttonY, i18n.T(i18n.SettingsPluginsInstall), item.ID, "install")
	}
	return cardTop + cardHeight + 12
}

func (v *SettingsView) addPluginActionButton(document objc.ID, right, y float64, text, pluginID, action string) objc.ID {
	button := v.addSettingsButton(document, 0, y, settingsButtonSpec{
		Text:      text,
		Action:    "pluginActionPressed:",
		Variant:   settingsButtonOutline,
		RightEdge: right,
	})
	v.pluginButtons = append(v.pluginButtons, button)
	settingsPluginActions[button] = &settingsPluginActionBinding{
		view:   v,
		path:   presentation.PluginActionPath(pluginID, action),
		id:     pluginID,
		action: action,
	}
	return button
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
		v.populatePopup(field, pluginFieldString(config.Value))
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
		input.setStringValue(pluginFieldString(config.Value))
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
	v.pluginButtons = append(v.pluginButtons, button)
	settingsPluginCommands[button] = &settingsPluginCommandBinding{
		view:   v,
		path:   presentation.PluginCommandPath(pluginID, command.ID),
		inputs: inputs,
	}
}
