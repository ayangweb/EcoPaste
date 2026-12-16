package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type settingsState struct {
	model    SettingsModel
	readOnly bool
	values   *core.Signal[presentation.SettingsValues]
	tab      *core.Signal[string]
	failure  *core.Signal[string]
}

func newSettingsState(cx *core.Scope, model Model) *settingsState {
	state := &settingsState{
		model:    model.Settings,
		readOnly: model.ReadOnly || model.Settings == nil,
		tab:      core.NewSignal(cx, "general"),
		failure:  core.NewSignal(cx, ""),
	}
	initial := presentation.SettingsValues{}
	if state.model != nil {
		initial = state.model.Load()
	}
	state.values = core.NewSignalFunc(cx, initial, nil)
	return state
}

func (s *settingsState) apply(cx *core.Scope, path string, value any) {
	if s.readOnly || s.model == nil {
		return
	}
	ctx := cx.Context()
	go func() {
		err := s.model.Apply(path, value)
		cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("apply desktop setting", "module", "desktopui.settings", "setting", path, "error", err)
				s.failure.Set(i18n.T(i18n.NoticeSettingsFailed))
			} else {
				s.failure.Set("")
			}
			s.values.Set(s.model.Load())
		})
	}()
}

func (s *settingsState) openDataDir(cx *core.Scope) {
	if s.readOnly || s.model == nil {
		return
	}
	ctx := cx.Context()
	go func() {
		err := s.model.OpenDataDir()
		cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("open desktop data folder", "module", "desktopui.settings", "error", err)
				s.failure.Set(i18n.T(i18n.OpenDataDirFailed))
				return
			}
			s.failure.Set("")
		})
	}()
}

func newSettingsPage(cx *core.Scope, model Model) func(*core.Scope) core.Node {
	state := newSettingsState(cx, model)
	return func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		tabs := ui.Tabs[string]{
			Value: func() string { return state.tab.Get() },
			Options: []ui.Option[string]{
				{Value: "general", LabelFunc: func() string { return i18n.T(i18n.SettingsTabGeneral) }, TestID: "settings-tab-general"},
				{Value: "appearance", LabelFunc: func() string { return i18n.T(i18n.SettingsTabAppearance) }, TestID: "settings-tab-appearance"},
				{Value: "clipboard", LabelFunc: func() string { return i18n.T(i18n.SettingsTabClipboard) }, TestID: "settings-tab-clipboard"},
				{Value: "interaction", LabelFunc: func() string { return i18n.T(i18n.SettingsTabInteraction) }, TestID: "settings-tab-interaction"},
				{Value: "data", LabelFunc: func() string { return i18n.T(i18n.SettingsTabData) }, TestID: "settings-tab-data"},
				{Value: "about", LabelFunc: func() string { return i18n.T(i18n.SettingsTabAbout) }, TestID: "settings-tab-about"},
			},
			OnChange: func(value string) { state.tab.Set(value) },
		}
		body := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			values := state.values.Get()
			output := ui.ColorsOf(cx)
			disabled := func() bool { return state.readOnly }
			apply := func(path string, value any) { state.apply(cx, path, value) }
			var children []core.Node
			if state.readOnly {
				children = append(children, ui.Text(i18n.T(i18n.ShellReadOnlyNote), 12, ui.Regular, output.Muted))
			}
			switch state.tab.Get() {
			case "general":
				children = append(children, generalSettings(values, output, disabled, apply)...)
			case "appearance":
				children = append(children, appearanceSettings(values, output, disabled, apply)...)
			case "clipboard":
				children = append(children, clipboardSettings(values, output, disabled, apply)...)
			case "interaction":
				children = append(children, interactionSettings(values, output, disabled, apply)...)
			case "data":
				children = append(children, dataSettings(values, output, disabled, func() { state.openDataDir(cx) })...)
			case "about":
				children = append(children, aboutSettings(model, output)...)
			}
			return core.View{Style: core.Style{Gap: 12, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: children}
		})
		footer := core.Dynamic(func(cx *core.Scope) core.Node {
			i18n.Watch(cx)
			output := ui.ColorsOf(cx)
			if state.failure.Get() != "" {
				return ui.Text(state.failure.Get(), 12, ui.Regular, output.Danger)
			}
			if state.readOnly {
				return ui.Text(i18n.T(i18n.ShellPlaceholder), 12, ui.Regular, output.Muted)
			}
			return core.View{}
		})
		return core.View{
			Style: core.Style{FlexGrow: 1, Height: core.Pct(100), Padding: core.All(16), Gap: 12, MinWidth: core.Pt(0)},
			Children: []core.Node{
				ui.Textf(func() string { return i18n.T(i18n.SettingsWindowTitle) }, 18, ui.Bold, colors.Text),
				tabs,
				ui.ScrollView{Style: core.Style{FlexGrow: 1}, Children: []core.Node{body}},
				footer,
			},
		}
	}
}

type applyFunc func(path string, value any)

func boolRow(title, detail, path string, value func() bool, disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Title:    title,
		Detail:   detail,
		Disabled: disabled,
		Control: ui.Switch{
			Checked:  value,
			Disabled: disabled,
			OnChange: func(on bool) { apply(path, on) },
		},
	}
}

func selectRow[T comparable](title, detail, path string, value func() T, options []ui.Option[T], disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Title:    title,
		Detail:   detail,
		Disabled: disabled,
		Control: ui.Select[T]{
			Value:    value,
			Options:  options,
			Disabled: disabled,
			OnChange: func(v T) { apply(path, v) },
			Style:    core.Style{Width: core.Pt(160)},
		},
	}
}

func generalSettings(values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsStartup),
			Children: []core.Node{
				boolRow(i18n.T(i18n.SettingsAutoStart), "", "general.autoStart", func() bool { return values.AutoStart }, disabled, apply),
				boolRow(i18n.T(i18n.ShellShowTrayIcon), "", "general.trayIcon", func() bool { return values.TrayIcon }, disabled, apply),
				boolRow(i18n.T(i18n.SettingsCopyThenHide), "", "content.copyThenHideWindow", func() bool { return values.CopyThenHideWindow }, disabled, apply),
			},
		},
		ui.FormSection{
			Title: i18n.T(i18n.SettingsAppearanceGroup),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsTheme), "", "appearance.theme",
					func() string { return values.Theme },
					[]ui.Option[string]{
						{Value: "system", LabelFunc: func() string { return i18n.T(i18n.SettingsThemeAuto) }},
						{Value: "light", LabelFunc: func() string { return i18n.T(i18n.SettingsThemeLight) }},
						{Value: "dark", LabelFunc: func() string { return i18n.T(i18n.SettingsThemeDark) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsLanguage), "", "appearance.language",
					func() string { return values.Language },
					[]ui.Option[string]{
						{Value: "system", LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageAuto) }},
						{Value: "zh-CN", LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageZh) }},
						{Value: "en-US", LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageEn) }},
					}, disabled, apply),
			},
		},
	}
}

func appearanceSettings(values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsAppearanceGroup),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsDisplayDensity), i18n.T(i18n.SettingsDensityHint), "display.density",
					func() string { return values.Density },
					[]ui.Option[string]{
						{Value: "compact", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityCompact) }},
						{Value: "standard", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityStandard) }},
						{Value: "comfortable", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityComfortable) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsPosition), "", "window.position",
					func() string { return values.WindowPosition },
					[]ui.Option[string]{
						{Value: "follow", LabelFunc: func() string { return i18n.T(i18n.SettingsPositionFollow) }},
						{Value: "center", LabelFunc: func() string { return i18n.T(i18n.SettingsPositionCenter) }},
						{Value: "remember", LabelFunc: func() string { return i18n.T(i18n.SettingsPositionKeep) }},
					}, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsWindowOpen),
			Footer: i18n.T(i18n.SettingsWindowHint),
			Children: []core.Node{
				boolRow(i18n.T(i18n.SettingsClearFilters), "", "window.clearFiltersOnOpen", func() bool { return values.ClearFiltersOnOpen }, disabled, apply),
				boolRow(i18n.T(i18n.SettingsScrollTop), "", "window.scrollToTopOnOpen", func() bool { return values.ScrollToTopOnOpen }, disabled, apply),
			},
		},
	}
}

func clipboardSettings(values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsHistoryTitle),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsSort), "", "content.sort",
					func() string { return values.Sort },
					[]ui.Option[string]{
						{Value: "updatedAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortRecent) }},
						{Value: "createdAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortCreated) }},
						{Value: "useCountDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortUseCount) }},
					}, disabled, apply),
				boolRow(i18n.T(i18n.SettingsShowOriginal), "", "content.showOriginalPreview", func() bool { return values.ShowOriginalPreview }, disabled, apply),
			},
		},
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsHistorySensitive),
			Footer: i18n.T(i18n.SettingsHistoryHint),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsSecretHandling), "", "sensitive.handling",
					func() string { return values.SecretHandling },
					[]ui.Option[string]{
						{Value: "skip", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretSkip) }},
						{Value: "mask", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretMask) }},
						{Value: "show", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretShow) }},
					}, disabled, apply),
			},
		},
	}
}

func interactionSettings(values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsTabInteraction),
			Children: []core.Node{
				boolRow(i18n.T(i18n.SettingsAutoFavorite), "", "content.autoFavorite", func() bool { return values.AutoFavorite }, disabled, apply),
				boolRow(i18n.T(i18n.SettingsDeleteConfirm), "", "content.confirmDelete", func() bool { return values.ConfirmDelete }, disabled, apply),
				selectRow(i18n.T(i18n.SettingsClickAction), "", "content.autoPaste",
					func() string { return values.AutoPaste },
					[]ui.Option[string]{
						{Value: "disabled", LabelFunc: func() string { return i18n.T(i18n.SettingsDisabled) }},
						{Value: "singleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickPaste) }},
						{Value: "doubleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickPaste) }},
						{Value: "singleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickCopy) }},
						{Value: "doubleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickCopy) }},
					}, disabled, apply),
			},
		},
	}
}

func dataSettings(values presentation.SettingsValues, output ui.Colors, disabled func() bool, open func()) []core.Node {
	dir := values.DataDir
	if dir == "" {
		dir = "—"
	}
	return []core.Node{
		ui.FormSection{
			Title:  i18n.T(i18n.SettingsStorage),
			Footer: i18n.T(i18n.SettingsDataDirHint),
			Children: []core.Node{
				ui.FormRow{
					Title:  i18n.T(i18n.SettingsDataDir),
					Detail: dir,
					Control: ui.Button{
						TextFunc: func() string { return i18n.T(i18n.ShellOpenDataFolder) },
						TestID:   "settings-open-data-dir",
						Disabled: disabled,
						OnPress:  open,
					},
				},
			},
		},
	}
}

func aboutSettings(model Model, output ui.Colors) []core.Node {
	version := model.Version
	if version == "" {
		version = "—"
	}
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsTabAbout),
			Children: []core.Node{
				ui.FormRow{Title: i18n.T(i18n.SettingsAboutVersion), Detail: version},
				ui.FormRow{Title: "EcoPaste", Detail: i18n.T(i18n.ShellIntro)},
			},
		},
	}
}
