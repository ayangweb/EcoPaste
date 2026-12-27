package desktopui

import (
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type pluginFilterValue string

const (
	pluginFilterAll       pluginFilterValue = "all"
	pluginFilterInstalled pluginFilterValue = "installed"
	pluginFilterAvailable pluginFilterValue = "available"
)

type pluginCommandInputKey struct {
	pluginID  string
	commandID string
	inputKey  string
}

type pluginPageState struct {
	query    *core.Signal[string]
	filter   *core.Signal[pluginFilterValue]
	detailID *core.Signal[string]
	reset    *core.Signal[int]
	inputs   map[pluginCommandInputKey]*core.Signal[string]
}

func newPluginPageState(cx *core.Scope) *pluginPageState {
	return &pluginPageState{
		query:    core.NewSignal(cx, ""),
		filter:   core.NewSignal(cx, pluginFilterAll),
		detailID: core.NewSignal(cx, ""),
		reset:    core.NewSignal(cx, 0),
		inputs:   map[pluginCommandInputKey]*core.Signal[string]{},
	}
}

func (p *pluginPageState) closeDetail() {
	p.detailID.Set("")
	p.resetCommandInputs()
}

func (p *pluginPageState) openDetail(id string) {
	if id == "" || p.detailID.Get() == id {
		return
	}
	p.resetCommandInputs()
	p.detailID.Set(id)
}

func (p *pluginPageState) resetCommandInputs() {
	clear(p.inputs)
}

func (s *settingsState) commandInputSignal(pluginID, commandID, key string, fallback any) *core.Signal[string] {
	id := pluginCommandInputKey{pluginID: pluginID, commandID: commandID, inputKey: key}
	if signal, ok := s.plugins.inputs[id]; ok {
		return signal
	}
	signal := core.NewSignal(s.scope, pluginFieldString(fallback))
	s.plugins.inputs[id] = signal
	return signal
}

func pluginInList(plugins []presentation.SettingsPlugin, id string) (presentation.SettingsPlugin, bool) {
	for _, plugin := range plugins {
		if plugin.ID == id {
			return plugin, true
		}
	}
	return presentation.SettingsPlugin{}, false
}

func pluginByID(plugins []presentation.SettingsPlugin, id string) presentation.SettingsPlugin {
	plugin, ok := pluginInList(plugins, id)
	if !ok {
		return presentation.SettingsPlugin{ID: id}
	}
	return plugin
}

func pluginCatalogByID(items []presentation.SettingsPluginCatalogItem, id string) presentation.SettingsPluginCatalogItem {
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	return presentation.SettingsPluginCatalogItem{ID: id}
}

func pluginDisplayName(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

func pluginStateText(plugin presentation.SettingsPlugin) string {
	if plugin.State == "" {
		return i18n.T(i18n.SettingsPluginsStateDisabled)
	}
	key := i18n.Key("settings.plugins.state." + plugin.State)
	text := i18n.T(key)
	if text == string(key) {
		return plugin.State
	}
	return text
}

func pluginStateFailed(plugin presentation.SettingsPlugin) bool {
	return plugin.State == "failed" || plugin.State == "invalid"
}

func pluginStateDotColor(plugin presentation.SettingsPlugin, colors ui.Colors) core.Color {
	switch plugin.State {
	case "running":
		return core.RGB(0x34C759)
	case "starting", "stopping", "backoff":
		return core.RGB(0xFF9500)
	case "failed", "invalid":
		return colors.Danger()
	default:
		return colors.Muted()
	}
}

func pluginPermissionName(permission string) string {
	key := i18n.Key("settings.plugins.permission." + permission)
	name := i18n.T(key)
	if name == string(key) {
		return permission
	}
	return name
}

func pluginPermissionsText(plugin presentation.SettingsPlugin) string {
	prefix := i18n.T(i18n.SettingsPluginsPermissions) + ": "
	if len(plugin.Permissions) == 0 {
		return prefix + i18n.T(i18n.SettingsPluginsNoPermission)
	}
	names := make([]string, 0, len(plugin.Permissions))
	for _, permission := range plugin.Permissions {
		names = append(names, pluginPermissionName(permission))
	}
	return prefix + strings.Join(names, "、")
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

func pluginConfigFieldValue(state *settingsState, pluginID, key string) any {
	plugin, ok := pluginInList(state.values.Get().Plugins, pluginID)
	if !ok {
		return nil
	}
	for _, field := range plugin.Config {
		if field.Key == key {
			return field.Value
		}
	}
	return nil
}

func pluginCommandInputValue(state *settingsState, pluginID, commandID, key string) any {
	plugin, ok := pluginInList(state.values.Get().Plugins, pluginID)
	if !ok {
		return nil
	}
	for _, command := range plugin.Commands {
		if command.ID != commandID {
			continue
		}
		for _, input := range command.Inputs {
			if input.Key == key {
				return input.Value
			}
		}
	}
	return nil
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

func pluginFilterValues(values presentation.SettingsValues, filter pluginFilterValue, query string) ([]presentation.SettingsPlugin, []presentation.SettingsPluginCatalogItem) {
	var installed []presentation.SettingsPlugin
	var available []presentation.SettingsPluginCatalogItem
	if filter != pluginFilterAvailable {
		for _, plugin := range values.Plugins {
			if pluginMatchesQuery(query, plugin.Name, plugin.Description, plugin.ID, plugin.Author) {
				installed = append(installed, plugin)
			}
		}
	}
	if filter != pluginFilterInstalled {
		for _, item := range values.PluginCatalog {
			if item.Installed || !pluginMatchesQuery(query, item.Name, item.Description, item.ID) {
				continue
			}
			available = append(available, item)
		}
	}
	return installed, available
}

var pluginTintColors = []uint32{0x007AFF, 0x5856D6, 0xFF9500, 0x34C759, 0xAF52DE, 0x30B0C7}

func pluginTintFor(id string) core.Color {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(id))
	return core.RGB(pluginTintColors[int(hash.Sum32()%uint32(len(pluginTintColors)))])
}

func pluginDot(color core.Color) core.Node {
	return core.View{
		Style: core.Style{
			Width: core.Pt(8), Height: core.Pt(8), CornerRadius: core.Points(4), FlexShrink: core.NoShrink,
			Background: color,
		},
	}
}

func pluginIconTile(cx *core.Scope, id string, size core.Points, symbol func() *kubai.Symbol, tinted bool) core.Node {
	colors := ui.ColorsOf(cx)
	foreground := core.RGB(0x8E8E93)
	background := ui.Alpha(colors.Text(), 0.055)
	if cx.Dark() {
		background = ui.Alpha(colors.Text(), 0.09)
	}
	if tinted {
		foreground = pluginTintFor(id)
		background = ui.Alpha(foreground, 0.16)
	}
	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   size * 0.25,
			BorderCurve:    core.BorderCurveContinuous,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
			Background:     background,
		},
		Children: []core.Node{kubai.Icon{Symbol: symbol(), Size: size * 0.56, Color: foreground}},
	}
}

func pluginEmptyTile(cx *core.Scope, kind string, size core.Points) core.Node {
	symbol := kubai.Blocks
	switch kind {
	case "search":
		symbol = kubai.BlocksSearch
	case "check":
		symbol = kubai.BlocksCheck
	}
	return pluginIconTile(cx, "", size, symbol, false)
}

func pluginRequestEnabled(state *settingsState, plugin presentation.SettingsPlugin, enabled bool) {
	if state.readOnly || state.model == nil || state.post == nil {
		return
	}
	path := presentation.PluginEnabledPath(plugin.ID)
	if !enabled {
		state.apply(path, false)
		return
	}
	if state.scope == nil {
		return
	}
	name := pluginDisplayName(plugin.Name, plugin.ID)
	body := name + "\n\n" + pluginPermissionsText(plugin)
	confirm := i18n.T(i18n.SettingsPluginsConfirmAction)
	base.ShowAlertDialog(state.scope, base.AlertDialog{
		Title:         i18n.T(i18n.SettingsPluginsConfirmTitle),
		Description:   body,
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: confirm, Role: core.AlertDefault},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		if label == confirm {
			state.apply(path, true)
			return
		}
		state.plugins.reset.Update(func(value int) int { return value + 1 })
	})
}

func pluginRequestUninstall(state *settingsState, plugin presentation.SettingsPlugin, catalog []presentation.SettingsPluginCatalogItem) {
	if state.readOnly || state.model == nil || state.post == nil || state.scope == nil {
		return
	}
	name := pluginDisplayName(plugin.Name, plugin.ID)
	if plugin.Name == "" {
		if item := pluginCatalogByID(catalog, plugin.ID); item.Name != "" {
			name = item.Name
		}
	}
	confirm := i18n.T(i18n.SettingsPluginsUninstallConfirmAction)
	base.ShowAlertDialog(state.scope, base.AlertDialog{
		Title:         i18n.T(i18n.SettingsPluginsUninstallConfirmTitle),
		Description:   name,
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: confirm, Role: core.AlertDestructive},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		if label == confirm {
			state.apply(presentation.PluginActionPath(plugin.ID, "uninstall"), nil)
		}
	})
}

func pluginSettingsPrimaryKey(path string) i18n.Key {
	if _, _, ok := presentation.ParsePluginCommandPath(path); ok {
		return i18n.NoticePluginCommandFailed
	}
	if _, _, ok := presentation.ParsePluginActionPath(path); ok {
		return i18n.NoticePluginActionFailed
	}
	return i18n.NoticeSettingsFailed
}
