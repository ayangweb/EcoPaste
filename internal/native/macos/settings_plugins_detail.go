//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo-icons-kubai"
)

const (
	settingsPluginBackY       = 14.0
	settingsPluginHeroY       = 50.0
	settingsPluginHeroTextX   = settingsRowInset + settingsPluginHeroTile + 14
	settingsPluginControlW    = 180.0
	settingsPluginRowPadTop   = 9.0
	settingsPluginRowTitleY   = 12.0
	settingsPluginRowDescY    = 33.0
	settingsPluginManageRowH  = 42.0
	settingsPluginErrorGap    = 8.0
	settingsPluginHeroDescGap = 10.0
)

func (v *SettingsView) renderPluginDetail(document objc.ID, values presentation.SettingsValues, plugin presentation.SettingsPlugin) {
	top := v.addPluginHero(document, plugin)
	top = v.addPluginStatusSection(document, top, plugin)
	top = v.addPluginPermissionsSection(document, top, plugin)
	if len(plugin.Config) > 0 {
		top = v.addPluginConfigSection(document, top, plugin)
	}
	if len(plugin.Commands) > 0 {
		top = v.addPluginCommandsSection(document, top, plugin)
	}
	v.addPluginManageSection(document, top, values, plugin)
}

func (v *SettingsView) addPluginDetailSectionLabel(document objc.ID, top float64, title string) float64 {
	label := newPluginLabel(title, settingsContentX+4, top, settingsContentWidth-8, 16, settingsSectionFont(),
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
	document.Send(sel("addSubview:"), label)
	return top + settingsPluginSectionTitle
}

func (v *SettingsView) addPluginHero(document objc.ID, plugin presentation.SettingsPlugin) float64 {
	back := v.addSettingsButton(document, settingsContentX+4, settingsPluginBackY, settingsButtonSpec{
		Title:   i18n.SettingsPluginsBack,
		Action:  "pluginBackPressed:",
		Variant: settingsButtonLink,
		Icon:    "chevron.left",
	})
	v.pluginButtons = append(v.pluginButtons, back)

	tint := pluginTintFor(plugin.ID)
	v.addPluginIconTile(document, settingsContentX, settingsPluginHeroY, settingsPluginHeroTile, &tint,
		func() *kubai.Symbol { return kubai.Puzzle() })

	textX := settingsContentX + settingsPluginHeroTextX
	textWidth := settingsContentWidth - settingsPluginHeroTextX
	name := pluginDisplayName(plugin.Name, plugin.ID)
	nameLabel := newPluginLabel(name, textX, settingsPluginHeroY+4, textWidth, 21, pluginSemiboldFont(16), 0, 1)
	document.Send(sel("addSubview:"), nameLabel)

	var metaParts []string
	if plugin.Author != "" {
		metaParts = append(metaParts, plugin.Author)
	}
	if plugin.Version != "" {
		metaParts = append(metaParts, "v"+plugin.Version)
	}
	if len(metaParts) > 0 {
		meta := newPluginLabel(strings.Join(metaParts, " · "), textX, settingsPluginHeroY+28, textWidth, 14,
			systemFont(settingsPluginDescSize), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		document.Send(sel("addSubview:"), meta)
	}

	bottom := settingsPluginHeroY + settingsPluginHeroTile
	if plugin.Description != "" {
		descY := settingsPluginHeroY + settingsPluginHeroTile + settingsPluginHeroDescGap
		descFont := systemFont(12)
		descHeight := pluginWrappedHeight(plugin.Description, descFont, settingsContentWidth, 16.5)
		desc := newPluginLabel(plugin.Description, settingsContentX+2, descY, settingsContentWidth-4, descHeight,
			descFont, objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
		document.Send(sel("addSubview:"), desc)
		bottom = descY + descHeight
	}
	return bottom + 20
}

func (v *SettingsView) addPluginStatusSection(document objc.ID, top float64, plugin presentation.SettingsPlugin) float64 {
	cardTop := v.addPluginDetailSectionLabel(document, top, i18n.T(i18n.SettingsPluginsStatus))
	const rowHeight = 42.0
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: rowHeight},
	})

	addPluginDot(document, settingsContentX+settingsRowInset, cardTop+(rowHeight-settingsPluginDotSize)/2,
		pluginStateDotColor(plugin))
	stateWidth := 200.0
	stateColor := objc.ID(classNSColor).Send(sel("labelColor"))
	if pluginStateFailed(plugin) {
		stateColor = objc.ID(classNSColor).Send(sel("systemRedColor"))
	}
	state := newPluginLabel(pluginStateText(plugin), settingsContentX+settingsRowInset+settingsPluginDotSize+8,
		cardTop+(rowHeight-18)/2, stateWidth, 18, systemFont(13), stateColor, 1)
	document.Send(sel("addSubview:"), state)

	enableText := i18n.T(i18n.SettingsPluginsEnable)
	enableWidth := settingsTextWidth(enableText, systemFont(13)) + 6
	switchX := settingsContentX + settingsContentWidth - settingsRowInset - settingsSwitchWidth
	enable := newPluginLabel(enableText, switchX-8-enableWidth, cardTop+(rowHeight-18)/2, enableWidth, 18,
		systemFont(13), objc.ID(classNSColor).Send(sel("labelColor")), 1)
	enable.Send(sel("setAlignment:"), textAlignmentRight)
	document.Send(sel("addSubview:"), enable)

	control := objc.ID(class("NSSwitch")).Send(sel("new"))
	control.Send(sel("setControlSize:"), int64(2))
	control.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: switchX, Y: cardTop + (rowHeight-settingsSwitchHeight)/2},
		Size:   CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
	})
	control.Send(sel("setState:"), boolInt(plugin.Enabled))
	control.Send(sel("setTarget:"), settingsTarget)
	control.Send(sel("setAction:"), sel("toggleChanged:"))
	control.Send(sel("setAccessibilityLabel:"), nsString(enableText))
	id := plugin.ID
	v.addField(document, control, &settingsField{
		path: presentation.PluginEnabledPath(id), kind: "bool", control: control,
		get: func(s presentation.SettingsValues) any { return pluginByID(s.Plugins, id).Enabled },
	})

	bottom := cardTop + rowHeight
	if plugin.Error != "" {
		bottom = v.addPluginErrorBanner(document, bottom+settingsPluginErrorGap, plugin.Error)
	}
	return bottom + settingsGroupGap
}

func (v *SettingsView) addPluginErrorBanner(document objc.ID, top float64, message string) float64 {
	const (
		iconSize = 14.0
		iconX    = settingsRowInset
		textX    = iconX + iconSize + 8
	)
	textWidth := settingsContentWidth - textX - settingsRowInset
	font := systemFont(12)
	textHeight := pluginWrappedHeight(message, font, textWidth, 17)
	height := max(42, textHeight+24)
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: top},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	image := systemSymbol("exclamationmark.triangle.fill")
	image.Send(sel("setSize:"), CGSize{Width: iconSize, Height: iconSize})
	icon := objc.ID(class("NSImageView")).Send(sel("new"))
	icon.Send(sel("setImage:"), image)
	icon.Send(sel("setImageScaling:"), int64(2))
	icon.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("systemRedColor")))
	icon.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + iconX, Y: top + (height-iconSize)/2},
		Size:   CGSize{Width: iconSize, Height: iconSize},
	})
	icon.Send(sel("setAccessibilityHidden:"), true)
	document.Send(sel("addSubview:"), icon)
	icon.Send(sel("release"))
	label := newPluginLabel(message, settingsContentX+textX, top+(height-textHeight)/2, textWidth, textHeight,
		font, objc.ID(classNSColor).Send(sel("labelColor")), 0)
	document.Send(sel("addSubview:"), label)
	return top + height
}

func (v *SettingsView) addPluginPermissionsSection(document objc.ID, top float64, plugin presentation.SettingsPlugin) float64 {
	cardTop := v.addPluginDetailSectionLabel(document, top, i18n.T(i18n.SettingsPluginsPermissions))
	if len(plugin.Permissions) == 0 {
		addSettingsListCard(document, CGRect{
			Origin: CGPoint{X: settingsContentX, Y: cardTop},
			Size:   CGSize{Width: settingsContentWidth, Height: settingsPluginManageRowH},
		})
		label := newPluginLabel(i18n.T(i18n.SettingsPluginsNoPermission), settingsContentX+settingsRowInset,
			cardTop+(settingsPluginManageRowH-18)/2, settingsContentWidth-2*settingsRowInset, 18, systemFont(13),
			objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		document.Send(sel("addSubview:"), label)
		return cardTop + settingsPluginManageRowH + settingsGroupGap
	}
	const paddingY = 12.0
	innerX := settingsContentX + settingsRowInset
	innerRight := settingsContentX + settingsContentWidth - settingsRowInset
	type placement struct {
		x, y float64
		text string
	}
	placements := make([]placement, 0, len(plugin.Permissions))
	x, y := innerX, cardTop+paddingY
	for _, permission := range plugin.Permissions {
		text := pluginPermissionName(permission)
		width := pluginTagWidth(text)
		if x > innerX && x+width > innerRight {
			x = innerX
			y += settingsPluginTagHeight + settingsPluginTagRhythm
		}
		placements = append(placements, placement{x: x, y: y, text: text})
		x += width + settingsPluginTagRhythm
	}
	height := y + settingsPluginTagHeight + paddingY - cardTop
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	for _, item := range placements {
		addPluginTag(document, item.x, item.y, item.text)
	}
	return cardTop + height + settingsGroupGap
}

func pluginFieldDescriptionHeight(description string) float64 {
	if description == "" {
		return 0
	}
	return pluginWrappedHeight(description, systemFont(settingsPluginDescSize),
		settingsContentWidth-2*settingsRowInset, settingsPluginDescLine)
}

func (v *SettingsView) addPluginConfigSection(document objc.ID, top float64, plugin presentation.SettingsPlugin) float64 {
	cardTop := v.addPluginDetailSectionLabel(document, top, i18n.T(i18n.SettingsPluginsConfiguration))
	heights := make([]float64, len(plugin.Config))
	total := 0.0
	for index, field := range plugin.Config {
		height := settingsRowHeight + pluginFieldDescriptionHeight(field.Description)
		heights[index] = height
		total += height
	}
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: total},
	})
	rowTop := cardTop
	for index, config := range plugin.Config {
		if index > 0 {
			v.addPluginSeparator(document, rowTop-1)
		}
		v.addPluginConfigRow(document, rowTop, heights[index], plugin.ID, config)
		rowTop += heights[index]
	}
	return cardTop + total + settingsGroupGap
}

func (v *SettingsView) addPluginConfigRow(document objc.ID, rowTop, rowHeight float64, pluginID string, config presentation.SettingsPluginField) {
	width := settingsContentWidth - 2*settingsRowInset - settingsPluginControlW - 12
	title := newPluginLabel(config.Title, settingsContentX+settingsRowInset, rowTop+settingsPluginRowTitleY,
		width, 18, systemFont(13), objc.ID(classNSColor).Send(sel("labelColor")), 1)
	document.Send(sel("addSubview:"), title)
	if config.Description != "" {
		descHeight := rowHeight - settingsRowHeight
		desc := newPluginLabel(config.Description, settingsContentX+settingsRowInset, rowTop+settingsPluginRowDescY,
			settingsContentWidth-2*settingsRowInset, descHeight, systemFont(settingsPluginDescSize),
			objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
		document.Send(sel("addSubview:"), desc)
	}

	id := pluginID
	key := config.Key
	path := presentation.PluginConfigPath(id, key)
	right := settingsContentX + settingsContentWidth - settingsRowInset
	controlX := right - settingsPluginControlW
	controlY := rowTop + settingsPluginRowPadTop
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
			Origin: CGPoint{X: right - settingsSwitchWidth, Y: controlY},
			Size:   CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
		})
		control.Send(sel("setState:"), boolInt(pluginFieldBool(config.Value)))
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
			Origin: CGPoint{X: controlX, Y: controlY},
			Size:   CGSize{Width: settingsPluginControlW, Height: settingsPopupHeight},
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
		input.setFrame(controlX, controlY, settingsPluginControlW, settingsControlHeight)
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

func pluginRunButtonWidth() float64 {
	return settingsButtonMeasuredWidth(settingsButtonOutline, i18n.T(i18n.SettingsPluginsRun), 0, 0)
}

func pluginCommandHeight(command presentation.SettingsPluginCommand) float64 {
	descHeight := pluginFieldDescriptionHeight(command.Description)
	if len(command.Inputs) == 0 {
		return settingsRowHeight + descHeight
	}
	height := 12 + settingsPluginTitleLine
	if command.Description != "" {
		height += 2 + descHeight
	}
	for _, input := range command.Inputs {
		height += 10 + 16
		if input.Description != "" {
			height += 2 + pluginFieldDescriptionHeight(input.Description)
		}
		height += 4 + settingsControlHeight
	}
	height += 10 + settingsButtonHeight + 12
	return height
}

func (v *SettingsView) addPluginCommandsSection(document objc.ID, top float64, plugin presentation.SettingsPlugin) float64 {
	cardTop := v.addPluginDetailSectionLabel(document, top, i18n.T(i18n.SettingsPluginsCommands))
	heights := make([]float64, len(plugin.Commands))
	total := 0.0
	for index, command := range plugin.Commands {
		heights[index] = pluginCommandHeight(command)
		total += heights[index]
	}
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: total},
	})
	rowTop := cardTop
	for index, command := range plugin.Commands {
		if index > 0 {
			v.addPluginSeparator(document, rowTop-1)
		}
		v.addPluginCommandBlock(document, rowTop, plugin, command)
		rowTop += heights[index]
	}
	return cardTop + total + settingsGroupGap
}

func (v *SettingsView) addPluginCommandBlock(document objc.ID, rowTop float64, plugin presentation.SettingsPlugin, command presentation.SettingsPluginCommand) {
	contentX := settingsContentX + settingsRowInset
	contentWidth := settingsContentWidth - 2*settingsRowInset
	right := settingsContentX + settingsContentWidth - settingsRowInset
	runText := i18n.T(i18n.SettingsPluginsRun)
	getters := map[string]func() any{}

	var runY float64
	if len(command.Inputs) == 0 {
		width := contentWidth - pluginRunButtonWidth() - 12
		title := newPluginLabel(command.Title, contentX, rowTop+settingsPluginRowTitleY, width, 18,
			pluginMediumFont(13), objc.ID(classNSColor).Send(sel("labelColor")), 1)
		document.Send(sel("addSubview:"), title)
		if command.Description != "" {
			descHeight := pluginFieldDescriptionHeight(command.Description)
			desc := newPluginLabel(command.Description, contentX, rowTop+settingsPluginRowDescY,
				contentWidth, descHeight, systemFont(settingsPluginDescSize),
				objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
			document.Send(sel("addSubview:"), desc)
		}
		runY = rowTop + settingsPluginRowPadTop
	} else {
		y := rowTop + 12
		title := newPluginLabel(command.Title, contentX, y, contentWidth, settingsPluginTitleLine,
			pluginMediumFont(13), objc.ID(classNSColor).Send(sel("labelColor")), 1)
		document.Send(sel("addSubview:"), title)
		y += settingsPluginTitleLine
		if command.Description != "" {
			y += 2
			descHeight := pluginFieldDescriptionHeight(command.Description)
			desc := newPluginLabel(command.Description, contentX, y, contentWidth, descHeight,
				systemFont(settingsPluginDescSize), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
			document.Send(sel("addSubview:"), desc)
			y += descHeight
		}
		for _, input := range command.Inputs {
			y += 10
			label := newPluginLabel(input.Title, contentX, y, contentWidth, 16, pluginMediumFont(12),
				objc.ID(classNSColor).Send(sel("labelColor")), 1)
			document.Send(sel("addSubview:"), label)
			y += 16
			if input.Description != "" {
				y += 2
				descHeight := pluginFieldDescriptionHeight(input.Description)
				desc := newPluginLabel(input.Description, contentX, y, contentWidth, descHeight,
					systemFont(settingsPluginDescSize), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
				document.Send(sel("addSubview:"), desc)
				y += descHeight
			}
			y += 4
			var field *textInput
			if input.Type == "password" {
				field = newSecureTextInput(settingsControlHeight)
			} else {
				field = newTextInput(settingsControlHeight)
			}
			field.setFrame(contentX, y, contentWidth, settingsControlHeight)
			if input.Placeholder != "" {
				field.setPlaceholder(input.Placeholder)
			}
			field.setStringValue(pluginFieldString(input.Value))
			field.setAccessibilityLabel(input.Title)
			document.Send(sel("addSubview:"), field.control)
			field.control.Send(sel("release"))
			v.commandInputs = append(v.commandInputs, field)
			current := field
			getters[input.Key] = func() any { return current.stringValue() }
			y += settingsControlHeight
		}
		y += 10
		runY = y
	}

	button := v.addSettingsButton(document, 0, runY, settingsButtonSpec{
		Text:      runText,
		Action:    "pluginCommandPressed:",
		Variant:   settingsButtonOutline,
		RightEdge: right,
	})
	button.Send(sel("setAccessibilityLabel:"), nsString(i18n.Tf(i18n.SettingsPluginsRunA11y, command.Title)))
	v.pluginButtons = append(v.pluginButtons, button)
	if plugin.State != "running" {
		hint := i18n.T(i18n.SettingsPluginsRunDisabledHint)
		button.Send(sel("setEnabled:"), false)
		button.Send(sel("setToolTip:"), nsString(hint))
		button.Send(sel("setAccessibilityHelp:"), nsString(hint))
	}
	settingsPluginCommands[button] = &settingsPluginCommandBinding{
		view:   v,
		path:   presentation.PluginCommandPath(plugin.ID, command.ID),
		inputs: getters,
	}
}

func (v *SettingsView) addPluginManageSection(document objc.ID, top float64, values presentation.SettingsValues, plugin presentation.SettingsPlugin) {
	cardTop := v.addPluginDetailSectionLabel(document, top, i18n.T(i18n.SettingsPluginsManage))
	type manageRow struct {
		title      string
		detail     string
		buttonText string
		action     string
		variant    settingsButtonVariant
	}
	var rows []manageRow
	item := pluginCatalogByID(values.PluginCatalog, plugin.ID)
	installedVersion := plugin.Version
	if installedVersion == "" {
		installedVersion = item.InstalledVersion
	}
	if item.AvailableVersion != "" {
		detail := i18n.Tf(i18n.SettingsPluginsLocalPackageDetail, installedVersion, item.AvailableVersion)
		if item.UpdateAvailable {
			rows = append(rows, manageRow{
				title:      i18n.Tf(i18n.SettingsPluginsUpdateRowTitle, item.AvailableVersion),
				detail:     detail,
				buttonText: i18n.T(i18n.SettingsPluginsUpdate),
				action:     "install",
				variant:    settingsButtonPrimary,
			})
		} else {
			rows = append(rows, manageRow{
				title:      i18n.T(i18n.SettingsPluginsReinstallRowTitle),
				detail:     detail,
				buttonText: i18n.T(i18n.SettingsPluginsReinstall),
				action:     "install",
				variant:    settingsButtonOutline,
			})
		}
	}
	rows = append(rows, manageRow{
		title:      i18n.T(i18n.SettingsPluginsUninstallTitle),
		detail:     i18n.T(i18n.SettingsPluginsUninstallDetail),
		buttonText: i18n.T(i18n.SettingsPluginsUninstall),
		action:     "uninstall",
		variant:    settingsButtonDestructive,
	})

	heights := make([]float64, len(rows))
	total := 0.0
	for index, row := range rows {
		height := settingsPluginManageRowH + pluginFieldDescriptionHeight(row.detail)
		heights[index] = height
		total += height
	}
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: total},
	})
	rowTop := cardTop
	for index, row := range rows {
		if index > 0 {
			v.addPluginSeparator(document, rowTop-1)
		}
		buttonWidth := settingsButtonMeasuredWidth(row.variant, row.buttonText, 0, 0)
		title := newPluginLabel(row.title, settingsContentX+settingsRowInset, rowTop+settingsPluginRowTitleY,
			settingsContentWidth-2*settingsRowInset-buttonWidth-12, 18, systemFont(13),
			objc.ID(classNSColor).Send(sel("labelColor")), 1)
		document.Send(sel("addSubview:"), title)
		if row.detail != "" {
			descHeight := heights[index] - settingsPluginManageRowH
			desc := newPluginLabel(row.detail, settingsContentX+settingsRowInset, rowTop+settingsPluginRowDescY,
				settingsContentWidth-2*settingsRowInset, descHeight, systemFont(settingsPluginDescSize),
				objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 0)
			document.Send(sel("addSubview:"), desc)
		}
		v.addPluginActionButton(document, settingsContentX+settingsContentWidth-settingsRowInset,
			rowTop+settingsPluginRowPadTop, row.buttonText, plugin.ID, row.action, row.variant)
		rowTop += heights[index]
	}
}
