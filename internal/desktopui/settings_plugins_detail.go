package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func pluginTextFunc(key i18n.Key) func() string {
	return func() string { return i18n.T(key) }
}

func pluginDetailPage(
	cx *core.Scope,
	state *settingsState,
	values presentation.SettingsValues,
	plugin presentation.SettingsPlugin,
	output ui.Colors,
	dark bool,
	disabled func() bool,
) core.Node {
	children := []core.Node{
		pluginBackButton(cx, state),
		pluginHero(cx, plugin, output),
		pluginStatusSection(state, plugin, output, disabled),
	}
	if plugin.Error != "" {
		children = append(children, pluginErrorBanner(plugin.Error, output))
	}
	children = append(children, pluginPermissionsSection(cx, plugin, output, dark))
	if len(plugin.Config) > 0 {
		children = append(children, pluginConfigSection(cx, state, plugin, output, disabled))
	}
	if len(plugin.Commands) > 0 {
		children = append(children, pluginCommandsSection(cx, state, plugin, output, disabled))
	}
	children = append(children, pluginManageSection(state, values, plugin, output, disabled))
	return core.View{
		TestID:   "settings-plugin-detail",
		Style:    core.Style{Width: core.Pct(100), Gap: 12},
		Children: children,
	}
}

func pluginBackButton(cx *core.Scope, state *settingsState) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyStart},
		Children: []core.Node{base.Button{
			LabelFunc: pluginTextFunc(i18n.SettingsPluginsBack),
			TestID:    "settings-plugin-back",
			OnPress:   func(core.PressEvent) { state.plugins.closeDetail() },
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4,
				Height: core.Pt(24), Padding: core.Symmetric(0, 4), CornerRadius: core.Points(6),
				BorderCurve: core.BorderCurveContinuous, AlignSelf: core.AlignStart,
			},
			StyleFunc: func() core.Style { return iconButtonStateStyle(colors.Text()) },
			Children: []core.Node{
				kubai.Icon{Symbol: kubai.ChevronLeft(), Size: 14, Color: colors.Accent()},
				core.Text{
					ContentFunc: pluginTextFunc(i18n.SettingsPluginsBack),
					Style:       core.Style{FontSize: 13, Color: colors.Accent()},
				},
			},
		}},
	}
}

func pluginHero(cx *core.Scope, plugin presentation.SettingsPlugin, output ui.Colors) core.Node {
	name := pluginDisplayName(plugin.Name, plugin.ID)
	meta := make([]string, 0, 2)
	if plugin.Author != "" {
		meta = append(meta, plugin.Author)
	}
	if plugin.Version != "" {
		meta = append(meta, "v"+plugin.Version)
	}
	textChildren := []core.Node{
		core.Text{
			Content:  name,
			MaxLines: 1,
			Style:    core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold, Color: output.Text()},
		},
	}
	if len(meta) > 0 {
		textChildren = append(textChildren, core.Text{
			Content:  strings.Join(meta, " · "),
			MaxLines: 1,
			Style:    core.Style{FontSize: 11, Color: output.Muted()},
		})
	}
	header := []core.Node{
		pluginIconTile(cx, plugin.ID, pluginHeroTileSize, kubai.Puzzle, true),
		core.View{
			Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
			Children: textChildren,
		},
	}
	children := []core.Node{core.View{
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
		Children: header,
	}}
	if plugin.Description != "" {
		children = append(children, core.Text{
			Content: plugin.Description,
			Style:   core.Style{FontSize: 12, LineHeight: 17, Color: output.Muted()},
		})
	}
	return core.View{Style: core.Style{Gap: 10}, Children: children}
}

func pluginStatusSection(state *settingsState, plugin presentation.SettingsPlugin, output ui.Colors, disabled func() bool) core.Node {
	stateColor := output.Text()
	if pluginStateFailed(plugin) {
		stateColor = output.Danger()
	}
	return ui.FormSection{
		Title:  i18n.T(i18n.SettingsPluginsStatus),
		TestID: "settings-plugin-status",
		Children: []core.Node{core.View{
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
				Padding: core.Symmetric(10, 12), MinHeight: core.Pt(42),
			},
			Children: []core.Node{
				pluginDot(pluginStateDotColor(plugin, output)),
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{core.Text{
						Content: pluginStateText(plugin),
						Style:   core.Style{FontSize: 13, Color: stateColor},
					}},
				},
				core.Text{
					Content: i18n.T(i18n.SettingsPluginsEnable),
					Style:   core.Style{FontSize: 13, Color: output.Text()},
				},
				ui.Switch{
					Checked:  func() bool { return plugin.Enabled },
					Disabled: disabled,
					Label:    i18n.T(i18n.SettingsPluginsEnable),
					TestID:   "settings-plugin-switch-" + plugin.ID,
					OnChange: func(on bool) { pluginRequestEnabled(state, plugin, on) },
				},
			},
		}},
	}
}

func pluginErrorBanner(message string, output ui.Colors) core.Node {
	return ui.FormSection{
		TestID: "settings-plugin-error",
		Children: []core.Node{core.View{
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
				Padding: core.Symmetric(10, 12), MinHeight: core.Pt(42),
			},
			Children: []core.Node{
				kubai.Icon{Symbol: kubai.TriangleAlert(), Size: 16, Color: output.Danger()},
				core.Text{
					Content: message,
					Style:   core.Style{FlexGrow: 1, FontSize: 12, Color: output.Text()},
				},
			},
		}},
	}
}

func pluginPermissionsSection(cx *core.Scope, plugin presentation.SettingsPlugin, output ui.Colors, dark bool) core.Node {
	var row core.Node
	if len(plugin.Permissions) == 0 {
		row = core.View{
			Style: core.Style{Padding: core.Symmetric(10, 12), MinHeight: core.Pt(42), Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{core.Text{
				Content: i18n.T(i18n.SettingsPluginsNoPermission),
				Style:   core.Style{FontSize: 13, Color: output.Muted()},
			}},
		}
	} else {
		tags := make([]core.Node, 0, len(plugin.Permissions))
		fill := ui.Alpha(output.Text(), 0.055)
		if dark {
			fill = ui.Alpha(output.Text(), 0.09)
		}
		for _, permission := range plugin.Permissions {
			tags = append(tags, core.View{
				Style: core.Style{
					Padding: core.Symmetric(4, 8), CornerRadius: core.Points(10),
					BorderCurve: core.BorderCurveContinuous, Background: fill,
				},
				Children: []core.Node{core.Text{
					Content: permissionName(permission),
					Style:   core.Style{FontSize: 11, Color: output.Text()},
				}},
			})
		}
		row = core.View{
			Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6, Padding: core.Symmetric(10, 12)},
			Children: tags,
		}
	}
	_ = cx
	return ui.FormSection{
		Title:    i18n.T(i18n.SettingsPluginsPermissions),
		TestID:   "settings-plugin-permissions",
		Children: []core.Node{row},
	}
}

func permissionName(permission string) string {
	return pluginPermissionName(permission)
}

func pluginConfigSection(cx *core.Scope, state *settingsState, plugin presentation.SettingsPlugin, output ui.Colors, disabled func() bool) core.Node {
	rows := make([]core.Node, 0, len(plugin.Config))
	for _, field := range plugin.Config {
		rows = append(rows, pluginConfigRow(cx, state, plugin.ID, field, output, disabled))
	}
	return ui.FormSection{
		Title:    i18n.T(i18n.SettingsPluginsConfiguration),
		TestID:   "settings-plugin-config",
		Children: rows,
	}
}

func pluginConfigRow(cx *core.Scope, state *settingsState, pluginID string, field presentation.SettingsPluginField, output ui.Colors, disabled func() bool) core.Node {
	path := presentation.PluginConfigPath(pluginID, field.Key)
	getValue := func() any { return pluginConfigFieldValue(state, pluginID, field.Key) }
	testID := "settings-plugin-config-" + pluginID + "-" + field.Key
	texts := []core.Node{core.Text{
		Content: field.Title,
		Style:   core.Style{FontSize: 13, Color: output.Text()},
	}}
	if field.Description != "" {
		texts = append(texts, core.Text{
			Content: field.Description,
			Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
		})
	}
	var control core.Node
	switch field.Type {
	case "boolean":
		control = ui.Switch{
			Checked:  func() bool { return pluginFieldBool(getValue()) },
			Disabled: disabled,
			Label:    field.Title,
			TestID:   testID,
			OnChange: func(on bool) { state.apply(path, on) },
		}
	case "select":
		options := make([]ui.Option[string], 0, len(field.Options))
		for _, option := range field.Options {
			options = append(options, ui.Option[string]{Value: option.Value, Label: option.Label})
		}
		control = ui.Select[string]{
			Options:  options,
			Value:    func() string { return pluginFieldString(getValue()) },
			OnChange: func(value string) { state.apply(path, value) },
			Disabled: disabled,
			Label:    field.Title,
			TestID:   testID,
			Style:    core.Style{Width: core.Pt(pluginControlWidth)},
		}
	case "password", "number", "string", "text":
		control = ui.Input{
			Value:       func() string { return pluginFieldString(getValue()) },
			OnChange:    func(value string) { state.apply(path, value) },
			Placeholder: field.Placeholder,
			Masked:      field.Type == "password",
			Disabled:    disabled,
			Label:       field.Title,
			TestID:      testID,
			Style:       core.Style{Width: core.Pt(pluginControlWidth)},
		}
	default:
		control = core.View{}
	}
	_ = cx
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: pluginFieldRowGap,
			Padding: core.Symmetric(9, 12), MinHeight: core.Pt(42),
		},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2}, Children: texts},
			core.View{Style: core.Style{Width: core.Pt(pluginControlWidth), FlexShrink: core.NoShrink, AlignItems: core.AlignEnd}, Children: []core.Node{control}},
		},
	}
}

func pluginCommandsSection(cx *core.Scope, state *settingsState, plugin presentation.SettingsPlugin, output ui.Colors, disabled func() bool) core.Node {
	rows := make([]core.Node, 0, len(plugin.Commands))
	for _, command := range plugin.Commands {
		rows = append(rows, pluginCommandBlock(cx, state, plugin, command, output, disabled))
	}
	return ui.FormSection{
		Title:    i18n.T(i18n.SettingsPluginsCommands),
		TestID:   "settings-plugin-commands",
		Children: rows,
	}
}

func pluginRunButton(state *settingsState, plugin presentation.SettingsPlugin, command presentation.SettingsPluginCommand, disabled func() bool) core.Node {
	path := presentation.PluginCommandPath(plugin.ID, command.ID)
	button := pluginButton(pluginButtonSpec{
		text:    pluginTextFunc(i18n.SettingsPluginsRun),
		testID:  "settings-plugin-run-" + plugin.ID + "-" + command.ID,
		variant: ui.ButtonOutline,
		disabled: func() bool {
			return disabled() || plugin.State != "running"
		},
		onPress: func() {
			input := make(map[string]any, len(command.Inputs))
			for _, item := range command.Inputs {
				input[item.Key] = state.commandInputSignal(plugin.ID, command.ID, item.Key, item.Value).Get()
			}
			state.apply(path, input)
		},
	})
	if plugin.State != "running" {
		return ui.Tooltip{TextFunc: pluginTextFunc(i18n.SettingsPluginsRunDisabledHint), Trigger: button}
	}
	return button
}

func pluginCommandBlock(cx *core.Scope, state *settingsState, plugin presentation.SettingsPlugin, command presentation.SettingsPluginCommand, output ui.Colors, disabled func() bool) core.Node {
	blockID := "settings-plugin-command-" + plugin.ID + "-" + command.ID
	run := pluginRunButton(state, plugin, command, disabled)
	if len(command.Inputs) == 0 {
		texts := []core.Node{core.Text{
			Content: command.Title,
			Style:   core.Style{FontSize: 13, FontWeight: ui.Medium, Color: output.Text()},
		}}
		if command.Description != "" {
			texts = append(texts, core.Text{
				Content: command.Description,
				Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
			})
		}
		return core.View{
			TestID: blockID,
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: pluginFieldRowGap,
				Padding: core.Symmetric(10, 12), MinHeight: core.Pt(42),
			},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2}, Children: texts},
				core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{run}},
			},
		}
	}
	children := []core.Node{core.Text{
		Content: command.Title,
		Style:   core.Style{FontSize: 13, FontWeight: ui.Medium, Color: output.Text()},
	}}
	if command.Description != "" {
		children = append(children, core.Text{
			Content: command.Description,
			Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
		})
	}
	for _, item := range command.Inputs {
		input := item
		inputChildren := []core.Node{core.Text{
			Content: input.Title,
			Style:   core.Style{FontSize: 12, FontWeight: ui.Medium, Color: output.Text()},
		}}
		if input.Description != "" {
			inputChildren = append(inputChildren, core.Text{
				Content: input.Description,
				Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
			})
		}
		inputChildren = append(inputChildren, ui.Input{
			Value: func() string {
				return state.commandInputSignal(plugin.ID, command.ID, input.Key, input.Value).Get()
			},
			OnChange: func(value string) {
				state.commandInputSignal(plugin.ID, command.ID, input.Key, input.Value).Set(value)
			},
			Placeholder: input.Placeholder,
			Masked:      input.Type == "password",
			Disabled:    disabled,
			Label:       input.Title,
			TestID:      blockID + "-" + input.Key,
			Style:       core.Style{Width: core.Pct(100)},
		})
		children = append(children, core.View{
			Style:    core.Style{Gap: 4, Margin: core.Edges{Top: 4}},
			Children: inputChildren,
		})
	}
	children = append(children, core.View{
		Style:    core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Margin: core.Edges{Top: 6}},
		Children: []core.Node{run},
	})
	_ = cx
	return core.View{
		TestID:   blockID,
		Style:    core.Style{Gap: 4, Padding: core.Symmetric(12, 12)},
		Children: children,
	}
}

func pluginManageSection(state *settingsState, values presentation.SettingsValues, plugin presentation.SettingsPlugin, output ui.Colors, disabled func() bool) core.Node {
	type manageRow struct {
		title    string
		detail   string
		button   i18n.Key
		variant  ui.ButtonVariant
		action   string
		testID   string
		disabled func() bool
		onPress  func()
	}
	var rows []manageRow
	item := pluginCatalogByID(values.PluginCatalog, plugin.ID)
	installedVersion := plugin.Version
	if installedVersion == "" {
		installedVersion = item.InstalledVersion
	}
	installDisabled := disabled
	if item.AvailableVersion != "" {
		detail := i18n.Tf(i18n.SettingsPluginsLocalPackageDetail, installedVersion, item.AvailableVersion)
		if item.UpdateAvailable {
			rows = append(rows, manageRow{
				title:    i18n.Tf(i18n.SettingsPluginsUpdateRowTitle, item.AvailableVersion),
				detail:   detail,
				button:   i18n.SettingsPluginsUpdate,
				variant:  ui.ButtonPrimary,
				action:   "install",
				testID:   "settings-plugin-action-" + plugin.ID + "-install",
				disabled: installDisabled,
				onPress:  func() { state.apply(presentation.PluginActionPath(plugin.ID, "install"), nil) },
			})
		} else {
			rows = append(rows, manageRow{
				title:    i18n.T(i18n.SettingsPluginsReinstallRowTitle),
				detail:   detail,
				button:   i18n.SettingsPluginsReinstall,
				variant:  ui.ButtonOutline,
				action:   "install",
				testID:   "settings-plugin-action-" + plugin.ID + "-install",
				disabled: installDisabled,
				onPress:  func() { state.apply(presentation.PluginActionPath(plugin.ID, "install"), nil) },
			})
		}
	}
	rows = append(rows, manageRow{
		title:    i18n.T(i18n.SettingsPluginsUninstallTitle),
		detail:   i18n.T(i18n.SettingsPluginsUninstallDetail),
		button:   i18n.SettingsPluginsUninstall,
		variant:  ui.ButtonDanger,
		action:   "uninstall",
		testID:   "settings-plugin-action-" + plugin.ID + "-uninstall",
		disabled: disabled,
		onPress:  func() { pluginRequestUninstall(state, plugin, values.PluginCatalog) },
	})
	children := make([]core.Node, 0, len(rows))
	for _, row := range rows {
		row := row
		texts := []core.Node{core.Text{
			Content: row.title,
			Style:   core.Style{FontSize: 13, Color: output.Text()},
		}}
		if row.detail != "" {
			texts = append(texts, core.Text{
				Content: row.detail,
				Style:   core.Style{FontSize: 11, LineHeight: 15, Color: output.Muted()},
			})
		}
		children = append(children, core.View{
			TestID: "settings-plugin-manage-" + row.action,
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: pluginFieldRowGap,
				Padding: core.Symmetric(10, 12), MinHeight: core.Pt(42),
			},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2}, Children: texts},
				core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{pluginButton(pluginButtonSpec{
					text:     pluginTextFunc(row.button),
					testID:   row.testID,
					variant:  row.variant,
					disabled: row.disabled,
					onPress:  row.onPress,
				})}},
			},
		})
	}
	return ui.FormSection{
		Title:    i18n.T(i18n.SettingsPluginsManage),
		TestID:   "settings-plugin-manage",
		Children: children,
	}
}
