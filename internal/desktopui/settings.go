package desktopui

import (
	"log/slog"
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type settingsState struct {
	model      SettingsModel
	post       func(func())
	readOnly   bool
	scope      *core.Scope
	values     *core.Signal[presentation.SettingsValues]
	tab        *core.Signal[string]
	failure    *core.Signal[string]
	pageHeight float64

	appRulesOpen      *core.Signal[string]
	aboutNotice       *core.Signal[string]
	shortcutTarget    *core.Signal[string]
	shortcutPreview   *core.Signal[string]
	shortcutRefs      map[string]*core.Ref
	shortcutDraft     shortcut.Recording
	shortcutSuspended bool

	backupBusy           *core.Signal[bool]
	backupNotice         *core.Signal[backupNotice]
	backupPasswordOpen   *core.Signal[bool]
	backupPasswordValue  *core.Signal[string]
	backupPasswordAction func(string)

	dataDirBusy   *core.Signal[bool]
	dataDirNotice *core.Signal[backupNotice]
}

func newSettingsState(cx *core.Scope, model Model) *settingsState {
	if binder, ok := model.Settings.(settingsScopeBinder); ok && cx != nil {
		binder.SetSettingsScope(cx)
	}
	post := model.Post
	if post == nil && cx != nil {
		post = cx.Post
	}
	state := &settingsState{
		model:               model.Settings,
		post:                post,
		readOnly:            model.ReadOnly || model.Settings == nil,
		scope:               cx,
		tab:                 core.NewSignal(cx, "general"),
		failure:             core.NewSignal(cx, ""),
		appRulesOpen:        core.NewSignal(cx, ""),
		aboutNotice:         core.NewSignal(cx, ""),
		backupBusy:          core.NewSignal(cx, false),
		backupNotice:        core.NewSignal(cx, backupNotice{}),
		backupPasswordOpen:  core.NewSignal(cx, false),
		backupPasswordValue: core.NewSignal(cx, ""),
		dataDirBusy:         core.NewSignal(cx, false),
		dataDirNotice:       core.NewSignal(cx, backupNotice{}),
		shortcutTarget:      core.NewSignal(cx, ""),
		shortcutPreview:     core.NewSignal(cx, ""),
		shortcutRefs: map[string]*core.Ref{
			"shortcuts.openClipboard":  new(core.Ref),
			"shortcuts.openPreference": new(core.Ref),
		},
	}
	initial := presentation.SettingsValues{}
	if state.model != nil {
		initial = state.model.Load()
	}
	state.values = core.NewSignalFunc(cx, initial, nil)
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
	return state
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
	s.failure.Set("")
	s.backupNotice.Set(backupNotice{})
	s.inspectBackupPath(path)
}

func (s *settingsState) apply(path string, value any) {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	// Update locally first: an appearance change rebuilds the window scope, which
	// can drop a scope-bound completion post and leave the field showing the old value.
	s.values.Update(func(v presentation.SettingsValues) presentation.SettingsValues {
		return applySettingValue(v, path, value)
	})
	go func() {
		err := s.model.Apply(path, value)
		s.post(func() {
			if err != nil {
				slog.Error("apply desktop setting", "module", "desktopui.settings", "setting", path, "error", err)
				message := i18n.T(i18n.NoticeSettingsFailed)
				_, _, isSound := presentation.SoundCommand(path)
				isShortcut := path == shortcutOpenClipboardPath || path == shortcutOpenPreferencePath
				if (isSound || isShortcut) && err.Error() != "" {
					message = err.Error()
				}
				s.failure.Set(message)
				s.values.Set(s.model.Load())
				return
			}
			s.failure.Set("")
		})
	}()
}

func applySettingValue(v presentation.SettingsValues, path string, value any) presentation.SettingsValues {
	switch path {
	case "general.autoStart":
		v.AutoStart = value == true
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
	case "sensitive.handling":
		if s, ok := value.(string); ok {
			v.SecretHandling = s
		}
	case "shortcuts.openClipboard":
		if s, ok := value.(string); ok {
			v.OpenClipboardShortcut = s
		}
	case "shortcuts.openPreference":
		if s, ok := value.(string); ok {
			v.OpenPreferenceShortcut = s
		}
	case presentation.SourceAppModePath:
		if selection, ok := value.(presentation.SettingsAppSelection); ok {
			for i := range v.Apps {
				if v.Apps[i].ID == selection.ID {
					v.Apps[i].Mode = selection.Mode
					break
				}
			}
		}
	}
	if event, command, ok := presentation.SoundCommand(path); ok {
		return applySoundSettingValue(v, event, command, value)
	}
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
		s.post(func() { s.values.Set(values) })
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
				s.failure.Set(i18n.T(i18n.OpenDataDirFailed))
				return
			}
			s.failure.Set("")
		})
	}()
}

// runAboutAction executes an About page action off the UI goroutine and shows
// either its success notice or the returned error in the settings footer.
func (s *settingsState) runAboutAction(action string, run func() error, success string) {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	s.aboutNotice.Set("")
	go func() {
		err := run()
		s.post(func() {
			if err != nil {
				slog.Error("run about action", "module", "desktopui.settings", "action", action, "error", err)
				message := err.Error()
				if message == "" {
					message = i18n.T(i18n.NoticeSettingsFailed)
				}
				s.failure.Set(message)
				return
			}
			s.failure.Set("")
			s.aboutNotice.Set(success)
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
		cx.Effect(func() {
			i18n.Watch(cx)
			cx.SetTitle(i18n.T(i18n.SettingsWindowTitle))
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
				children = append(children, appearanceSettings(values, output, dark, disabled, apply)...)
			case "clipboard":
				children = append(children, clipboardSettings(cx, state, values, output, dark, disabled, apply)...)
			case "interaction":
				children = append(children, interactionSettings(cx, state, values, output, dark, disabled, apply)...)
				children = append(children, interactionSoundSettings(cx, state, values, dark, disabled, apply)...)
			case "data":
				children = append(children, dataSettings(cx, state, values, output, dark, disabled, apply)...)
			case "about":
				children = append(children, aboutSettings(state, model, output, dark, disabled))
			}
			return core.View{
				Style:    core.Style{Width: core.Pct(100), MaxWidth: core.Pt(480), Gap: 24, Padding: core.Edges{Left: 28, Right: 28, Top: 20, Bottom: 28}, AlignSelf: core.AlignCenter},
				OnLayout: func(bounds core.Bounds) { state.reportPageHeight(bounds.Size.Height) },
				Children: children,
			}
		})
		footer := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			output := ui.ColorsOf(cx)
			if state.failure.Get() == "" {
				return core.View{}
			}
			return core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(10, 28),
					Borders: core.Edges{Top: 1}, BorderColor: output.Border()},
				Children: []core.Node{
					kubai.Icon{Symbol: kubai.TriangleAlert(), Size: 16, Color: output.Danger()},
					ui.Text(state.failure.Get(), 12, ui.Regular, output.Danger),
				},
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
			Children: []core.Node{
				settingsTabBar(cx, state.tab, func(id string) {
					if id != "about" {
						state.aboutNotice.Set("")
					}
					if id == "clipboard" {
						state.refresh()
					}
				}),
				ui.ScrollView{
					Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
					Children: []core.Node{body},
				},
				footer,
				backupPasswordDialog(state, ui.ColorsOf(cx)),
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

func settingsTabBar(cx *core.Scope, selected *core.Signal[string], onSelect func(string)) core.Node {
	colors := ui.ColorsOf(cx)
	dark := cx.Env().Dark()
	tabs := settingsTabs()
	buttons := make([]core.Node, 0, len(tabs))
	for _, tab := range tabs {
		tab := tab
		title := func() string {
			i18n.Watch(cx)
			return i18n.T(tab.title)
		}
		buttons = append(buttons, core.View{
			TestID: "settings-tab-" + settingsTabID(tab),
			StyleFunc: func() core.Style {
				return settingsTabButtonStyle(selected.Get() == tab.id, colors, dark)
			},
			Role:      core.RoleTab,
			LabelFunc: title,
			OnPress: func(core.PressEvent) {
				selected.Set(tab.id)
				if onSelect != nil {
					onSelect(tab.id)
				}
			},
			Children: []core.Node{
				settingsTabIcon(tab, selected, colors),
				core.Text{
					ContentFunc: title,
					StyleFunc: func() core.Style {
						return settingsTabTextStyle(selected.Get() == tab.id, colors)
					},
				},
			},
		})
	}
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			Height:         core.Pt(80),
			Padding:        core.Symmetric(6, 4),
			Gap:            2,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Borders:        core.Edges{Bottom: 1},
			BorderColor:    colors.Line(),
			FlexShrink:     core.NoShrink,
		},
		Children: buttons,
	}
}

func settingsTabButtonStyle(active bool, colors ui.Colors, dark bool) core.Style {
	return core.Style{
		Direction:      core.Column,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Width:          core.Pt(64),
		Height:         core.Pt(64),
		Gap:            2,
		CornerRadius:   13,
		Background:     settingsTabBackground(active, colors, dark),
	}
}

func settingsTabTextStyle(active bool, colors ui.Colors) core.Style {
	return core.Style{
		FontSize:   11,
		FontWeight: core.FontWeightMedium,
		Color:      settingsTabColor(active, colors),
	}
}

func settingsTabIcon(tab settingsTab, selected *core.Signal[string], colors ui.Colors) core.Node {
	active := func() bool { return selected.Get() == tab.id }
	return core.View{
		Style: core.Style{Position: core.Relative, Width: core.Pt(32), Height: core.Pt(32)},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					style := settingsTabIconLayerStyle()
					if active() {
						style.Opacity = core.Alpha(0)
					} else {
						style.Opacity = core.Alpha(1)
					}
					return style
				},
				Children: []core.Node{
					kubai.Icon{Symbol: tab.icon(), Size: 22, Color: settingsTabIconColor(false, colors), Hovered: active},
				},
			},
			core.Show{
				When: active,
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: settingsTabIconLayerStyle(),
						Children: []core.Node{
							kubai.Icon{Symbol: tab.icon(), Size: 22, Color: settingsTabIconColor(true, colors), Hovered: func() bool { return true }},
						},
					}
				},
			},
		},
	}
}

func settingsTabIconLayerStyle() core.Style {
	return core.Style{
		Position:       core.Absolute,
		Top:            core.Pt(0),
		Left:           core.Pt(0),
		Width:          core.Pt(32),
		Height:         core.Pt(32),
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
	}
}

func settingsTabBackground(active bool, colors ui.Colors, dark bool) core.Color {
	if !active {
		return 0
	}
	alpha := float32(0.13)
	if dark {
		alpha = 0.20
	}
	return ui.Alpha(colors.Accent(), alpha)
}

func settingsTabIconColor(active bool, colors ui.Colors) core.Color {
	return settingsTabColor(active, colors)
}

func settingsTabColor(active bool, colors ui.Colors) core.Color {
	if active {
		return colors.Accent()
	}
	return colors.Muted()
}

type applyFunc func(path string, value any)

func settingsLeading(icon func() *kubai.Symbol, tint func(bool) core.Color, dark bool) core.Node {
	if icon == nil {
		return nil
	}
	return trimmedTile(icon, tint, dark, 24)
}

func boolRow(icon func() *kubai.Symbol, tint func(bool) core.Color, dark bool, title, detail, path string, value func() bool, disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Leading:      settingsLeading(icon, tint, dark),
		LeadingWidth: 24,
		Title:        title,
		Detail:       detail,
		Disabled:     disabled,
		Control: ui.Switch{
			Checked:  value,
			Disabled: disabled,
			OnChange: func(on bool) { apply(path, on) },
		},
	}
}

func selectRow[T comparable](icon func() *kubai.Symbol, tint func(bool) core.Color, dark bool, title, detail, path string, value func() T, options []ui.Option[T], disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Leading:      settingsLeading(icon, tint, dark),
		LeadingWidth: 24,
		Title:        title,
		Detail:       detail,
		Disabled:     disabled,
		Control: ui.Select[T]{
			Value:    value,
			Options:  options,
			Disabled: disabled,
			OnChange: func(v T) { apply(path, v) },
			Style:    core.Style{Width: core.Pt(160)},
			TestID:   "settings-" + strings.ReplaceAll(path, ".", "-"),
		},
	}
}

func generalSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsStartup),
			Children: []core.Node{
				boolRow(kubai.Rocket, blueTint, dark, i18n.T(i18n.SettingsAutoStart), "", "general.autoStart", func() bool { return values.AutoStart }, disabled, apply),
			},
		},
		ui.FormSection{
			Title: i18n.T(i18n.SettingsMenuBarGroup),
			Children: []core.Node{
				boolRow(kubai.AppWindow, tealTint, dark, i18n.T(i18n.ShellShowTrayIcon), "", "general.trayIcon", func() bool { return values.TrayIcon }, disabled, apply),
			},
		},
		shortcutSettings(cx, state, values, output, dark, disabled),
	}
}

func appearanceSettings(values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsAppearanceGroup),
			Children: []core.Node{
				selectRow(kubai.Palette, pinkTint, dark, i18n.T(i18n.SettingsTheme), "", "appearance.theme",
					func() string { return values.Theme },
					[]ui.Option[string]{
						{Value: string(settings.ThemeAuto), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeAuto) }},
						{Value: string(settings.ThemeLight), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeLight) }},
						{Value: string(settings.ThemeDark), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeDark) }},
					}, disabled, apply),
				selectRow(kubai.Languages, greenTint, dark, i18n.T(i18n.SettingsLanguage), "", "appearance.language",
					func() string { return values.Language },
					[]ui.Option[string]{
						{Value: string(settings.LanguageAuto), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageAuto) }},
						{Value: string(settings.LanguageZhCN), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageZh) }},
						{Value: string(settings.LanguageEnUS), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageEn) }},
					}, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsDisplayDensity),
			Footer: i18n.T(i18n.SettingsDensityHint),
			Children: []core.Node{
				selectRow(kubai.Rows, blueTint, dark, i18n.T(i18n.SettingsDensityLevel), "", "display.density",
					func() string { return values.Density },
					[]ui.Option[string]{
						{Value: "compact", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityCompact) }},
						{Value: "standard", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityStandard) }},
						{Value: "comfortable", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityComfortable) }},
					}, disabled, apply),
			},
		},
	}
}

func clipboardSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	children := []core.Node{
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsCaptureLimits),
			Footer: i18n.T(i18n.SettingsCaptureHint),
			Children: []core.Node{
				selectRow(kubai.FileText, blueTint, dark, i18n.T(i18n.SettingsMaxText), "", "capture.maxTextMb",
					func() string { return mbValue(values.MaxTextMB) },
					[]ui.Option[string]{
						{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
						{Value: "1", LabelFunc: mbLabel(1)},
						{Value: "2", LabelFunc: mbLabel(2)},
						{Value: "4", LabelFunc: mbLabel(4)},
						{Value: "8", LabelFunc: mbLabel(8)},
						{Value: "16", LabelFunc: mbLabel(16)},
						{Value: "32", LabelFunc: mbLabel(32)},
					}, disabled, apply),
				selectRow(kubai.Image, purpleTint, dark, i18n.T(i18n.SettingsMaxImage), "", "capture.maxImageMb",
					func() string { return mbValue(values.MaxImageMB) },
					[]ui.Option[string]{
						{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
						{Value: "10", LabelFunc: mbLabel(10)},
						{Value: "25", LabelFunc: mbLabel(25)},
						{Value: "50", LabelFunc: mbLabel(50)},
						{Value: "100", LabelFunc: mbLabel(100)},
						{Value: "200", LabelFunc: mbLabel(200)},
					}, disabled, apply),
			},
		},
		ui.FormSection{
			Title: i18n.T(i18n.SettingsHistoryTitle),
			Children: []core.Node{
				selectRow(kubai.Sort, blueTint, dark, i18n.T(i18n.SettingsSort), "", "content.sort",
					func() string { return values.Sort },
					[]ui.Option[string]{
						{Value: "updatedAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortRecent) }},
						{Value: "createdAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortCreated) }},
						{Value: "useCountDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortUseCount) }},
					}, disabled, apply),
				selectRow(kubai.History, orangeTint, dark, i18n.T(i18n.SettingsRetention), "", "history.retention",
					func() string { return values.Retention },
					[]ui.Option[string]{
						{Value: "forever", LabelFunc: func() string { return i18n.T(i18n.SettingsRetentionForever) }},
						{Value: "1d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Day) }},
						{Value: "7d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention7Days) }},
						{Value: "1mo", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Month) }},
						{Value: "3mo", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention3Months) }},
						{Value: "365d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Year) }},
					}, disabled, apply),
				selectRow(kubai.List, tealTint, dark, i18n.T(i18n.SettingsMaxCount), "", "history.maxCount",
					func() string { return mbValue(values.MaxCount) },
					[]ui.Option[string]{
						{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
						{Value: "500", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount500) }},
						{Value: "1000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount1000) }},
						{Value: "2000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount2000) }},
						{Value: "5000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount5000) }},
						{Value: "10000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount10000) }},
					}, disabled, apply),
				selectRow(kubai.HardDrive, orangeTint, dark, i18n.T(i18n.SettingsMaxStorage), "", "history.maxStorageMb",
					func() string { return mbValue(values.MaxStorageMB) },
					[]ui.Option[string]{
						{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
						{Value: "1024", LabelFunc: gbLabel(1)},
						{Value: "2048", LabelFunc: gbLabel(2)},
						{Value: "4096", LabelFunc: gbLabel(4)},
						{Value: "8192", LabelFunc: gbLabel(8)},
						{Value: "16384", LabelFunc: gbLabel(16)},
					}, disabled, apply),
			},
		},
	}
	if len(values.Apps) > 0 {
		children = append(children, sourceAppsSection(cx, state, values, output, dark, disabled))
	}
	return children
}

func settingUint(value any) (uint32, bool) {
	text, ok := value.(string)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(text, 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(n), true
}

func mbValue(mb uint32) string {
	return strconv.FormatUint(uint64(mb), 10)
}

func mbLabel(mb uint32) func() string {
	label := strconv.FormatUint(uint64(mb), 10) + " MB"
	return func() string { return label }
}

func gbLabel(gb uint32) func() string {
	label := strconv.FormatUint(uint64(gb), 10) + " GB"
	return func() string { return label }
}

func interactionSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsWindowOpen),
			Footer: i18n.T(i18n.SettingsWindowHint),
			Children: []core.Node{
				selectRow(kubai.MapPin, orangeTint, dark, i18n.T(i18n.SettingsPosition), "", "window.position",
					func() string { return values.WindowPosition },
					[]ui.Option[string]{
						{Value: string(settings.PositionFollowCursor), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionFollow) }},
						{Value: string(settings.PositionCenter), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionCenter) }},
						{Value: string(settings.PositionRemember), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionKeep) }},
					}, disabled, apply),
				boolRow(kubai.FilterOff, tealTint, dark, i18n.T(i18n.SettingsClearFilters), "", "window.clearFiltersOnOpen", func() bool { return values.ClearFiltersOnOpen }, disabled, apply),
				boolRow(kubai.ArrowUp, purpleTint, dark, i18n.T(i18n.SettingsScrollTop), "", "window.scrollToTopOnOpen", func() bool { return values.ScrollToTopOnOpen }, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsInteractionContent),
			Footer: i18n.T(i18n.SettingsInteractionIntroWindows),
			Children: []core.Node{
				selectRow(kubai.MousePointerClick, blueTint, dark, i18n.T(i18n.SettingsClickAction), "", "content.autoPaste",
					func() string { return values.AutoPaste },
					[]ui.Option[string]{
						{Value: "disabled", LabelFunc: func() string { return i18n.T(i18n.SettingsDisabled) }},
						{Value: "singleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickPaste) }},
						{Value: "doubleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickPaste) }},
						{Value: "singleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickCopy) }},
						{Value: "doubleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickCopy) }},
					}, disabled, apply),
				boolRow(kubai.ClipboardCheck, purpleTint, dark, i18n.T(i18n.SettingsCopyThenHide), "", "content.copyThenHideWindow", func() bool { return values.CopyThenHideWindow }, disabled, apply),
				boolRow(kubai.Star, starTint, dark, i18n.T(i18n.SettingsAutoFavorite), "", "content.autoFavorite", func() bool { return values.AutoFavorite }, disabled, apply),
				boolRow(kubai.Eye, orangeTint, dark, i18n.T(i18n.SettingsShowOriginal), "", "content.showOriginalPreview", func() bool { return values.ShowOriginalPreview }, disabled, apply),
			},
		},
	}
}

func interactionSoundSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsSounds),
			Footer: i18n.T(i18n.SettingsSoundsHint),
			Children: []core.Node{
				soundRow(cx, state, "copy", kubai.Music, purpleTint, dark, values.CopySound, disabled, apply),
				soundRow(cx, state, "paste", kubai.Speaker, tealTint, dark, values.PasteSound, disabled, apply),
			},
		},
	}
}

func dataSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	dir := values.DataDir
	if dir == "" {
		dir = "—"
	}
	busy := func() bool {
		return disabled() || state.backupBusy.Get() || state.dataDirBusy.Get()
	}
	restoreDisabled := func() bool {
		return busy() || !state.values.Get().CanRestoreDataDir
	}
	return []core.Node{
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsHistorySensitive),
			Footer: i18n.T(i18n.SettingsHistoryHint),
			Children: []core.Node{
				selectRow(kubai.ShieldCheck, greenTint, dark, i18n.T(i18n.SettingsSecretHandling), "", "sensitive.handling",
					func() string { return values.SecretHandling },
					[]ui.Option[string]{
						{Value: "mask", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretMask) }},
						{Value: "skip", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretSkip) }},
						{Value: "show", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretShow) }},
					}, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsDeletionBehavior),
			Footer: i18n.T(i18n.SettingsDeletionIntro),
			Children: []core.Node{
				boolRow(kubai.TriangleAlert, orangeTint, dark, i18n.T(i18n.SettingsDeleteConfirm), "", "content.confirmDelete", func() bool { return values.ConfirmDelete }, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsStorage),
			Footer: i18n.T(i18n.SettingsDataDirHint),
			Children: []core.Node{
				ui.FormRow{
					Leading:      settingsLeading(kubai.FolderOpen, amberTint, dark),
					LeadingWidth: 24,
					Title:        i18n.T(i18n.SettingsDataDir),
					Detail:       dir,
				},
				core.View{
					Style: core.Style{
						Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
						Gap: 8, Padding: core.Symmetric(10, 12),
					},
					Children: []core.Node{
						pillButton(cx, pillButtonSpec{
							icon:     kubaiPillIcon(kubai.FolderOpen),
							text:     func() string { return i18n.T(i18n.SettingsOpen) },
							testID:   "settings-open-data-dir",
							variant:  pillBordered,
							disabled: busy,
							onPress:  state.openDataDir,
						}),
						pillButton(cx, pillButtonSpec{
							icon:     kubaiPillIcon(kubai.FolderSync),
							text:     func() string { return i18n.T(i18n.SettingsChange) },
							testID:   "settings-change-data-dir",
							variant:  pillBordered,
							disabled: busy,
							onPress:  state.chooseDataDir,
						}),
						pillButton(cx, pillButtonSpec{
							icon:     kubaiPillIcon(kubai.FolderClock),
							text:     func() string { return i18n.T(i18n.SettingsRestoreDefault) },
							testID:   "settings-restore-data-dir",
							variant:  pillDanger,
							disabled: restoreDisabled,
							onPress:  state.confirmRestoreDefaultDataDir,
						}),
					},
				},
			},
		},
		dataDirNoticeCard(state, output, dark),
		backupSettingsSection(state, output, dark, disabled),
		backupNoticeCard(state, output, dark),
	}
}
