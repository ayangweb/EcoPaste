//go:build darwin

package macos

import (
	"slices"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

// SettingsComponent is the native settings window's content view.
const SettingsComponent = "ecopaste.settings"

// settingsEmitter reports a settings window's events to its element.
type settingsEmitter interface {
	Emit(name string, data any)
}

// SettingsView is the AppKit settings window content.
type SettingsView struct {
	cx                  settingsEmitter
	view                objc.ID
	tabs                objc.ID
	notices             *noticeHost
	dataDirHint         *settingsInfo
	restore             objc.ID
	accessibilityStatus objc.ID
	fullDiskStatus      objc.ID
	appsDocument        objc.ID
	appsTop             float64
	appsHost            objc.ID
	apps                []presentation.SettingsApp
	appsRowViews        []settingsAppRowView
	appRules            *settingsAppRulePopover
	pluginsDocument     objc.ID
	pluginsRendered     bool
	pluginsSignature    string
	pluginSearch        objc.ID
	pluginFilterControl objc.ID
	pluginFilter        int
	pluginQuery         string
	pluginDetailID      string
	pluginButtons       []objc.ID
	pluginIcons         []*nsgo.View
	commandInputs       []*textInput
	shortcutRecorders   []*shortcutRecorder
	infoButtons         []objc.ID
	buttons             []objc.ID
	lastValues          presentation.SettingsValues
	fields              []*settingsField
	currentTab          string
	pageHeights         map[string]float64
	pageViews           map[string]objc.ID
	targetWindowHeight  float64
	language            string
	texts               []func()
	tabItems            map[string]objc.ID
	aboutIcons          []*nsgo.View
}

type settingsField struct {
	path    string
	tab     string
	kind    string
	control objc.ID
	options []string
	choices []settingsOption
	title   i18n.Key
	get     func(presentation.SettingsValues) any
	sound   *soundPicker
	input   *textInput
}

const (
	settingsWidth                  = 480.0
	settingsNavigationHeight       = 80.0
	settingsMinimumWindowHeight    = 420.0
	settingsMinimumPageHeight      = settingsMinimumWindowHeight - settingsNavigationHeight
	settingsScreenMargin           = 24.0
	settingsPageTransitionDuration = 0.18
)

var settingsTabs = map[string]i18n.Key{
	"general":     i18n.SettingsTabGeneral,
	"appearance":  i18n.SettingsTabAppearance,
	"clipboard":   i18n.SettingsTabClipboard,
	"interaction": i18n.SettingsTabInteraction,
	"shortcuts":   i18n.SettingsTabShortcuts,
	"data":        i18n.SettingsTabData,
	"plugins":     i18n.SettingsTabPlugins,
	"about":       i18n.SettingsTabAbout,
}

// SettingsTabTitle returns the localized title of a primary settings tab.
func SettingsTabTitle(name string) string {
	title, ok := settingsTabs[name]
	if !ok {
		return name
	}
	return i18n.T(title)
}

// InitialSettingsTab returns the tab a new settings window should show.
func InitialSettingsTab() string {
	settingsTabMu.Lock()
	defer settingsTabMu.Unlock()
	if _, ok := settingsTabs[pendingSettingsTab]; ok {
		return pendingSettingsTab
	}
	return "general"
}

var (
	registerSettingsOnce sync.Once
	settingsTarget       objc.ID
	settingsViews        = map[objc.ID]*SettingsView{}
	settingsTabMu        sync.Mutex
	settingsOpenViews    = map[*SettingsView]struct{}{}
	pendingSettingsTab   string
)

// SelectSettingsTab shows the named tab when the settings window is open,
// or on the next open otherwise. It reports whether the name is known.
func SelectSettingsTab(tab string) bool {
	_, ok := settingsTabs[tab]
	if !ok {
		return false
	}
	settingsTabMu.Lock()
	if len(settingsOpenViews) == 0 {
		pendingSettingsTab = tab
		settingsTabMu.Unlock()
		return true
	}
	views := make([]*SettingsView, 0, len(settingsOpenViews))
	for view := range settingsOpenViews {
		views = append(views, view)
	}
	settingsTabMu.Unlock()
	// This runs on the reactive graph when the clipboard panel's gear opens
	// settings; the tab view is AppKit, so switch it on the main thread. A
	// view closed between the snapshot and here is skipped.
	onMain(func() {
		for _, view := range views {
			settingsTabMu.Lock()
			_, open := settingsOpenViews[view]
			settingsTabMu.Unlock()
			if open {
				view.selectTabNotify(tab)
			}
		}
	})
	return true
}

// NewSettings builds the native settings controls.
func NewSettings(cx *core.NativeContext) core.NativeComponent {
	return newSettings(cx)
}

func newSettings(cx settingsEmitter) *SettingsView {
	registerSettingsOnce.Do(registerSettingsTargets)
	registerSettingsLayoutOnce.Do(registerSettingsLayoutTargets)
	v := &SettingsView{
		cx:          cx,
		view:        objc.ID(settingsRootClass).Send(sel("new")),
		language:    string(i18n.Current()),
		tabItems:    map[string]objc.ID{},
		pageHeights: map[string]float64{},
		pageViews:   map[string]objc.ID{},
	}
	v.view.Send(sel("setAutoresizesSubviews:"), false)
	settingsRoots[v.view] = v

	v.tabs = objc.ID(class("NSTabView")).Send(sel("new"))
	v.tabs.Send(sel("setTabViewType:"), int64(6))
	v.tabs.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: 0, Y: 0},
		Size:   CGSize{Width: settingsWidth, Height: settingsMinimumPageHeight},
	})
	v.tabs.Send(sel("setAutoresizingMask:"), int64(18))
	v.view.Send(sel("addSubview:"), v.tabs)
	v.tabs.Send(sel("release"))

	v.buildGeneralPage()
	v.buildAppearancePage()
	v.buildClipboardPage()
	v.buildInteractionPage()
	v.buildShortcutsPage()
	v.buildDataPage()
	v.buildPluginsPage()
	v.buildAboutPage()
	settingsTabMu.Lock()
	settingsOpenViews[v] = struct{}{}
	tab := pendingSettingsTab
	pendingSettingsTab = ""
	settingsTabMu.Unlock()
	if tab == "" {
		tab = "general"
	}
	// The page builders use currentTab to associate controls with their
	// category. NSTabView initially selects the first added page.
	v.currentTab = "general"
	v.selectTab(tab)
	v.notices = newNoticeHost(v.view, noticeMargin)
	return v
}

func (v *SettingsView) selectTab(tab string) {
	_, ok := settingsTabs[tab]
	if !ok {
		return
	}
	v.applyTab(tab)
}

func (v *SettingsView) selectTabNotify(tab string) {
	_, ok := settingsTabs[tab]
	if !ok {
		return
	}
	v.applyTab(tab)
	v.cx.Emit("tabSelected", tab)
}

func (v *SettingsView) applyTab(name string) {
	if v.currentTab == name {
		return
	}
	v.closeSourceAppRules()
	if v.currentTab == "data" {
		v.dataDirHint.hide()
	}
	v.tabs.Send(sel("selectTabViewItemWithIdentifier:"), nsString(name))
	v.currentTab = name
	v.resizeWindow(true)
	window := v.view.Send(sel("window"))
	if window != 0 && send[bool](window, sel("isVisible")) {
		animateIn(v.pageViews[name], settingsPageTransitionDuration)
	}
	// The global permission observer keeps these cached grants up to date.
	if name == "general" {
		v.refreshPermissionLabels()
	}
}

// View implements core.NativeComponent.
func (v *SettingsView) View() any { return v.view }

// SetProp implements core.NativeComponent.
func (v *SettingsView) SetProp(name string, value any) {
	switch name {
	case "language":
		if language, ok := value.(string); ok {
			v.applyLanguage(language)
		}
	case "values":
		if values, ok := value.(presentation.SettingsValues); ok {
			v.apply(values)
		}
	case "tab":
		if tab, ok := value.(string); ok {
			v.selectTab(tab)
		}
	}
}

// Command implements core.NativeComponent.
func (v *SettingsView) Command(name string, args any) {
	switch name {
	case "notice":
		if notice, ok := args.(Notice); ok {
			v.notices.show(notice, time.Now())
		}
	case "settingsRejected":
		v.apply(v.lastValues)
	case "shortcutAccepted":
		change, ok := args.(presentation.SettingsChange)
		if !ok {
			return
		}
		if recorder := v.shortcutRecorder(change.Path); recorder != nil {
			value, _ := change.Value.(string)
			recorder.acceptRecording(value)
		}
	case "shortcutRejected":
		path, _ := args.(string)
		if recorder := v.shortcutRecorder(path); recorder != nil {
			recorder.rejectRecording()
		}
	}
}

func (v *SettingsView) shortcutRecorder(path string) *shortcutRecorder {
	for _, recorder := range v.shortcutRecorders {
		if recorder.path == path {
			return recorder
		}
	}
	return nil
}

// apply reconciles the native controls with the persisted values. Each list and
// popup updates itself only when its data changed, so changing one setting does
// not reload or re-scroll unrelated regions.
func (v *SettingsView) apply(values presentation.SettingsValues) {
	prev := v.lastValues
	if v.dataDirHint != nil && prev.DataDir != values.DataDir {
		v.dataDirHint.setDetail(values.DataDir)
	}
	if v.restore != 0 && send[bool](v.restore, sel("isEnabled")) != values.CanRestoreDataDir {
		v.restore.Send(sel("setEnabled:"), values.CanRestoreDataDir)
	}
	v.applyApps(values)
	v.applyPlugins(values)
	v.applyShortcuts(values)
	for _, field := range v.fields {
		switch field.kind {
		case "bool":
			on, _ := field.get(values).(bool)
			state := boolInt(on)
			if send[int64](field.control, sel("state")) != state {
				field.control.Send(sel("setState:"), state)
			}
		case "popup":
			if field.sound != nil {
				v.applySoundPicker(field, values)
			}
			value, _ := field.get(values).(string)
			if selectPopup(field, value) {
				v.layoutPopup(field)
			}
		case "text":
			if field.input == nil {
				continue
			}
			value := pluginFieldString(field.get(values))
			if send[objc.ID](field.input.field, sel("currentEditor")) == 0 &&
				field.input.stringValue() != value {
				field.input.setStringValue(value)
			}
		}
	}
	v.lastValues = values
	if v.appRules != nil && prev.SecretHandling != values.SecretHandling {
		v.appRules.update(v.apps[v.appRules.row].Mode, values.SecretHandling)
	}
}

func selectPopup(field *settingsField, value string) bool {
	index := slices.Index(field.options, value)
	if index < 0 {
		index = len(field.options)
		field.options = append(field.options, value)
		field.control.Send(sel("addItemWithTitle:"), nsString(value))
	}
	if send[int64](field.control, sel("indexOfSelectedItem")) == int64(index) {
		return false
	}
	field.control.Send(sel("selectItemAtIndex:"), int64(index))
	return true
}

func boolInt(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

// Close implements core.NativeComponent.
func (v *SettingsView) Close() {
	v.notices.close(true)
	v.cleanupPluginControls()
	settingsTabMu.Lock()
	delete(settingsOpenViews, v)
	settingsTabMu.Unlock()
	delete(settingsRoots, v.view)
	for _, icon := range v.aboutIcons {
		icon.Close()
	}
	v.aboutIcons = nil
	for control, pill := range permissionPills {
		if pill.owner == v {
			pill.close()
			delete(permissionPills, control)
		}
	}
	for control, owner := range settingsViews {
		if owner == v {
			delete(settingsViews, control)
		}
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
			input.dispose()
		}
	}
	v.commandInputs = nil
	for _, field := range v.fields {
		if field.kind == "removed" {
			continue
		}
		if field.kind == "popup" {
			discardSettingsPopup(field.control)
		}
		if field.input != nil {
			field.input.dispose()
			field.input = nil
		}
	}
	v.discardSourceAppRows()
	v.closeShortcutRecorders()
	v.closeSettingsInfoButtons()
	v.closeSettingsButtons()
	v.view.Send(sel("release"))
}
