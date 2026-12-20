//go:build darwin

package macos

import (
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo-icons-kubai"
)

const (
	settingsPluginSearchY      = 18.0
	settingsPluginSearchHeight = 28.0
	settingsPluginFilterY      = 54.0
	settingsPluginFilterHeight = 24.0
	settingsPluginListTop      = 96.0
	settingsPluginRowHeight    = 72.0
	settingsPluginSectionTitle = 24.0
)

const (
	settingsPluginFilterAll = iota
	settingsPluginFilterInstalled
	settingsPluginFilterAvailable
)

func (v *SettingsView) renderPluginList(document objc.ID, values presentation.SettingsValues) {
	v.renderPluginHeader(document)
	v.renderPluginListContent(document, values)
}

func (v *SettingsView) renderPluginHeader(document objc.ID) {
	search := objc.ID(class("NSSearchField")).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX, Y: settingsPluginSearchY},
		Size:   CGSize{Width: settingsContentWidth, Height: settingsPluginSearchHeight},
	})
	search.Send(sel("setControlSize:"), int64(0))
	search.Send(sel("setFont:"), systemFont(13))
	search.Send(sel("setPlaceholderString:"), nsString(i18n.T(i18n.SettingsPluginsSearch)))
	search.Send(sel("setStringValue:"), nsString(v.pluginQuery))
	search.Send(sel("setTarget:"), settingsTarget)
	search.Send(sel("setAction:"), sel("pluginSearchChanged:"))
	search.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsSearch)))
	cell := search.Send(sel("cell"))
	cell.Send(sel("setSendsWholeSearchString:"), false)
	cell.Send(sel("setSendsSearchStringImmediately:"), true)
	document.Send(sel("addSubview:"), search)
	search.Send(sel("release"))
	settingsViews[search] = v
	v.pluginSearch = search

	filter := objc.ID(class("NSSegmentedControl")).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX, Y: settingsPluginFilterY},
		Size:   CGSize{Width: settingsContentWidth, Height: settingsPluginFilterHeight},
	})
	filter.Send(sel("setSegmentCount:"), int64(3))
	filter.Send(sel("setControlSize:"), int64(0))
	filter.Send(sel("setSegmentStyle:"), int64(1))
	labels := []i18n.Key{
		i18n.SettingsPluginsFilterAll,
		i18n.SettingsPluginsFilterInstalled,
		i18n.SettingsPluginsFilterAvailable,
	}
	for index, key := range labels {
		filter.Send(sel("setLabel:forSegment:"), nsString(i18n.T(key)), int64(index))
		filter.Send(sel("setWidth:forSegment:"), settingsContentWidth/float64(len(labels)), int64(index))
	}
	filter.Send(sel("setSelectedSegment:"), int64(v.pluginFilter))
	filter.Send(sel("setTarget:"), settingsTarget)
	filter.Send(sel("setAction:"), sel("pluginFilterChanged:"))
	filter.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsFilterA11y)))
	document.Send(sel("addSubview:"), filter)
	filter.Send(sel("release"))
	settingsViews[filter] = v
	v.pluginFilterControl = filter
}

func pluginMatchesQuery(query string, fields ...string) bool {
	if query == "" {
		return true
	}
	needle := strings.ToLower(query)
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}

// pluginFilterValues splits installed plugins from installable catalog items
// and applies the active scope and search query. Catalog items that are
// already installed live only in the installed list, so a plugin never shows
// up twice on the same screen.
func pluginFilterValues(values presentation.SettingsValues, filter int, query string) ([]presentation.SettingsPlugin, []presentation.SettingsPluginCatalogItem) {
	var installed []presentation.SettingsPlugin
	var available []presentation.SettingsPluginCatalogItem
	if filter != settingsPluginFilterAvailable {
		for _, plugin := range values.Plugins {
			if pluginMatchesQuery(query, plugin.Name, plugin.Description, plugin.ID, plugin.Author) {
				installed = append(installed, plugin)
			}
		}
	}
	if filter != settingsPluginFilterInstalled {
		for _, item := range values.PluginCatalog {
			if item.Installed || !pluginMatchesQuery(query, item.Name, item.Description, item.ID) {
				continue
			}
			available = append(available, item)
		}
	}
	return installed, available
}

func (v *SettingsView) renderPluginListContent(document objc.ID, values presentation.SettingsValues) {
	query := strings.TrimSpace(v.pluginQuery)
	filter := v.pluginFilter
	installed, available := pluginFilterValues(values, filter, query)
	showInstalled := filter != settingsPluginFilterAvailable
	showAvailable := filter != settingsPluginFilterInstalled

	if query == "" && len(values.Plugins) == 0 && len(values.PluginCatalog) == 0 {
		v.addPluginEmptyCard(document, settingsPluginListTop, "blocks",
			i18n.T(i18n.SettingsPluginsEmpty), i18n.T(i18n.SettingsPluginsCatalogEmptyLocal))
		return
	}

	emptyKind := "search"
	emptyTitle := i18n.T(i18n.SettingsPluginsNoResults)
	emptyHint := i18n.T(i18n.SettingsPluginsNoResultsHint)
	if query != "" {
		if (!showInstalled || len(installed) == 0) && (!showAvailable || len(available) == 0) {
			cardTop := v.addPluginEmptyCard(document, settingsPluginListTop, emptyKind, emptyTitle, emptyHint)
			_ = cardTop
			return
		}
		if showInstalled && len(installed) == 0 {
			showInstalled = false
		}
		if showAvailable && len(available) == 0 {
			showAvailable = false
		}
	} else if showAvailable && len(available) == 0 && len(values.PluginCatalog) > 0 && len(values.Plugins) > 0 {
		showAvailable = false
	}

	top := settingsPluginListTop
	if showInstalled {
		top = v.addPluginSectionLabel(document, top, i18n.T(i18n.SettingsPluginsInstalled), len(installed))
		if len(installed) == 0 {
			top = v.addPluginEmptyCard(document, top, "blocks",
				i18n.T(i18n.SettingsPluginsInstalledEmpty), i18n.T(i18n.SettingsPluginsInstalledEmptyHint))
		} else {
			top = v.addInstalledPluginsCard(document, top, installed, values.PluginCatalog)
		}
		top += settingsGroupGap
	}
	if showAvailable {
		top = v.addPluginSectionLabel(document, top, i18n.T(i18n.SettingsPluginsCatalog), len(available))
		if len(available) == 0 {
			title := i18n.T(i18n.SettingsPluginsCatalogAllInstalled)
			hint := ""
			kind := "check"
			if len(values.PluginCatalog) == 0 {
				title = i18n.T(i18n.SettingsPluginsEmpty)
				hint = i18n.T(i18n.SettingsPluginsCatalogEmptyLocal)
				kind = "blocks"
			}
			top = v.addPluginEmptyCard(document, top, kind, title, hint)
		} else {
			top = v.addCatalogPluginsCard(document, top, available)
		}
	}
}

func (v *SettingsView) addPluginSectionLabel(document objc.ID, top float64, title string, count int) float64 {
	label := newPluginLabel(title, settingsContentX+4, top, settingsContentWidth-48, 16, settingsSectionFont(),
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
	document.Send(sel("addSubview:"), label)
	countLabel := newPluginLabel(strconv.Itoa(count), settingsContentX+settingsContentWidth-44, top, 40, 16,
		settingsSectionFont(), objc.ID(classNSColor).Send(sel("tertiaryLabelColor")), 1)
	countLabel.Send(sel("setAlignment:"), textAlignmentRight)
	document.Send(sel("addSubview:"), countLabel)
	return top + settingsPluginSectionTitle
}

func pluginEmptySymbol(kind string) func() *kubai.Symbol {
	switch kind {
	case "search":
		return func() *kubai.Symbol { return kubai.BlocksSearch() }
	case "check":
		return func() *kubai.Symbol { return kubai.BlocksCheck() }
	default:
		return func() *kubai.Symbol { return kubai.Blocks() }
	}
}

func (v *SettingsView) addPluginEmptyCard(document objc.ID, cardTop float64, kind, title, hint string) float64 {
	const (
		tileSize = settingsPluginTileSize
		textX    = settingsRowInset + tileSize + 12
	)
	textWidth := settingsContentWidth - textX - settingsRowInset
	hintFont := systemFont(settingsPluginDescSize)
	hintHeight := 0.0
	if hint != "" {
		hintHeight = pluginWrappedHeight(hint, hintFont, textWidth, settingsPluginDescLine)
	}
	contentHeight := settingsPluginTitleLine
	if hint != "" {
		contentHeight += 2 + hintHeight
	}
	cardHeight := max(64, contentHeight+24)
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: cardHeight},
	})
	if kind == "" {
		kind = "blocks"
	}
	v.addPluginIconTile(document, settingsContentX+settingsRowInset, cardTop+(cardHeight-tileSize)/2,
		tileSize, nil, pluginEmptySymbol(kind))
	textY := cardTop + (cardHeight-contentHeight)/2
	titleLabel := newPluginLabel(title, settingsContentX+textX, textY, textWidth, settingsPluginTitleLine,
		pluginMediumFont(settingsPluginTitleSize), 0, 1)
	document.Send(sel("addSubview:"), titleLabel)
	if hint != "" {
		hintLabel := newPluginLabel(hint, settingsContentX+textX, textY+settingsPluginTitleLine+2,
			textWidth, hintHeight, hintFont, objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 2)
		document.Send(sel("addSubview:"), hintLabel)
	}
	return cardTop + cardHeight
}

func (v *SettingsView) addPluginSeparator(document objc.ID, y float64) {
	separator := objc.ID(classNSBox).Send(sel("new"))
	separator.Send(sel("setBoxType:"), int64(2))
	separator.Send(sel("setTitlePosition:"), int64(0))
	separator.Send(sel("setBorderColor:"), settingsSeparatorColor())
	separator.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: settingsContentX + settingsRowInset, Y: y},
		Size:   CGSize{Width: settingsContentWidth - 2*settingsRowInset, Height: 1},
	})
	document.Send(sel("addSubview:"), separator)
	separator.Send(sel("release"))
}

func (v *SettingsView) addInstalledPluginsCard(document objc.ID, cardTop float64, plugins []presentation.SettingsPlugin, catalog []presentation.SettingsPluginCatalogItem) float64 {
	height := float64(len(plugins)) * settingsPluginRowHeight
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	for index := 1; index < len(plugins); index++ {
		v.addPluginSeparator(document, cardTop+float64(index)*settingsPluginRowHeight-1)
	}
	for index, plugin := range plugins {
		v.addInstalledPluginRow(document, cardTop+float64(index)*settingsPluginRowHeight, plugin, catalog)
	}
	return cardTop + height
}

func (v *SettingsView) addInstalledPluginRow(document objc.ID, rowTop float64, plugin presentation.SettingsPlugin, catalog []presentation.SettingsPluginCatalogItem) {
	row := newSettingsPluginRow(v, plugin.ID, settingsContentX, rowTop, settingsContentWidth, settingsPluginRowHeight)
	document.Send(sel("addSubview:"), row)
	row.Send(sel("release"))
	state := settingsPluginRows[row]

	const (
		iconX     = settingsRowInset
		iconSize  = settingsPluginTileSize
		textX     = iconX + iconSize + 12
		linkSize  = 24.0
		linkX     = settingsContentWidth - settingsRowInset - linkSize
		switchX   = linkX - 6 - settingsSwitchWidth
		textWidth = switchX - textX - 10
		nameY     = 10.0
		descY     = 30.0
		statusY   = 48.0
		controlY  = (settingsPluginRowHeight - settingsControlHeight) / 2
	)
	tint := pluginTintFor(plugin.ID)
	v.addPluginIconTile(row, iconX, (settingsPluginRowHeight-iconSize)/2, iconSize, &tint,
		func() *kubai.Symbol { return kubai.Puzzle() })

	name := pluginDisplayName(plugin.Name, plugin.ID)
	nameFont := pluginMediumFont(settingsPluginTitleSize)
	versionText := ""
	if plugin.Version != "" {
		versionText = "v" + plugin.Version
	}
	versionWidth := 0.0
	if versionText != "" {
		versionWidth = settingsTextWidth(versionText, systemFont(settingsPluginDescSize)) + 5
	}
	nameWidth := min(settingsTextWidth(name, nameFont)+6, textWidth-versionWidth)
	nameLabel := newPluginLabel(name, textX, nameY, nameWidth, settingsPluginTitleLine, nameFont, 0, 1)
	row.Send(sel("addSubview:"), nameLabel)
	if versionText != "" {
		versionLabel := newPluginLabel(versionText, textX+nameWidth+4, nameY+2, textWidth-nameWidth-4, 14,
			systemFont(settingsPluginDescSize), objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		row.Send(sel("addSubview:"), versionLabel)
	}

	description := plugin.Description
	if description == "" {
		description = "—"
	}
	descLabel := newPluginLabel(description, textX, descY, textWidth, 15, systemFont(settingsPluginDescSize),
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
	row.Send(sel("addSubview:"), descLabel)

	statusColor := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if pluginStateFailed(plugin) {
		statusColor = objc.ID(classNSColor).Send(sel("systemRedColor"))
	}
	addPluginDot(row, textX, statusY+2, pluginStateDotColor(plugin))
	stateText := pluginStateText(plugin)
	statusLabel := newPluginLabel(stateText, textX+settingsPluginDotSize+4, statusY, textWidth-settingsPluginDotSize-4, 15,
		systemFont(settingsPluginDescSize), statusColor, 1)
	row.Send(sel("addSubview:"), statusLabel)

	item := pluginCatalogByID(catalog, plugin.ID)
	if item.UpdateAvailable && item.AvailableVersion != "" {
		updateX := textX + settingsPluginDotSize + 4 + settingsTextWidth(stateText, systemFont(settingsPluginDescSize)) + 10
		remaining := textX + textWidth - updateX
		if remaining > 36 {
			updateText := i18n.Tf(i18n.SettingsPluginsUpdateAvailable, item.AvailableVersion)
			updateLabel := newPluginLabel(updateText, updateX, statusY, remaining, 15,
				systemFont(settingsPluginDescSize), objc.ID(classNSColor).Send(sel("controlAccentColor")), 1)
			row.Send(sel("addSubview:"), updateLabel)
		}
	}

	switchView := objc.ID(class("NSSwitch")).Send(sel("new"))
	switchView.Send(sel("setControlSize:"), int64(2))
	switchView.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: switchX, Y: controlY},
		Size:   CGSize{Width: settingsSwitchWidth, Height: settingsSwitchHeight},
	})
	switchView.Send(sel("setState:"), boolInt(plugin.Enabled))
	switchView.Send(sel("setTarget:"), settingsTarget)
	switchView.Send(sel("setAction:"), sel("toggleChanged:"))
	switchView.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsEnable)))
	id := plugin.ID
	v.addField(row, switchView, &settingsField{
		path: presentation.PluginEnabledPath(id), kind: "bool", control: switchView,
		get: func(s presentation.SettingsValues) any { return pluginByID(s.Plugins, id).Enabled },
	})
	state.switchView = switchView

	link := newSettingsIconButton("chevron.right", linkSize, true)
	link.Send(sel("setTarget:"), settingsTarget)
	link.Send(sel("setAction:"), sel("pluginDetailPressed:"))
	link.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: linkX, Y: controlY},
		Size:   CGSize{Width: linkSize, Height: linkSize},
	})
	link.Send(sel("setAccessibilityLabel:"), nsString(i18n.Tf(i18n.SettingsPluginsDetailsA11y, name)))
	row.Send(sel("addSubview:"), link)
	link.Send(sel("release"))
	settingsViews[link] = v
	v.buttons = append(v.buttons, link)
	v.pluginButtons = append(v.pluginButtons, link)
	settingsPluginOpenButtons[link] = &settingsPluginOpenBinding{view: v, id: plugin.ID}
	state.linkView = link
}

func (v *SettingsView) addCatalogPluginsCard(document objc.ID, cardTop float64, items []presentation.SettingsPluginCatalogItem) float64 {
	height := float64(len(items)) * settingsPluginRowHeight
	addSettingsListCard(document, CGRect{
		Origin: CGPoint{X: settingsContentX, Y: cardTop},
		Size:   CGSize{Width: settingsContentWidth, Height: height},
	})
	for index := 1; index < len(items); index++ {
		v.addPluginSeparator(document, cardTop+float64(index)*settingsPluginRowHeight-1)
	}
	for index, item := range items {
		v.addCatalogPluginRow(document, cardTop+float64(index)*settingsPluginRowHeight, item)
	}
	return cardTop + height
}

func (v *SettingsView) addCatalogPluginRow(document objc.ID, rowTop float64, item presentation.SettingsPluginCatalogItem) {
	const (
		iconX    = settingsRowInset
		iconSize = settingsPluginTileSize
		textX    = iconX + iconSize + 12
	)
	tint := pluginTintFor(item.ID)
	v.addPluginIconTile(document, settingsContentX+iconX, rowTop+(settingsPluginRowHeight-iconSize)/2, iconSize, &tint,
		func() *kubai.Symbol { return kubai.Puzzle() })

	button := v.addPluginActionButton(document, settingsContentX+settingsContentWidth-settingsRowInset,
		rowTop+(settingsPluginRowHeight-settingsButtonHeight)/2, i18n.T(i18n.SettingsPluginsInstall), item.ID, "install", settingsButtonOutline)
	buttonWidth := send[CGRect](button, sel("frame")).Size.Width
	textWidth := settingsContentWidth - textX - settingsRowInset - buttonWidth - 12

	name := pluginDisplayName(item.Name, item.ID)
	nameFont := pluginMediumFont(settingsPluginTitleSize)
	versionText := ""
	if item.AvailableVersion != "" {
		versionText = "v" + item.AvailableVersion
	}
	versionWidth := 0.0
	if versionText != "" {
		versionWidth = settingsTextWidth(versionText, systemFont(settingsPluginDescSize)) + 5
	}
	nameWidth := min(settingsTextWidth(name, nameFont)+6, textWidth-versionWidth)

	description := item.Description
	if description == "" {
		description = "—"
	}
	descFont := systemFont(settingsPluginDescSize)
	descLines := min(pluginWrappedLines(description, descFont, textWidth), 2)
	descHeight := float64(max(descLines, 1)) * settingsPluginDescLine
	contentHeight := settingsPluginTitleLine + 3 + descHeight
	textY := rowTop + (settingsPluginRowHeight-contentHeight)/2

	nameLabel := newPluginLabel(name, settingsContentX+textX, textY, nameWidth, settingsPluginTitleLine, nameFont, 0, 1)
	document.Send(sel("addSubview:"), nameLabel)
	if versionText != "" {
		versionLabel := newPluginLabel(versionText, settingsContentX+textX+nameWidth+4, textY+2,
			textWidth-nameWidth-4, 14, systemFont(settingsPluginDescSize),
			objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 1)
		document.Send(sel("addSubview:"), versionLabel)
	}
	descLabel := newPluginLabel(description, settingsContentX+textX, textY+settingsPluginTitleLine+3,
		textWidth, descHeight, descFont, objc.ID(classNSColor).Send(sel("secondaryLabelColor")), 2)
	document.Send(sel("addSubview:"), descLabel)
}

func (v *SettingsView) addPluginActionButton(document objc.ID, right, y float64, text, pluginID, action string, variant settingsButtonVariant) objc.ID {
	button := v.addSettingsButton(document, 0, y, settingsButtonSpec{
		Text:      text,
		Action:    "pluginActionPressed:",
		Variant:   variant,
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
