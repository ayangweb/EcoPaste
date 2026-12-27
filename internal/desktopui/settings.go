package desktopui

import (
	"log/slog"
	"reflect"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type settingsState struct {
	model         SettingsModel
	post          func(func())
	readOnly      bool
	scope         *core.Scope
	notices       *noticeCenter
	values        *core.Signal[presentation.SettingsValues]
	tab           *core.Signal[string]
	pageHeight    float64
	pageFade      *core.AnimatedValue
	pageFadeStyle *core.AnimatedStyle

	appRulesOpen      *core.Signal[string]
	appRuleTriggers   map[string]*core.Ref
	windowSize        *core.Signal[core.Size]
	appModes          map[string]*core.Signal[sourceapp.Mode]
	shortcutTarget    *core.Signal[string]
	shortcutPreview   *core.Signal[string]
	shortcutRefs      map[string]*core.Ref
	shortcutDraft     shortcut.Recording
	shortcutSuspended bool

	backupBusy           *core.Signal[bool]
	backupPasswordOpen   *core.Signal[bool]
	backupPasswordValue  *core.Signal[string]
	backupPasswordAction func(string)

	dataDirBusy *core.Signal[bool]
	adminBusy   *core.Signal[bool]

	plugins *pluginPageState

	applyQueue      []settingsApplyRequest
	applyRunning    bool
	adminRestarting bool
}

type settingsApplyRequest struct {
	path     string
	value    any
	rollback func()
}

const (
	settingsApplyNoticeID   = "settings-notice-apply"
	settingsOpenDirNoticeID = "settings-notice-open-dir"
	settingsAboutNoticeID   = "settings-notice-about"
	settingsBackupNoticeID  = "settings-notice-backup"
	settingsDataDirNoticeID = "settings-notice-data-dir"
)

func newSettingsState(cx *core.Scope, model Model) *settingsState {
	if binder, ok := model.Settings.(settingsScopeBinder); ok && cx != nil {
		binder.SetSettingsScope(cx)
	}
	post := model.Post
	if post == nil && cx != nil {
		post = cx.Post
	}
	pageFade := core.NewAnimatedValue(cx, 1)
	state := &settingsState{
		model:               model.Settings,
		post:                post,
		readOnly:            model.ReadOnly || model.Settings == nil,
		scope:               cx,
		notices:             newNoticeCenter(cx),
		tab:                 core.NewSignal(cx, "general"),
		pageFade:            pageFade,
		pageFadeStyle:       &core.AnimatedStyle{Opacity: pageFade},
		appRulesOpen:        core.NewSignal(cx, ""),
		appRuleTriggers:     make(map[string]*core.Ref),
		windowSize:          core.NewSignal(cx, core.Size{}),
		backupBusy:          core.NewSignal(cx, false),
		backupPasswordOpen:  core.NewSignal(cx, false),
		backupPasswordValue: core.NewSignal(cx, ""),
		dataDirBusy:         core.NewSignal(cx, false),
		adminBusy:           core.NewSignal(cx, false),
		shortcutTarget:      core.NewSignal(cx, ""),
		shortcutPreview:     core.NewSignal(cx, ""),
		shortcutRefs:        map[string]*core.Ref{},
		plugins:             newPluginPageState(cx),
	}
	initial := presentation.SettingsValues{}
	if state.model != nil {
		initial = state.model.Load()
	}
	state.appModes = make(map[string]*core.Signal[sourceapp.Mode], len(initial.Apps))
	for _, app := range initial.Apps {
		state.appModes[app.ID] = core.NewSignal(cx, app.Mode)
	}
	state.values = core.NewSignalFunc(cx, initial, settingsValuesEqual)
	if model.BackupRequests != nil && post != nil {
		ctx := cx.Context()
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case path, open := <-model.BackupRequests:
					if !open {
						return
					}
					post(func() { state.openBackupRequest(path) })
				}
			}
		}()
	}
	if watcher, ok := state.model.(interface{ PluginChanges() <-chan struct{} }); ok && post != nil {
		if changes := watcher.PluginChanges(); changes != nil {
			ctx := cx.Context()
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case _, open := <-changes:
						if !open {
							return
						}
						post(func() { state.refresh() })
					}
				}
			}()
		}
	}
	return state
}

// settingsValuesEqual keeps an unchanged refresh from rebuilding the page,
// which would drop pointer hover and focus state.
func settingsValuesEqual(a, b presentation.SettingsValues) bool {
	return reflect.DeepEqual(a, b)
}

// reportPageHeight forwards the active page's measured height so the host
// window can follow the macOS settings window's per-page resize behavior.
func (s *settingsState) reportPageHeight(height core.Points) {
	h := float64(height)
	if h <= 0 || h == s.pageHeight || s.model == nil || s.scope == nil {
		return
	}
	s.pageHeight = h
	s.scope.Post(func() {
		if s.pageHeight == h {
			s.model.ResizeSettings(h)
		}
	})
}

// openBackupRequest shows the backup section and starts the import flow for a
// backup archive the system opened.
func (s *settingsState) openBackupRequest(path string) {
	if path == "" || s.readOnly || s.model == nil || s.backupBusy.Get() {
		return
	}
	s.tab.Set("data")
	s.notices.dismiss(settingsApplyNoticeID)
	s.notices.dismiss(settingsBackupNoticeID)
	s.inspectBackupPath(path)
}

func (s *settingsState) apply(path string, value any) {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	if selection, ok := value.(presentation.SettingsAppSelection); ok && path == presentation.SourceAppModePath {
		s.applySourceAppMode(selection)
		return
	}
	// Update locally first: an appearance change rebuilds the window scope, which
	// can drop a scope-bound completion post and leave the field showing the old value.
	s.values.Update(func(v presentation.SettingsValues) presentation.SettingsValues {
		return applySettingValue(v, path, value)
	})
	s.applyRemote(path, value, func() {
		s.replaceValues(s.model.Load())
	})
}

// applySourceAppMode updates one row's mode signal and applies it without
// touching the settings values signal, so the rest of the source-app list is
// not rebuilt.
func (s *settingsState) applySourceAppMode(selection presentation.SettingsAppSelection) {
	mode := s.appModeSignal(selection.ID, selection.Mode)
	previous := mode.Get()
	mode.Set(selection.Mode)
	s.applyRemote(presentation.SourceAppModePath, selection, func() {
		s.restoreSourceAppMode(selection.ID, previous)
	})
}

// applyRemote applies settings changes one at a time in the order they were
// made. Applying each change in its own goroutine let a later change reach the
// store before an earlier one, so a quick sequence of edits could leave the
// store holding a stale value that the UI had already moved past.
func (s *settingsState) applyRemote(path string, value any, rollback func()) {
	s.applyQueue = append(s.applyQueue, settingsApplyRequest{path: path, value: value, rollback: rollback})
	if s.applyRunning {
		return
	}
	s.applyRunning = true
	s.runApplyNext()
}

func (s *settingsState) runApplyNext() {
	request := s.applyQueue[0]
	s.applyQueue = s.applyQueue[1:]
	go func() {
		err := s.model.Apply(request.path, request.value)
		s.post(func() {
			_, _, pluginCommand := presentation.ParsePluginCommandPath(request.path)
			_, _, pluginAction := presentation.ParsePluginActionPath(request.path)
			if err != nil {
				slog.Error("apply desktop setting", "module", "desktopui.settings", "setting", request.path, "error", err)
				s.notices.notify(settingsApplyNoticeID, noticeFailure, i18n.T(pluginSettingsPrimaryKey(request.path)), err.Error())
				request.rollback()
				if request.path == "general.runAsAdmin" {
					s.adminRestarting = false
					s.adminBusy.Set(false)
				}
			} else {
				s.notices.dismiss(settingsApplyNoticeID)
				if pluginCommand || pluginAction {
					result := ""
					if provider, ok := s.model.(interface{ PluginCommandResult(string) string }); ok {
						result = provider.PluginCommandResult(request.path)
					}
					s.notices.notify(settingsApplyNoticeID, noticeSuccess, i18n.T(i18n.NoticePluginCommandDone), result)
				}
				switch request.path {
				case "general.autoStart":
					s.replaceValues(s.model.Load())
				case "general.runAsAdmin":
					if !s.adminRestarting {
						s.adminBusy.Set(false)
						s.replaceValues(s.model.Load())
					}
				}
				if pluginAction {
					s.refresh()
				} else if _, enabled := presentation.ParsePluginEnabledPath(request.path); enabled {
					s.refresh()
				}
			}
			s.finishApply()
		})
	}()
}

func (s *settingsState) finishApply() {
	if len(s.applyQueue) > 0 {
		s.runApplyNext()
		return
	}
	s.applyRunning = false
}

// appRuleTrigger is the pressable select field of appID's row, kept across
// rebuilds so the rule panel can find where its trigger is.
func (s *settingsState) appRuleTrigger(appID string) *core.Ref {
	trigger, ok := s.appRuleTriggers[appID]
	if !ok {
		trigger = new(core.Ref)
		s.appRuleTriggers[appID] = trigger
	}
	return trigger
}

// appModeSignal is the live rule mode shared by one app's row and apply path.
func (s *settingsState) appModeSignal(appID string, fallback sourceapp.Mode) *core.Signal[sourceapp.Mode] {
	if signal, ok := s.appModes[appID]; ok {
		return signal
	}
	signal := core.NewSignal(s.scope, fallback)
	s.appModes[appID] = signal
	return signal
}

// replaceValues reloads the settings values and resynchronizes every source
// app's rule signal with the reloaded modes.
func (s *settingsState) replaceValues(values presentation.SettingsValues) {
	seen := make(map[string]struct{}, len(values.Apps))
	for _, app := range values.Apps {
		seen[app.ID] = struct{}{}
		s.appModeSignal(app.ID, app.Mode).Set(app.Mode)
	}
	for id := range s.appModes {
		if _, ok := seen[id]; !ok {
			delete(s.appModes, id)
		}
	}
	s.values.Set(values)
	if id := s.plugins.detailID.Get(); id != "" {
		if _, ok := pluginInList(values.Plugins, id); !ok {
			s.plugins.closeDetail()
		}
	}
}

func (s *settingsState) restoreSourceAppMode(appID string, fallback sourceapp.Mode) {
	mode := fallback
	for _, app := range s.model.Load().Apps {
		if app.ID == appID {
			mode = app.Mode
			break
		}
	}
	if signal, ok := s.appModes[appID]; ok {
		signal.Set(mode)
	}
}

func applySettingValue(v presentation.SettingsValues, path string, value any) presentation.SettingsValues {
	switch path {
	case "general.autoStart":
		v.AutoStart = value == true
	case "general.runAsAdmin":
		v.RunAsAdmin = value == true
	case "general.trayIcon":
		v.TrayIcon = value == true
	case "appearance.theme":
		if s, ok := value.(string); ok {
			v.Theme = s
		}
	case "appearance.language":
		if s, ok := value.(string); ok {
			v.Language = s
		}
	case "content.copyThenHideWindow":
		v.CopyThenHideWindow = value == true
	case "content.updateOnReuse":
		v.UpdateOnReuse = value == true
	case "content.confirmDelete":
		v.ConfirmDelete = value == true
	case "content.autoFavorite":
		v.AutoFavorite = value == true
	case "content.showOriginalPreview":
		v.ShowOriginalPreview = value == true
	case "content.sort":
		if s, ok := value.(string); ok {
			v.Sort = s
		}
	case "capture.maxTextMb":
		if n, ok := settingUint(value); ok {
			v.MaxTextMB = n
		}
	case "capture.keepAllFormats":
		v.KeepAllFormats = value == true
	case "capture.maxImageMb":
		if n, ok := settingUint(value); ok {
			v.MaxImageMB = n
		}
	case "history.retention":
		if s, ok := value.(string); ok {
			v.Retention = s
		}
	case "history.maxCount":
		if n, ok := settingUint(value); ok {
			v.MaxCount = n
		}
	case "history.maxStorageMb":
		if n, ok := settingUint(value); ok {
			v.MaxStorageMB = n
		}
	case "content.autoPaste":
		if s, ok := value.(string); ok {
			v.AutoPaste = s
		}
	case "display.density":
		if s, ok := value.(string); ok {
			v.Density = s
		}
	case "window.position":
		if s, ok := value.(string); ok {
			v.WindowPosition = s
		}
	case "window.clearFiltersOnOpen":
		v.ClearFiltersOnOpen = value == true
	case "window.scrollToTopOnOpen":
		v.ScrollToTopOnOpen = value == true
	case presentation.WinVPath:
		if enabled, ok := value.(bool); ok {
			v.WinV = enabled
		}
	case "sensitive.handling":
		if s, ok := value.(string); ok {
			v.SecretHandling = s
		}
	}
	if target, ok := settings.ParseShortcutPath(path); ok {
		return applyShortcutSettingValue(v, target, value)
	}
	if event, command, ok := presentation.SoundCommand(path); ok {
		return applySoundSettingValue(v, event, command, value)
	}
	if id, ok := presentation.ParsePluginEnabledPath(path); ok {
		plugins := append([]presentation.SettingsPlugin(nil), v.Plugins...)
		for index := range plugins {
			if plugins[index].ID == id {
				plugins[index].Enabled = value == true
			}
		}
		v.Plugins = plugins
		return v
	}
	if id, key, ok := presentation.ParsePluginConfigPath(path); ok {
		plugins := append([]presentation.SettingsPlugin(nil), v.Plugins...)
		for index := range plugins {
			if plugins[index].ID != id {
				continue
			}
			config := append([]presentation.SettingsPluginField(nil), plugins[index].Config...)
			for field := range config {
				if config[field].Key == key {
					config[field].Value = value
				}
			}
			plugins[index].Config = config
		}
		v.Plugins = plugins
		return v
	}
	return v
}

func applyShortcutSettingValue(v presentation.SettingsValues, target settings.ShortcutTarget, value any) presentation.SettingsValues {
	base := settings.ShortcutPath(target.Scope, target.Action, false)
	items := append([]presentation.SettingsShortcut(nil), v.Shortcuts...)
	for index := range items {
		if items[index].Path != base {
			continue
		}
		if target.Enabled {
			if enabled, ok := value.(bool); ok {
				items[index].Enabled = enabled
			}
			continue
		}
		keys, ok := value.(string)
		if !ok {
			continue
		}
		if keys == "" {
			items[index].Keys = ""
			items[index].Enabled = false
			continue
		}
		scope := shortcut.ScopeGlobal
		if items[index].Window {
			scope = shortcut.ScopeWindow
		}
		if canonical, err := shortcut.Canonical(keys, scope); err == nil {
			keys = canonical
		}
		items[index].Keys = keys
	}
	v.Shortcuts = items
	return v
}

// refresh reloads settings in the background; the clipboard tab calls it when
// selected so newly opened applications appear in the source-app list.
func (s *settingsState) refresh() {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	go func() {
		values := s.model.Load()
		s.post(func() { s.replaceValues(values) })
	}()
}

func (s *settingsState) openDataDir() {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	go func() {
		err := s.model.OpenDataDir()
		s.post(func() {
			if err != nil {
				slog.Error("open desktop data folder", "module", "desktopui.settings", "error", err)
				s.notices.notify(settingsOpenDirNoticeID, noticeFailure, i18n.T(i18n.OpenDataDirFailed), err.Error())
				return
			}
			s.notices.dismiss(settingsOpenDirNoticeID)
		})
	}()
}

// runAboutAction executes an About page action off the UI goroutine and shows
// either its success notice or the returned error in the settings footer.
func (s *settingsState) runAboutAction(action string, run func() error, success string) {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	s.notices.dismiss(settingsAboutNoticeID)
	go func() {
		err := run()
		s.post(func() {
			if err != nil {
				slog.Error("run about action", "module", "desktopui.settings", "action", action, "error", err)
				s.notices.notify(settingsAboutNoticeID, noticeFailure, i18n.T(i18n.NoticeSettingsFailed), err.Error())
				return
			}
			if success != "" {
				s.notices.success(settingsAboutNoticeID, success)
			}
		})
	}()
}

// settingsScopeBinder lets a host resize the settings window through the
// scope that owns the window's view tree.
type settingsScopeBinder interface {
	SetSettingsScope(*core.Scope)
}

// SettingsWindow returns the view of the settings window. It mirrors the
// macOS settings window: a fixed-width page with a top tab bar and grouped
// cards, rendered with NSGo components.
func SettingsWindow(model Model) func(*core.Scope) core.Node {
	var state *settingsState
	return func(cx *core.Scope) core.Node {
		i18n.Watch(cx)
		ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactOff, System: ui.SystemAuto})
		base.SetScrollbarTheme(cx, ui.ScrollbarTheme(cx))
		if state == nil {
			state = newSettingsState(cx, model)
		}
		wasActive := cx.Env().Lifecycle() == core.LifecycleActive
		cx.Effect(func() {
			// The settings window stays mounted while hidden; refresh when it
			// becomes active again so reopened values and running apps are current.
			isActive := cx.Env().Lifecycle() == core.LifecycleActive
			if isActive && !wasActive {
				state.refresh()
			}
			wasActive = isActive
		})
		cx.Effect(func() {
			i18n.Watch(cx)
			cx.SetTitle(i18n.T(i18n.SettingsWindowTitle))
		})
		cx.Effect(func() {
			if cx.Env().Lifecycle() == core.LifecycleActive {
				return
			}
			state.cancelActiveShortcut()
		})
		shownTab := state.tab.GetUntracked()
		cx.Effect(func() {
			tab := state.tab.Get()
			if tab == shownTab {
				return
			}
			shownTab = tab
			startSettingsPageFade(cx, state)
		})
		body := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			values := state.values.Get()
			dark := cx.Env().Dark()
			output := ui.ColorsOf(cx)
			disabled := func() bool { return state.readOnly }
			apply := func(path string, value any) { state.apply(path, value) }
			var children []core.Node
			if state.readOnly {
				children = append(children, readOnlyBanner(output))
			}
			switch state.tab.Get() {
			case "general":
				children = append(children, generalSettings(cx, state, values, output, dark, disabled, apply)...)
			case "appearance":
				children = append(children, appearanceSettings(cx, values, output, disabled, apply)...)
			case "clipboard":
				children = append(children, clipboardSettings(cx, state, values, output, dark, disabled, apply)...)
			case "interaction":
				children = append(children, interactionSettings(cx, values, output, disabled, apply)...)
				children = append(children, interactionSoundSettings(cx, state, values, output, disabled, apply)...)
			case "shortcuts":
				children = append(children, shortcutSettings(cx, state, values, output, dark, disabled)...)
			case "data":
				children = append(children, dataSettings(cx, state, values, output, disabled, apply)...)
			case "plugins":
				children = append(children, pluginsSettings(cx, state, output, dark, disabled)...)
			case "about":
				children = append(children, aboutSettings(cx, state, model, output, dark, disabled))
			}
			return core.View{
				TestID:   "settings-page",
				Style:    core.Style{Width: core.Pct(100), MaxWidth: core.Pt(480), Gap: 24, Padding: core.Edges{Left: 28, Right: 28, Top: 20, Bottom: 28}, AlignSelf: core.AlignCenter, Animated: state.pageFadeStyle},
				OnLayout: func(bounds core.Bounds) { state.reportPageHeight(bounds.Size.Height) },
				Children: children,
			}
		})
		return core.View{
			Style: core.Style{
				Width:     core.Pct(100),
				Height:    core.Pct(100),
				Direction: core.Column,
				MinWidth:  core.Pt(480),
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: ui.ColorsOf(cx).Background()}
			},
			OnLayout:    func(bounds core.Bounds) { state.windowSize.Set(bounds.Size) },
			OnMouseDown: func(event core.MouseButtonEvent) { state.dismissShortcutOutside(event.PagePosition) },
			Children: []core.Node{
				settingsTabBar(cx, state.tab, func(id string) {
					state.cancelActiveShortcut()
					state.appRulesOpen.Set("")
					if id != "about" {
						state.notices.dismiss(settingsAboutNoticeID)
					}
					if id == "clipboard" || id == "plugins" {
						state.refresh()
					}
				}),
				ui.ScrollView{
					Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
					OnScroll: func(core.ScrollEvent) { state.appRulesOpen.Set("") },
					Children: []core.Node{body},
				},
				sourceAppRulesOverlay(cx, state, ui.ColorsOf(cx), func() bool { return state.readOnly }),
				state.notices.toasts(ui.ToastBottom, 20, "settings-notices"),
				backupPasswordDialog(state),
			},
		}
	}
}

func readOnlyBanner(output ui.Colors) core.Node {
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Symmetric(10, 12), CornerRadius: 10, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: output.Raised(), BorderColor: output.Border()}
		},
		Children: []core.Node{
			kubai.Icon{Symbol: kubai.Lock(), Size: 16, Color: output.Muted()},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
				ui.Text(i18n.T(i18n.ShellReadOnlyNote), 12, ui.Regular, output.Muted),
			}},
		},
	}
}
