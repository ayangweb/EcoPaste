//go:build darwin

package macos

import (
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func pluginTestValues() presentation.SettingsValues {
	return presentation.SettingsValues{
		Plugins: []presentation.SettingsPlugin{{
			ID:          "ocr",
			Name:        "图片文字识别",
			Author:      "EcoPaste",
			Description: "识别图片中的文字",
			Version:     "1.0.0",
			State:       "running",
			Enabled:     true,
			Permissions: []string{"network"},
			Config: []presentation.SettingsPluginField{
				{
					Key: "provider", Type: "select", Title: "识别方式", Value: "auto",
					Options: []presentation.SettingsPluginOption{{Value: "auto", Label: "自动"}},
				},
				{Key: "languages", Type: "string", Title: "识别语言", Value: "zh-Hans,en-US"},
				{Key: "apiKey", Type: "password", Title: "API Key", Value: "secret"},
				{Key: "enabled", Type: "boolean", Title: "启用", Value: true},
			},
			Commands: []presentation.SettingsPluginCommand{{
				ID:          "test",
				Title:       "测试",
				Description: "运行测试命令",
				Inputs: []presentation.SettingsPluginField{
					{Key: "text", Type: "string", Title: "文本", Value: "hello"},
				},
			}},
		}},
		PluginCatalog: []presentation.SettingsPluginCatalogItem{
			{ID: "ocr", Name: "图片文字识别", Installed: true, InstalledVersion: "1.0.0", AvailableVersion: "1.0.0"},
			{
				ID: "wechat-ime", Name: "微信输入法同步",
				Description:      "通过微信输入法跨设备同步文本与图片",
				AvailableVersion: "0.2.0",
			},
		},
	}
}

func pluginActionButton(view *SettingsView, id, action string) objc.ID {
	for _, button := range view.pluginButtons {
		binding := settingsPluginActions[button]
		if binding != nil && binding.view == view && binding.id == id && binding.action == action {
			return button
		}
	}
	return 0
}

func pluginButtonsForAction(view *SettingsView, action string) []objc.ID {
	var buttons []objc.ID
	for _, button := range view.pluginButtons {
		if settingsViews[button] == view && button.Send(sel("action")) == objc.ID(sel(action)) {
			buttons = append(buttons, button)
		}
	}
	return buttons
}

func pluginRowFor(view *SettingsView, id string) objc.ID {
	for row, state := range settingsPluginRows {
		if state.view == view && state.id == id {
			return row
		}
	}
	return 0
}

func pluginFieldsWithPrefix(view *SettingsView, prefix string) []*settingsField {
	var fields []*settingsField
	for _, field := range view.fields {
		if field.tab == "plugins" && len(field.path) >= len(prefix) && field.path[:len(prefix)] == prefix {
			fields = append(fields, field)
		}
	}
	return fields
}

func pluginFieldAt(view *SettingsView, path string) *settingsField {
	for _, field := range view.fields {
		if field.tab == "plugins" && field.path == path {
			return field
		}
	}
	return nil
}

func TestSettingsPluginListSplitsInstalledAndCatalog(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())

		if pluginRowFor(view, "ocr") == 0 {
			t.Errorf("installed plugin row was not rendered")
		}
		if pluginRowFor(view, "wechat-ime") != 0 {
			t.Errorf("catalog-only plugin rendered as an installed row")
		}
		if button := pluginActionButton(view, "ocr", "install"); button != 0 {
			t.Errorf("installed plugin duplicated with an install button: %q", goString(button.Send(sel("title"))))
		}
		button := pluginActionButton(view, "wechat-ime", "install")
		if button == 0 {
			t.Errorf("catalog plugin is missing its install button")
		} else if got, want := goString(button.Send(sel("title"))), i18n.T(i18n.SettingsPluginsInstall); got != want {
			t.Errorf("install button title = %q, want %q", got, want)
		}
		if len(pluginButtonsForAction(view, "pluginDetailPressed:")) != 1 {
			t.Errorf("installed row detail buttons were not bound once")
		}
		if field := pluginFieldAt(view, presentation.PluginEnabledPath("ocr")); field == nil || field.kind != "bool" {
			t.Errorf("installed row is missing its enable switch")
		} else if field.control == 0 || settingsViews[field.control] != view {
			t.Errorf("installed enable switch is not wired to the settings view")
		}
		if view.pluginSearch == 0 || view.pluginFilterControl == 0 {
			t.Errorf("list header is missing search or filter controls")
		}
		if len(pluginFieldsWithPrefix(view, "plugins.ocr.config.")) != 0 {
			t.Errorf("list view rendered configuration fields before opening detail")
		}
		if len(view.commandInputs) != 0 {
			t.Errorf("list view registered command inputs before opening detail")
		}
	})
}

func TestSettingsPluginFilterValues(t *testing.T) {
	values := pluginTestValues()
	values.Plugins = append(values.Plugins, presentation.SettingsPlugin{
		ID: "wechat-ime", Name: "微信输入法同步", Description: "跨设备同步", Version: "0.1.0",
	})
	values.PluginCatalog[1].Installed = true
	values.PluginCatalog[1].InstalledVersion = "0.1.0"

	installed, available := pluginFilterValues(values, settingsPluginFilterAll, "")
	if len(installed) != 2 || len(available) != 0 {
		t.Errorf("all filter = %d installed, %d available; want 2, 0", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterInstalled, "")
	if len(installed) != 2 || len(available) != 0 {
		t.Errorf("installed filter = %d installed, %d available; want 2, 0", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterAvailable, "")
	if len(installed) != 0 || len(available) != 0 {
		t.Errorf("available filter = %d installed, %d available; want 0, 0 for an installed catalog", len(installed), len(available))
	}

	values = pluginTestValues()
	installed, available = pluginFilterValues(values, settingsPluginFilterAll, "")
	if len(installed) != 1 || len(available) != 1 || available[0].ID != "wechat-ime" {
		t.Errorf("installed plugins must not be repeated in the catalog: %d installed, %d available", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterAll, "ecopaste")
	if len(installed) != 1 || len(available) != 0 {
		t.Errorf("author search = %d installed, %d available; want 1, 0", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterAll, "同步文本")
	if len(installed) != 0 || len(available) != 1 {
		t.Errorf("description search = %d installed, %d available; want 0, 1", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterAll, "wechat")
	if len(installed) != 0 || len(available) != 1 {
		t.Errorf("id search = %d installed, %d available; want 0, 1", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterInstalled, "微信")
	if len(installed) != 0 || len(available) != 0 {
		t.Errorf("installed filter with catalog query = %d installed, %d available; want 0, 0", len(installed), len(available))
	}
	installed, available = pluginFilterValues(values, settingsPluginFilterAll, "zzz")
	if len(installed) != 0 || len(available) != 0 {
		t.Errorf("empty search = %d installed, %d available; want 0, 0", len(installed), len(available))
	}
}

func TestSettingsPluginFilterAndSearchHandlers(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		values := pluginTestValues()
		view.SetProp("values", values)

		view.setPluginFilter(settingsPluginFilterAvailable)
		if view.pluginFilter != settingsPluginFilterAvailable {
			t.Errorf("filter = %d, want available", view.pluginFilter)
		}
		if pluginRowFor(view, "ocr") != 0 {
			t.Errorf("available filter still rendered installed row")
		}
		if pluginActionButton(view, "wechat-ime", "install") == 0 {
			t.Errorf("available filter is missing install button")
		}

		view.pluginSearch.Send(sel("setStringValue:"), nsString("zzz"))
		settingsPluginSearchChanged(0, 0, view.pluginSearch)
		if view.pluginQuery != "zzz" {
			t.Errorf("query = %q, want zzz", view.pluginQuery)
		}
		if len(settingsPluginActions) != 0 {
			t.Errorf("empty search left %d stale action bindings", len(settingsPluginActions))
		}
		if pluginRowFor(view, "ocr") != 0 {
			t.Errorf("empty search left an installed row")
		}

		view.setPluginFilter(settingsPluginFilterAll)
		view.pluginSearch.Send(sel("setStringValue:"), nsString("微信"))
		settingsPluginSearchChanged(0, 0, view.pluginSearch)
		if pluginActionButton(view, "wechat-ime", "install") == 0 {
			t.Errorf("search did not keep matching catalog item")
		}
		if pluginRowFor(view, "ocr") != 0 {
			t.Errorf("search did not remove non-matching installed row")
		}

		view.pluginSearch.Send(sel("setStringValue:"), nsString("  "))
		settingsPluginSearchChanged(0, 0, view.pluginSearch)
		if view.pluginQuery != "" {
			t.Errorf("blank query = %q, want empty", view.pluginQuery)
		}
		if pluginRowFor(view, "ocr") == 0 {
			t.Errorf("clearing search did not restore installed row")
		}
	})
}

func TestSettingsPluginFilterTabsControl(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())

		tabs := view.pluginFilterControl
		state := settingsPluginFilterTabsByView[tabs]
		if tabs == 0 || state == nil {
			t.Fatalf("filter tabs control was not created")
		}
		wantLabels := []string{
			i18n.T(i18n.SettingsPluginsFilterAll),
			i18n.T(i18n.SettingsPluginsFilterInstalled),
			i18n.T(i18n.SettingsPluginsFilterAvailable),
		}
		if !reflect.DeepEqual(state.labels, wantLabels) {
			t.Errorf("filter labels = %q, want %q", state.labels, wantLabels)
		}
		if state.selected != settingsPluginFilterAll || state.slide.value != 0 || state.slide.target != 0 {
			t.Errorf("initial tab state = selected %d, slide %v->%v", state.selected, state.slide.value, state.slide.target)
		}
		if got := goString(send[objc.ID](tabs, sel("accessibilityLabel"))); got != i18n.T(i18n.SettingsPluginsFilterA11y) {
			t.Errorf("accessibility label = %q", got)
		}
		if got := goString(tabs.Send(sel("accessibilityRole"))); got != "AXTabGroup" {
			t.Errorf("accessibility role = %q, want AXTabGroup", got)
		}
		if got := goString(tabs.Send(sel("accessibilityValue"))); got != wantLabels[0] {
			t.Errorf("accessibility value = %q, want %q", got, wantLabels[0])
		}

		rect := bounds(tabs)
		if rect.Size.Height != settingsControlHeight {
			t.Errorf("filter tabs height = %v, want %v", rect.Size.Height, settingsControlHeight)
		}
		slotWidth := (rect.Size.Width - 2*settingsPluginFilterPadding) / 3
		for index := range 3 {
			point := CGPoint{
				X: settingsPluginFilterPadding + (float64(index)+0.5)*slotWidth,
				Y: rect.Size.Height / 2,
			}
			if got := settingsPluginFilterIndexAtPoint(rect, point); got != index {
				t.Errorf("index at %+v = %d, want %d", point, got, index)
			}
		}
		if got := settingsPluginFilterIndexAtPoint(rect, CGPoint{X: -1, Y: 4}); got != -1 {
			t.Errorf("outside point index = %d, want -1", got)
		}
		if got := settingsPluginFilterIndexAtPoint(rect, CGPoint{X: 1, Y: 4}); got != -1 {
			t.Errorf("track padding point index = %d, want -1", got)
		}

		state.setHover(settingsPluginFilterInstalled)
		if state.hover != settingsPluginFilterInstalled || state.hovers[settingsPluginFilterInstalled].target != 1 {
			t.Errorf("hover state did not track the installed tab")
		}
		state.setHover(settingsPluginFilterAll)
		if state.hover != -1 || state.hovers[settingsPluginFilterAll].target != 0 {
			t.Errorf("selected tab must not keep a hover target")
		}

		view.setPluginFilter(settingsPluginFilterAvailable)
		if state.selected != settingsPluginFilterAvailable || state.slide.target != float64(settingsPluginFilterAvailable) {
			t.Errorf("selection = %d, slide target = %v", state.selected, state.slide.target)
		}
		if got := goString(tabs.Send(sel("accessibilityValue"))); got != wantLabels[settingsPluginFilterAvailable] {
			t.Errorf("accessibility value after switch = %q", got)
		}
	})
}

func TestSettingsPluginTextInputs(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())
		view.openPluginDetail("ocr")
		if view.pluginDetailID != "ocr" {
			t.Errorf("detail did not open")
		}

		textFields := 0
		for _, field := range pluginFieldsWithPrefix(view, "plugins.ocr.config.") {
			if field.kind != "text" {
				continue
			}
			textFields++
			if field.control == 0 || field.input == nil {
				t.Errorf("plugin text field %q is not wired", field.path)
			}
		}
		if textFields != 2 {
			t.Errorf("plugin text fields = %d, want 2", textFields)
		}
		if popup := pluginFieldAt(view, presentation.PluginConfigPath("ocr", "provider")); popup == nil || popup.kind != "popup" {
			t.Errorf("select config field was not rendered as a popup")
		}
		if boolean := pluginFieldAt(view, presentation.PluginConfigPath("ocr", "enabled")); boolean == nil || boolean.kind != "bool" {
			t.Errorf("boolean config field was not rendered as a switch")
		}
		if enable := pluginFieldAt(view, presentation.PluginEnabledPath("ocr")); enable == nil {
			t.Errorf("detail is missing the plugin enable switch")
		}
		if len(view.commandInputs) != 1 {
			t.Errorf("plugin command inputs = %d, want 1", len(view.commandInputs))
		}
		if len(pluginFieldsWithPrefix(view, "plugins.ocr.config.")) != 4 {
			t.Errorf("detail config fields = %d, want 4", len(pluginFieldsWithPrefix(view, "plugins.ocr.config.")))
		}
	})
}

func TestSettingsPluginBackRestoresListAndCleansDetail(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())
		view.openPluginDetail("ocr")
		backButtons := pluginButtonsForAction(view, "pluginBackPressed:")
		if len(backButtons) != 1 {
			t.Errorf("back buttons = %d, want 1", len(backButtons))
			return
		}
		settingsPluginBackPressed(0, 0, backButtons[0])
		if view.pluginDetailID != "" {
			t.Errorf("detail id = %q after back, want empty", view.pluginDetailID)
		}
		if len(pluginFieldsWithPrefix(view, "plugins.ocr.config.")) != 0 {
			t.Errorf("configuration fields survived detail close")
		}
		if len(view.commandInputs) != 0 {
			t.Errorf("command inputs survived detail close")
		}
		if pluginRowFor(view, "ocr") == 0 {
			t.Errorf("back did not restore installed row")
		}
		if pluginFieldAt(view, presentation.PluginEnabledPath("ocr")) == nil {
			t.Errorf("list enable switch was not restored after back")
		}
	})
}

func TestSettingsPluginCommandAndActionBindings(t *testing.T) {
	onMain(func() {
		var changes []presentation.SettingsChange
		view := newSettings(settingsEmitterFunc(func(_ string, data any) {
			if change, ok := data.(presentation.SettingsChange); ok {
				changes = append(changes, change)
			}
		}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())
		view.openPluginDetail("ocr")

		var runButton objc.ID
		for button, binding := range settingsPluginCommands {
			if binding.view == view && binding.path == presentation.PluginCommandPath("ocr", "test") {
				runButton = button
			}
		}
		if runButton == 0 {
			t.Errorf("command run button was not registered")
		} else {
			if settingsViews[runButton] != view {
				t.Errorf("command run button does not resolve its view")
			}
			if !send[bool](runButton, sel("isEnabled")) {
				t.Errorf("running plugin command button is disabled")
			}
			if got, want := goString(runButton.Send(sel("accessibilityLabel"))), i18n.Tf(i18n.SettingsPluginsRunA11y, "测试"); got != want {
				t.Errorf("run accessibility label = %q, want %q", got, want)
			}
			if len(view.commandInputs) == 1 {
				view.commandInputs[0].setStringValue("hello world")
			}
			settingsPluginCommandPressed(0, 0, runButton)
			if len(changes) != 1 {
				t.Errorf("command changes = %d, want 1", len(changes))
			} else if changes[0].Path != presentation.PluginCommandPath("ocr", "test") {
				t.Errorf("command path = %q", changes[0].Path)
			} else if got, ok := changes[0].Value.(map[string]any); !ok || got["text"] != "hello world" {
				t.Errorf("command input = %#v", changes[0].Value)
			}
			changes = nil
		}

		button := pluginActionButton(view, "ocr", "install")
		if button == 0 {
			t.Errorf("reinstall action button was not rendered")
		} else {
			if binding := settingsPluginActions[button]; binding == nil || binding.path != presentation.PluginActionPath("ocr", "install") {
				t.Errorf("reinstall action binding = %+v", binding)
			}
			settingsPluginActionPressed(0, 0, button)
			if len(changes) != 1 || changes[0].Path != presentation.PluginActionPath("ocr", "install") || changes[0].Value != nil {
				t.Errorf("install action change = %+v", changes)
			}
		}
		uninstall := pluginActionButton(view, "ocr", "uninstall")
		if uninstall == 0 {
			t.Errorf("uninstall action button was missing")
		} else if state := settingsButtons[uninstall]; state == nil || state.variant != settingsButtonDestructive {
			t.Errorf("uninstall button does not use the destructive variant")
		}

		disabled := pluginTestValues()
		disabled.Plugins[0].State = "disabled"
		view.SetProp("values", disabled)
		runButton = 0
		for button, binding := range settingsPluginCommands {
			if binding.view == view && binding.path == presentation.PluginCommandPath("ocr", "test") {
				runButton = button
			}
		}
		if runButton == 0 {
			t.Errorf("disabled plugin command button was not re-registered")
		} else {
			if send[bool](runButton, sel("isEnabled")) {
				t.Errorf("disabled plugin command button is enabled")
			}
			if tip := send[objc.ID](runButton, sel("toolTip")); tip == 0 || goString(tip) != i18n.T(i18n.SettingsPluginsRunDisabledHint) {
				t.Errorf("disabled command tooltip = %q", goString(tip))
			}
		}
	})
}

func TestSettingsPluginManageButtonFollowsSemverFlag(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"

		values := pluginTestValues()
		view.SetProp("values", values)
		view.openPluginDetail("ocr")
		button := pluginActionButton(view, "ocr", "install")
		if button == 0 {
			t.Errorf("manage section has no install button")
		} else if got, want := goString(button.Send(sel("title"))), i18n.T(i18n.SettingsPluginsReinstall); got != want {
			t.Errorf("same-version button = %q, want %q", got, want)
		}

		values.PluginCatalog[0].AvailableVersion = "0.9.0"
		values.PluginCatalog[0].UpdateAvailable = false
		view.SetProp("values", values)
		button = pluginActionButton(view, "ocr", "install")
		if button == 0 {
			t.Errorf("manage section has no install button after downgrade")
		} else if got, want := goString(button.Send(sel("title"))), i18n.T(i18n.SettingsPluginsReinstall); got != want {
			t.Errorf("downgrade button = %q, want %q", got, want)
		}

		values.PluginCatalog[0].AvailableVersion = "1.1.0"
		values.PluginCatalog[0].UpdateAvailable = true
		view.SetProp("values", values)
		button = pluginActionButton(view, "ocr", "install")
		if button == 0 {
			t.Errorf("manage section has no update button")
		} else if got, want := goString(button.Send(sel("title"))), i18n.T(i18n.SettingsPluginsUpdate); got != want {
			t.Errorf("update button = %q, want %q", got, want)
		}
	})
}

func pluginDocumentContains(view *SettingsView, want string) bool {
	count := func(subviews objc.ID) int { return int(send[uint](subviews, sel("count"))) }
	stack := []objc.ID{view.pluginsDocument}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		children := current.Send(sel("subviews"))
		for index := 0; index < count(children); index++ {
			child := children.Send(sel("objectAtIndex:"), uint(index))
			if send[bool](child, sel("respondsToSelector:"), sel("stringValue")) &&
				goString(child.Send(sel("stringValue"))) == want {
				return true
			}
			stack = append(stack, child)
		}
	}
	return false
}

func TestSettingsPluginDetailShowsUpdateHintInList(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		values := pluginTestValues()
		values.PluginCatalog[0].AvailableVersion = "1.1.0"
		values.PluginCatalog[0].UpdateAvailable = true
		view.SetProp("values", values)
		if !pluginDocumentContains(view, i18n.Tf(i18n.SettingsPluginsUpdateAvailable, "1.1.0")) {
			t.Errorf("installed row is missing the update hint label")
		}
	})
}

func TestSettingsPluginDetailRendersFailedState(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		values := pluginTestValues()
		values.Plugins[0].State = "failed"
		values.Plugins[0].Error = "plugin exited with status 1"
		view.SetProp("values", values)
		view.openPluginDetail("ocr")

		if got := pluginStateText(values.Plugins[0]); got != i18n.T(i18n.SettingsPluginsStateFailed) {
			t.Errorf("failed state text = %q", got)
		}
		if !pluginStateFailed(values.Plugins[0]) {
			t.Errorf("failed state was not detected")
		}
		if !pluginDocumentContains(view, i18n.T(i18n.SettingsPluginsStateFailed)) {
			t.Errorf("detail view is missing the failed state label")
		}
		if !pluginDocumentContains(view, values.Plugins[0].Error) {
			t.Errorf("detail view is missing the full error message")
		}
	})
}

func TestSettingsPluginRowHitTest(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())
		row := pluginRowFor(view, "ocr")
		if row == 0 {
			t.Errorf("row was not rendered")
			return
		}
		if !send[bool](row, sel("isFlipped")) {
			t.Errorf("plugin row must be flipped to match document coordinates")
		}
		state := settingsPluginRows[row]
		frame := send[CGRect](row, sel("frame"))
		center := CGPoint{X: frame.Origin.X + frame.Size.Width/2, Y: frame.Origin.Y + frame.Size.Height/2}
		if got := send[objc.ID](row, sel("hitTest:"), center); got != row {
			t.Errorf("row center hit = %v, want row", got)
		}
		switchFrame := send[CGRect](state.switchView, sel("frame"))
		switchPoint := CGPoint{
			X: frame.Origin.X + switchFrame.Origin.X + switchFrame.Size.Width/2,
			Y: frame.Origin.Y + switchFrame.Origin.Y + switchFrame.Size.Height/2,
		}
		if got := send[objc.ID](row, sel("hitTest:"), switchPoint); got != state.switchView {
			t.Errorf("switch point hit = %v, want switch %v", got, state.switchView)
		}
		linkFrame := send[CGRect](state.linkView, sel("frame"))
		linkPoint := CGPoint{
			X: frame.Origin.X + linkFrame.Origin.X + linkFrame.Size.Width/2,
			Y: frame.Origin.Y + linkFrame.Origin.Y + linkFrame.Size.Height/2,
		}
		if got := send[objc.ID](row, sel("hitTest:"), linkPoint); got != state.linkView {
			t.Errorf("link point hit = %v, want link %v", got, state.linkView)
		}
		outside := CGPoint{X: center.X, Y: frame.Origin.Y + frame.Size.Height + 8}
		if got := send[objc.ID](row, sel("hitTest:"), outside); got != 0 {
			t.Errorf("outside point hit = %v, want nil", got)
		}
	})
}

func TestSettingsPluginEmptyStates(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		defer view.Close()
		view.currentTab = "plugins"

		view.SetProp("values", presentation.SettingsValues{})
		if len(settingsPluginActions) != 0 || len(settingsPluginCommands) != 0 {
			t.Errorf("empty values left plugin bindings behind")
		}
		if view.pluginSearch == 0 || view.pluginFilterControl == 0 {
			t.Errorf("empty state lost the list header")
		}

		view.SetProp("values", presentation.SettingsValues{
			Plugins: []presentation.SettingsPlugin{{ID: "wechat-ime", Name: "微信输入法同步", Version: "0.1.0", State: "disabled"}},
		})
		if pluginRowFor(view, "wechat-ime") == 0 {
			t.Errorf("installed-only plugin row was not rendered")
		}
		if len(settingsPluginActions) != 0 {
			t.Errorf("catalog actions rendered without catalog items")
		}

		view.setPluginFilter(settingsPluginFilterAvailable)
		if pluginRowFor(view, "wechat-ime") != 0 {
			t.Errorf("available filter kept installed row without a catalog")
		}
	})
}

func TestSettingsPluginStructureSignatureIgnoresFieldValues(t *testing.T) {
	base := pluginTestValues()
	baseSignature := pluginsStructureSignature(base)

	edited := pluginTestValues()
	edited.Plugins[0].Config[1].Value = "en-US"
	edited.Plugins[0].Commands[0].Inputs[0].Value = "other"
	edited.Plugins[0].Enabled = false
	if got := pluginsStructureSignature(edited); got != baseSignature {
		t.Errorf("editing control values or enable state must not rebuild the page")
	}

	state := pluginTestValues()
	state.Plugins[0].State = "failed"
	state.Plugins[0].Error = "exit status 1"
	if got := pluginsStructureSignature(state); got == baseSignature {
		t.Errorf("state or error change did not alter the plugin signature")
	}

	author := pluginTestValues()
	author.Plugins[0].Author = "Community"
	if got := pluginsStructureSignature(author); got == baseSignature {
		t.Errorf("author change did not alter the plugin signature")
	}

	update := pluginTestValues()
	update.PluginCatalog[0].AvailableVersion = "1.2.0"
	update.PluginCatalog[0].UpdateAvailable = true
	if got := pluginsStructureSignature(update); got == baseSignature {
		t.Errorf("catalog update change did not alter the plugin signature")
	}
}

func TestSettingsPluginCleanupOnCloseReleasesBindings(t *testing.T) {
	onMain(func() {
		view := newSettings(settingsEmitterFunc(func(string, any) {}))
		view.currentTab = "plugins"
		view.SetProp("values", pluginTestValues())
		tabs := view.pluginFilterControl
		view.openPluginDetail("ocr")
		view.Close()
		if settingsPluginFilterTabsByView[tabs] != nil {
			t.Errorf("filter tabs state leaked after close")
		}
		for control, binding := range settingsPluginActions {
			if binding.view == view {
				t.Errorf("action binding leaked for %v", control)
			}
		}
		for control, binding := range settingsPluginCommands {
			if binding.view == view {
				t.Errorf("command binding leaked for %v", control)
			}
		}
		for control, binding := range settingsPluginOpenButtons {
			if binding.view == view {
				t.Errorf("open binding leaked for %v", control)
			}
		}
		for row, state := range settingsPluginRows {
			if state.view == view {
				t.Errorf("row state leaked for %v", row)
			}
		}
		if len(view.pluginButtons) != 0 || len(view.pluginIcons) != 0 || len(view.commandInputs) != 0 {
			t.Errorf("plugin content references were not released")
		}
		if view.pluginSearch != 0 || view.pluginFilterControl != 0 {
			t.Errorf("header controls were not released")
		}
		if len(pluginFieldsWithPrefix(view, "plugins.")) != 0 {
			t.Errorf("plugin fields survived close")
		}
	})
}

func TestSettingsPluginPermissionsText(t *testing.T) {
	plugin := presentation.SettingsPlugin{Permissions: []string{"clipboard.read", "network"}}
	got := pluginPermissionsText(plugin)
	want := i18n.T(i18n.SettingsPluginsPermissions) + ": " + pluginPermissionName("clipboard.read") + "、" + pluginPermissionName("network")
	if got != want {
		t.Errorf("permissions text = %q, want %q", got, want)
	}
	empty := pluginPermissionsText(presentation.SettingsPlugin{})
	if !reflect.DeepEqual(empty, i18n.T(i18n.SettingsPluginsPermissions)+": "+i18n.T(i18n.SettingsPluginsNoPermission)) {
		t.Errorf("empty permissions text = %q", empty)
	}
}
