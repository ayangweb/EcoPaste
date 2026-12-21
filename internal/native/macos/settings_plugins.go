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

type settingsPluginOpenBinding struct {
	view *SettingsView
	id   string
}

var (
	settingsPluginCommands    = map[objc.ID]*settingsPluginCommandBinding{}
	settingsPluginActions     = map[objc.ID]*settingsPluginActionBinding{}
	settingsPluginOpenButtons = map[objc.ID]*settingsPluginOpenBinding{}
)

func (v *SettingsView) buildPluginsPage() {
	document := v.newPage("plugins")
	v.pluginsDocument = document
	v.finishPage(document)
}

func pluginsStructureSignature(values presentation.SettingsValues) string {
	var b strings.Builder
	fmt.Fprintf(&b, "L|%s|", i18n.Current())
	for _, plugin := range values.Plugins {
		fmt.Fprintf(&b, "P|%s|%s|%s|%s|%s|%s|%s|%v|", plugin.ID, plugin.Name, plugin.Author, plugin.Version,
			plugin.Description, plugin.State, plugin.Error, plugin.Permissions)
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
		fmt.Fprintf(&b, "G|%s|%s|%s|%v|%s|%s|%v|", item.ID, item.Name, item.Description, item.Installed, item.InstalledVersion, item.AvailableVersion, item.UpdateAvailable)
	}
	return b.String()
}

// applyPlugins owns the plugins page. It rebuilds the document only when the
// plugin set, runtime state or localized copy changes, so typing in a
// configuration field never loses focus.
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
	v.renderPluginsDocument(values)
}

func (v *SettingsView) renderPluginsDocument(values presentation.SettingsValues) {
	document := v.pluginsDocument
	if document == 0 {
		return
	}
	if v.pluginDetailID != "" {
		if _, ok := pluginInList(values.Plugins, v.pluginDetailID); !ok {
			v.pluginDetailID = ""
		}
	}
	v.cleanupPluginControls()
	v.removePluginSubviews(document, false)
	previous := v.currentTab
	v.currentTab = "plugins"
	if plugin, ok := pluginInList(values.Plugins, v.pluginDetailID); ok && v.pluginDetailID != "" {
		v.renderPluginDetail(document, values, plugin)
	} else {
		v.renderPluginList(document, values)
	}
	v.finishPage(document)
	v.currentTab = previous
	if previous == "plugins" {
		v.resizeWindow(true)
	}
}

// setPluginFilter switches the list scope. The filter tab control animates its
// indicator here so every selection path (mouse, keyboard, tests) stays in sync.
func (v *SettingsView) setPluginFilter(filter int) {
	if filter < settingsPluginFilterAll || filter > settingsPluginFilterAvailable || filter == v.pluginFilter {
		return
	}
	v.pluginFilter = filter
	if state := settingsPluginFilterTabsByView[v.pluginFilterControl]; state != nil {
		state.selectFilter(filter)
	}
	v.rerenderPluginsList(v.lastValues)
}

// rerenderPluginsList rebuilds only the list under the persistent search and
// filter header, keeping focus in the search field while the user types.
func (v *SettingsView) rerenderPluginsList(values presentation.SettingsValues) {
	document := v.pluginsDocument
	if document == 0 || v.pluginSearch == 0 || v.pluginDetailID != "" {
		return
	}
	v.cleanupPluginContentControls()
	v.removePluginSubviews(document, true)
	previous := v.currentTab
	v.currentTab = "plugins"
	v.renderPluginListContent(document, values)
	v.finishPage(document)
	v.currentTab = previous
	if previous == "plugins" {
		v.scrollPluginsToTop()
		v.resizeWindow(true)
	}
}

func (v *SettingsView) openPluginDetail(id string) {
	if id == "" || v.pluginDetailID == id {
		return
	}
	if _, ok := pluginInList(v.lastValues.Plugins, id); !ok {
		return
	}
	v.pluginDetailID = id
	v.renderPluginsDocument(v.lastValues)
	v.scrollPluginsToTop()
}

func (v *SettingsView) closePluginDetail() {
	if v.pluginDetailID == "" {
		return
	}
	v.pluginDetailID = ""
	v.renderPluginsDocument(v.lastValues)
	v.scrollPluginsToTop()
}

func (v *SettingsView) scrollPluginsToTop() {
	page := v.pageViews["plugins"]
	if page == 0 {
		return
	}
	subviews := send[objc.ID](page, sel("subviews"))
	if send[uint](subviews, sel("count")) == 0 {
		return
	}
	scroll := subviews.Send(sel("objectAtIndex:"), uint(0))
	if scroll == 0 {
		return
	}
	clip := scroll.Send(sel("contentView"))
	if clip == 0 {
		return
	}
	clip.Send(sel("scrollToPoint:"), CGPoint{})
	scroll.Send(sel("reflectScrolledClipView:"), clip)
}

func (v *SettingsView) removePluginSubviews(document objc.ID, keepHeader bool) {
	subviews := send[objc.ID](document, sel("subviews"))
	for index := int(send[uint](subviews, sel("count"))) - 1; index >= 0; index-- {
		view := send[objc.ID](subviews, sel("objectAtIndex:"), uint(index))
		if keepHeader && (view == v.pluginSearch || view == v.pluginFilterControl) {
			continue
		}
		view.Send(sel("removeFromSuperview"))
	}
}

func (v *SettingsView) releasePluginHeader() {
	for _, control := range []objc.ID{v.pluginSearch, v.pluginFilterControl} {
		if control != 0 {
			delete(settingsViews, control)
		}
	}
	if state := settingsPluginFilterTabsByView[v.pluginFilterControl]; state != nil {
		state.stop()
		delete(settingsPluginFilterTabsByView, v.pluginFilterControl)
	}
	v.pluginSearch = 0
	v.pluginFilterControl = 0
}

func (v *SettingsView) cleanupPluginControls() {
	v.releasePluginHeader()
	v.cleanupPluginContentControls()
}

// cleanupPluginContentControls releases everything the list or detail content
// rendered, while leaving the list header (search + filter) intact.
func (v *SettingsView) cleanupPluginContentControls() {
	v.fields = slices.DeleteFunc(v.fields, func(field *settingsField) bool {
		if field.tab != "plugins" {
			return false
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
		return true
	})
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
	for control, binding := range settingsPluginOpenButtons {
		if binding.view == v {
			delete(settingsPluginOpenButtons, control)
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
	for _, icon := range v.pluginIcons {
		if icon != nil {
			icon.Close()
		}
	}
	v.pluginIcons = nil
	for row, state := range settingsPluginRows {
		if state.view == v {
			state.hover.stop()
			delete(settingsPluginRows, row)
		}
	}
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

func pluginStateDotColor(plugin presentation.SettingsPlugin) objc.ID {
	colors := objc.ID(classNSColor)
	switch plugin.State {
	case "running":
		return colors.Send(sel("systemGreenColor"))
	case "starting", "stopping", "backoff":
		return colors.Send(sel("systemOrangeColor"))
	case "failed", "invalid":
		return colors.Send(sel("systemRedColor"))
	default:
		return colors.Send(sel("tertiaryLabelColor"))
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
