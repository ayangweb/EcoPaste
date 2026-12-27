package desktopui

import (
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	pluginIconSize     core.Points = 38
	pluginHeroTileSize core.Points = 48
	pluginControlWidth core.Points = 180
	pluginFieldRowGap              = 10
	pluginActionRadius             = ui.RadiusFull
)

type pluginButtonSpec struct {
	text     func() string
	testID   string
	variant  ui.ButtonVariant
	disabled func() bool
	onPress  func()
}

func pluginButton(spec pluginButtonSpec) ui.Button {
	return ui.Button{
		TextFunc:  spec.text,
		Variant:   spec.variant,
		Size:      ui.SizeSmall,
		TextStyle: core.Style{FontSize: 13},
		Style:     core.Style{MinWidth: core.Pt(68), CornerRadius: pluginActionRadius},
		Disabled:  spec.disabled,
		TestID:    spec.testID,
		OnPress:   spec.onPress,
	}
}

func pluginsSettings(
	cx *core.Scope,
	state *settingsState,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) []core.Node {
	return []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		values := state.values.Get()
		_ = state.plugins.reset.Get()
		detailID := state.plugins.detailID.Get()
		if plugin, ok := pluginInList(values.Plugins, detailID); ok && detailID != "" {
			return pluginDetailPage(cx, state, values, plugin, output, dark, disabled)
		}
		return pluginListPage(cx, state, values, output, dark, disabled)
	})}
}

func pluginListPage(
	cx *core.Scope,
	state *settingsState,
	values presentation.SettingsValues,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	return core.View{
		TestID: "settings-plugins-page",
		Style:  core.Style{Width: core.Pct(100), Gap: 10},
		Children: []core.Node{
			ui.Input{
				Value:       func() string { return state.plugins.query.Get() },
				OnChange:    func(value string) { state.plugins.query.Set(value) },
				Placeholder: i18n.T(i18n.SettingsPluginsSearch),
				Role:        core.RoleSearchField,
				Label:       i18n.T(i18n.SettingsPluginsSearch),
				TestID:      "settings-plugins-search",
				Style:       core.Style{Width: core.Pct(100)},
			},
			pluginFilterBar(state),
			core.Dynamic(func(cx *core.Scope) core.Node {
				i18n.Watch(cx)
				return pluginListContent(cx, state, values, state.plugins.filter.Get(), state.plugins.query.Get(), output, dark, disabled)
			}),
		},
	}
}

func pluginFilterBar(state *settingsState) core.Node {
	entries := []struct {
		value pluginFilterValue
		key   i18n.Key
	}{
		{pluginFilterAll, i18n.SettingsPluginsFilterAll},
		{pluginFilterInstalled, i18n.SettingsPluginsFilterInstalled},
		{pluginFilterAvailable, i18n.SettingsPluginsFilterAvailable},
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		current := state.plugins.filter.Get()
		buttons := make([]core.Node, 0, len(entries))
		for _, entry := range entries {
			entry := entry
			buttons = append(buttons, segmentedButton(cx, segmentButtonSpec{
				text:     pluginTextFunc(entry.key),
				label:    pluginTextFunc(entry.key),
				testID:   "settings-plugins-filter-" + string(entry.value),
				selected: func() bool { return current == entry.value },
				onPress:  func() { state.plugins.filter.Set(entry.value) },
			}))
		}
		return core.View{
			Label:    i18n.T(i18n.SettingsPluginsFilterA11y),
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4},
			Children: buttons,
		}
	})
}

func pluginListContent(
	cx *core.Scope,
	state *settingsState,
	values presentation.SettingsValues,
	filter pluginFilterValue,
	query string,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	query = strings.TrimSpace(query)
	installed, available := pluginFilterValues(values, filter, query)
	showInstalled := filter != pluginFilterAvailable
	showAvailable := filter != pluginFilterInstalled

	children := []core.Node{}
	if query == "" && len(values.Plugins) == 0 && len(values.PluginCatalog) == 0 {
		return pluginEmptyCard(cx, "settings-plugins-empty", "blocks",
			i18n.T(i18n.SettingsPluginsEmpty), i18n.T(i18n.SettingsPluginsCatalogEmptyLocal), output)
	}
	if query != "" {
		if (!showInstalled || len(installed) == 0) && (!showAvailable || len(available) == 0) {
			return pluginEmptyCard(cx, "settings-plugins-search-empty", "search",
				i18n.T(i18n.SettingsPluginsNoResults), i18n.T(i18n.SettingsPluginsNoResultsHint), output)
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

	if showInstalled {
		children = append(children, pluginSectionLabel(i18n.T(i18n.SettingsPluginsInstalled), len(installed), output))
		if len(installed) == 0 {
			children = append(children, pluginEmptyCard(cx, "settings-plugins-installed-empty", "blocks",
				i18n.T(i18n.SettingsPluginsInstalledEmpty), i18n.T(i18n.SettingsPluginsInstalledEmptyHint), output))
		} else {
			rows := make([]core.Node, 0, len(installed))
			for _, plugin := range installed {
				rows = append(rows, pluginInstalledRow(cx, state, plugin, values.PluginCatalog, output, dark, disabled))
			}
			children = append(children, ui.FormSection{
				TestID:   "settings-plugins-installed-section",
				Children: rows,
			})
		}
	}
	if showAvailable {
		children = append(children, pluginSectionLabel(i18n.T(i18n.SettingsPluginsCatalog), len(available), output))
		if len(available) == 0 {
			title := i18n.T(i18n.SettingsPluginsCatalogAllInstalled)
			hint := ""
			kind := "check"
			testID := "settings-plugins-catalog-empty"
			if len(values.PluginCatalog) == 0 {
				title = i18n.T(i18n.SettingsPluginsEmpty)
				hint = i18n.T(i18n.SettingsPluginsCatalogEmptyLocal)
				kind = "blocks"
			}
			children = append(children, pluginEmptyCard(cx, testID, kind, title, hint, output))
		} else {
			rows := make([]core.Node, 0, len(available))
			for _, item := range available {
				rows = append(rows, pluginCatalogRow(cx, state, item, output, disabled))
			}
			children = append(children, ui.FormSection{
				TestID:   "settings-plugins-catalog-section",
				Children: rows,
			})
		}
	}
	return core.View{
		TestID:   "settings-plugins-list",
		Style:    core.Style{Gap: 10},
		Children: children,
	}
}

func pluginSectionLabel(title string, count int, output ui.Colors) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(0, 4)},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1},
				Children: []core.Node{core.Text{
					Content: title,
					Style:   core.Style{FontSize: 12, FontWeight: ui.Medium, Color: output.Muted()},
				}},
			},
			core.Text{
				Content: strconv.Itoa(count),
				Style:   core.Style{FontSize: 12, Color: output.Muted()},
			},
		},
	}
}

func pluginEmptyCard(cx *core.Scope, testID, kind, title, hint string, output ui.Colors) core.Node {
	texts := []core.Node{core.Text{
		Content: title,
		Style:   core.Style{FontSize: 13, FontWeight: ui.Medium, Color: output.Text()},
	}}
	if hint != "" {
		texts = append(texts, core.Text{
			Content: hint,
			Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
		})
	}
	return ui.FormSection{
		TestID: testID,
		Children: []core.Node{core.View{
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
				Padding: core.Symmetric(12, 12), MinHeight: core.Pt(64),
			},
			Children: []core.Node{
				pluginEmptyTile(cx, kind, pluginIconSize),
				core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2}, Children: texts},
			},
		}},
	}
}

func pluginRowTextColumn(name, version, description string, status core.Node, output ui.Colors) core.Node {
	title := name
	if version != "" {
		title += "  v" + version
	}
	desc := description
	if desc == "" {
		desc = "—"
	}
	children := []core.Node{
		core.Text{
			Content:  title,
			MaxLines: 1,
			Style:    core.Style{FontSize: 13, FontWeight: ui.Medium, Color: output.Text()},
		},
		core.Text{
			Content:  desc,
			MaxLines: 1,
			Style:    core.Style{FontSize: 11, Color: output.Muted()},
		},
	}
	if status != nil {
		children = append(children, status)
	}
	return core.View{
		Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
		Children: children,
	}
}

func pluginInstalledRow(
	cx *core.Scope,
	state *settingsState,
	plugin presentation.SettingsPlugin,
	catalog []presentation.SettingsPluginCatalogItem,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	_ = dark
	statusChildren := []core.Node{
		pluginDot(pluginStateDotColor(plugin, output)),
		core.Text{
			Content: pluginStateText(plugin),
			Style: func() core.Style {
				if pluginStateFailed(plugin) {
					return core.Style{FontSize: 11, Color: output.Danger()}
				}
				return core.Style{FontSize: 11, Color: output.Muted()}
			}(),
		},
	}
	if item := pluginCatalogByID(catalog, plugin.ID); item.UpdateAvailable && item.AvailableVersion != "" {
		statusChildren = append(statusChildren, core.Text{
			Content: i18n.Tf(i18n.SettingsPluginsUpdateAvailable, item.AvailableVersion),
			Style:   core.Style{FontSize: 11, Color: output.Accent()},
		})
	}
	status := core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4},
		Children: statusChildren,
	}
	name := pluginDisplayName(plugin.Name, plugin.ID)
	return core.View{
		TestID: "settings-plugin-row-" + plugin.ID,
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Symmetric(10, 12), MinHeight: core.Pt(72),
		},
		Children: []core.Node{
			pluginIconTile(cx, plugin.ID, pluginIconSize, kubai.Puzzle, true),
			pluginRowTextColumn(name, plugin.Version, plugin.Description, status, output),
			ui.Switch{
				Checked:  func() bool { return plugin.Enabled },
				Disabled: disabled,
				Label:    i18n.T(i18n.SettingsPluginsEnable),
				TestID:   "settings-plugin-switch-" + plugin.ID,
				OnChange: func(on bool) { pluginRequestEnabled(state, plugin, on) },
			},
			pluginDetailButton(cx, state, plugin.ID, name),
		},
	}
}

func pluginDetailButton(cx *core.Scope, state *settingsState, id, name string) core.Node {
	colors := ui.ColorsOf(cx)
	return base.Button{
		Label:   i18n.Tf(i18n.SettingsPluginsDetailsA11y, name),
		TestID:  "settings-plugin-detail-" + id,
		OnPress: func(core.PressEvent) { state.plugins.openDetail(id) },
		Style: core.Style{
			Width: core.Pt(24), Height: core.Pt(24), CornerRadius: core.Points(6),
			BorderCurve: core.BorderCurveContinuous, Direction: core.Row,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink,
		},
		StyleFunc: func() core.Style { return iconButtonStateStyle(colors.Text()) },
		Children:  []core.Node{kubai.Icon{Symbol: kubai.ChevronRight(), Size: 16, Color: colors.Muted()}},
	}
}

func pluginCatalogRow(cx *core.Scope, state *settingsState, item presentation.SettingsPluginCatalogItem, output ui.Colors, disabled func() bool) core.Node {
	name := pluginDisplayName(item.Name, item.ID)
	version := ""
	if item.AvailableVersion != "" {
		version = "v" + item.AvailableVersion
	}
	return core.View{
		TestID: "settings-plugin-catalog-" + item.ID,
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Symmetric(10, 12), MinHeight: core.Pt(72),
		},
		Children: []core.Node{
			pluginIconTile(cx, item.ID, pluginIconSize, kubai.Puzzle, true),
			pluginRowTextColumn(name, version, item.Description, nil, output),
			pluginButton(pluginButtonSpec{
				text:     pluginTextFunc(i18n.SettingsPluginsInstall),
				testID:   "settings-plugin-install-" + item.ID,
				variant:  ui.ButtonOutline,
				disabled: disabled,
				onPress:  func() { state.apply(presentation.PluginActionPath(item.ID, "install"), nil) },
			}),
		},
	}
}
