package desktopui

import (
	"strconv"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type applyFunc func(path string, value any)

// boolRow, infoSwitchRow and selectRow mirror the macOS settings rows:
// title-first on the card with a trailing control and no decorative leading
// icon. Rows never carry inline detail copy; hints belong behind the title's
// "?" button via settingsInfoRow.
func boolRow(title, path string, value func() bool, disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Title:    title,
		Disabled: disabled,
		Control: ui.Switch{
			Checked:  value,
			Disabled: disabled,
			OnChange: func(on bool) { apply(path, on) },
		},
	}
}

func infoSwitchRow(cx *core.Scope, colors ui.Colors, title string, help settingsHelp, path string, value func() bool, disabled func() bool, apply applyFunc) core.Node {
	return settingsInfoRow(cx, colors, title, help, ui.Switch{
		Checked:  value,
		Disabled: disabled,
		OnChange: func(on bool) { apply(path, on) },
	})
}

func selectRow[T comparable](title, path string, value func() T, options []ui.Option[T], disabled func() bool, apply applyFunc) ui.FormRow {
	return ui.FormRow{
		Title:    title,
		Disabled: disabled,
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
	sections := []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsStartup),
			Children: []core.Node{
				boolRow(i18n.T(i18n.SettingsAutoStart), "general.autoStart", func() bool { return values.AutoStart }, disabled, apply),
			},
		},
		ui.FormSection{
			Title: i18n.T(i18n.SettingsTrayGroup),
			Children: []core.Node{
				boolRow(i18n.T(i18n.ShellShowTrayIcon), "general.trayIcon", func() bool { return values.TrayIcon }, disabled, apply),
			},
		},
	}
	if values.AdminLaunchSupported {
		sections = append(sections, ui.FormSection{
			Title: i18n.T(i18n.SettingsPermissionsSystem),
			Children: []core.Node{
				runAsAdminRow(cx, state, values, output, disabled),
			},
		})
	}
	return sections
}

func runAsAdminRow(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, disabled func() bool) core.Node {
	busy := func() bool { return disabled() || state.adminBusy.Get() }
	return settingsInfoRow(cx, output, i18n.T(i18n.SettingsRunAsAdmin), settingsHelp{
		key: i18n.SettingsRunAsAdminDetail,
		id:  "settings-info-run-as-admin",
	}, ui.Switch{
		Checked:  func() bool { return values.RunAsAdmin },
		Disabled: busy,
		OnChange: func(enabled bool) { state.requestRunAsAdmin(enabled) },
		TestID:   "settings-general-runAsAdmin",
	})
}

func appearanceSettings(cx *core.Scope, values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		ui.FormSection{
			Title: i18n.T(i18n.SettingsAppearanceGroup),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsTheme), "appearance.theme",
					func() string { return values.Theme },
					[]ui.Option[string]{
						{Value: string(settings.ThemeAuto), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeAuto) }},
						{Value: string(settings.ThemeLight), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeLight) }},
						{Value: string(settings.ThemeDark), LabelFunc: func() string { return i18n.T(i18n.SettingsThemeDark) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsLanguage), "appearance.language",
					func() string { return values.Language },
					[]ui.Option[string]{
						{Value: string(settings.LanguageAuto), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageAuto) }},
						{Value: string(settings.LanguageZhCN), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageZh) }},
						{Value: string(settings.LanguageEnUS), LabelFunc: func() string { return i18n.T(i18n.SettingsLanguageEn) }},
					}, disabled, apply),
			},
		},
		settingsSection(cx, output, i18n.T(i18n.SettingsDisplayDensity), &settingsHelp{
			key: i18n.SettingsDensityHint,
			id:  "settings-info-density",
		},
			selectRow(i18n.T(i18n.SettingsDensityLevel), "display.density",
				func() string { return values.Density },
				[]ui.Option[string]{
					{Value: "compact", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityCompact) }},
					{Value: "standard", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityStandard) }},
					{Value: "comfortable", LabelFunc: func() string { return i18n.T(i18n.SettingsDensityComfortable) }},
				}, disabled, apply),
			selectRow(i18n.T(i18n.SettingsTimeFormat), "display.timeFormat",
				func() string { return values.TimeFormat },
				[]ui.Option[string]{
					{Value: string(settings.TimeFormatRelative), LabelFunc: func() string { return i18n.T(i18n.SettingsTimeRelative) }},
					{Value: string(settings.TimeFormatAbsolute), LabelFunc: func() string { return i18n.T(i18n.SettingsTimeAbsolute) }},
				}, disabled, apply),
		),
	}
}

func clipboardSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, dark bool, disabled func() bool, apply applyFunc) []core.Node {
	children := []core.Node{
		settingsSection(cx, output, i18n.T(i18n.SettingsCaptureTitle), &settingsHelp{
			key: i18n.SettingsCaptureHint,
			id:  "settings-info-capture",
		},
			infoSwitchRow(cx, output, i18n.T(i18n.SettingsKeepAllFormats), settingsHelp{
				key: i18n.SettingsKeepAllFormatsHint,
				id:  "settings-info-keep-all-formats",
			}, "capture.keepAllFormats", func() bool { return values.KeepAllFormats }, disabled, apply),
			selectRow(i18n.T(i18n.SettingsMaxText), "capture.maxTextMb",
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
			selectRow(i18n.T(i18n.SettingsMaxImage), "capture.maxImageMb",
				func() string { return mbValue(values.MaxImageMB) },
				[]ui.Option[string]{
					{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
					{Value: "10", LabelFunc: mbLabel(10)},
					{Value: "25", LabelFunc: mbLabel(25)},
					{Value: "50", LabelFunc: mbLabel(50)},
					{Value: "100", LabelFunc: mbLabel(100)},
					{Value: "200", LabelFunc: mbLabel(200)},
				}, disabled, apply),
		),
		ui.FormSection{
			Title: i18n.T(i18n.SettingsHistoryTitle),
			Children: []core.Node{
				selectRow(i18n.T(i18n.SettingsSort), "content.sort",
					func() string { return values.Sort },
					[]ui.Option[string]{
						{Value: "updatedAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortRecent) }},
						{Value: "createdAtDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortCreated) }},
						{Value: "useCountDesc", LabelFunc: func() string { return i18n.T(i18n.SettingsSortUseCount) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsRetention), "history.retention",
					func() string { return values.Retention },
					[]ui.Option[string]{
						{Value: "forever", LabelFunc: func() string { return i18n.T(i18n.SettingsRetentionForever) }},
						{Value: "1d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Day) }},
						{Value: "7d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention7Days) }},
						{Value: "1mo", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Month) }},
						{Value: "3mo", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention3Months) }},
						{Value: "365d", LabelFunc: func() string { return i18n.T(i18n.SettingsRetention1Year) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsMaxCount), "history.maxCount",
					func() string { return mbValue(values.MaxCount) },
					[]ui.Option[string]{
						{Value: "0", LabelFunc: func() string { return i18n.T(i18n.SettingsUnlimited) }},
						{Value: "500", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount500) }},
						{Value: "1000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount1000) }},
						{Value: "2000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount2000) }},
						{Value: "5000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount5000) }},
						{Value: "10000", LabelFunc: func() string { return i18n.T(i18n.SettingsMaxCount10000) }},
					}, disabled, apply),
				selectRow(i18n.T(i18n.SettingsMaxStorage), "history.maxStorageMb",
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

func interactionSettings(cx *core.Scope, values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		settingsSection(cx, output, i18n.T(i18n.SettingsWindowOpen), &settingsHelp{
			key: i18n.SettingsWindowHint,
			id:  "settings-info-window",
		},
			selectRow(i18n.T(i18n.SettingsPosition), "window.position",
				func() string { return values.WindowPosition },
				[]ui.Option[string]{
					{Value: string(settings.PositionFollowCursor), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionFollow) }},
					{Value: string(settings.PositionCenter), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionCenter) }},
					{Value: string(settings.PositionRemember), LabelFunc: func() string { return i18n.T(i18n.SettingsPositionKeep) }},
				}, disabled, apply),
			infoSwitchRow(cx, output, i18n.T(i18n.SettingsDefaultPinned), settingsHelp{
				key: i18n.SettingsDefaultPinnedHint,
				id:  "settings-info-default-pinned",
			}, "window.defaultPinned", func() bool { return values.DefaultPinned }, disabled, apply),
			boolRow(i18n.T(i18n.SettingsClearFilters), "window.clearFiltersOnOpen", func() bool { return values.ClearFiltersOnOpen }, disabled, apply),
			boolRow(i18n.T(i18n.SettingsScrollTop), "window.scrollToTopOnOpen", func() bool { return values.ScrollToTopOnOpen }, disabled, apply),
		),
		settingsSection(cx, output, i18n.T(i18n.SettingsMouseActions), nil,
			settingsInfoRow(cx, output, i18n.T(i18n.SettingsClickAction), settingsHelp{
				key: i18n.SettingsInteractionIntro,
				id:  "settings-info-left-click",
			}, selectRow(i18n.T(i18n.SettingsClickAction), "content.autoPaste",
				func() string { return values.AutoPaste },
				[]ui.Option[string]{
					{Value: "disabled", LabelFunc: func() string { return i18n.T(i18n.SettingsDisabled) }},
					{Value: "singleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickPaste) }},
					{Value: "doubleClickPaste", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickPaste) }},
					{Value: "singleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsSingleClickCopy) }},
					{Value: "doubleClickCopy", LabelFunc: func() string { return i18n.T(i18n.SettingsDoubleClickCopy) }},
				}, disabled, apply).Control),
			settingsInfoRow(cx, output, i18n.T(i18n.SettingsMiddleClickAction), settingsHelp{
				key: i18n.SettingsMiddleClickActionHint,
				id:  "settings-info-middle-click-action",
			}, selectRow(i18n.T(i18n.SettingsMiddleClickAction), "content.middleClickAction",
				func() string { return values.MiddleClickAction },
				[]ui.Option[string]{
					{Value: string(settings.MiddleClickDisabled), LabelFunc: func() string { return i18n.T(i18n.SettingsDisabled) }},
					{Value: string(settings.MiddleClickCopy), LabelFunc: func() string { return i18n.T(i18n.MenuCopy) }},
					{Value: string(settings.MiddleClickPaste), LabelFunc: func() string { return i18n.T(i18n.MenuPaste) }},
					{Value: string(settings.MiddleClickPastePlain), LabelFunc: func() string { return i18n.T(i18n.SettingsMiddleClickPastePlain) }},
				}, disabled, apply).Control),
			infoSwitchRow(cx, output, i18n.T(i18n.SettingsMiddleClickOpen), settingsHelp{
				key: i18n.SettingsMiddleClickOpenHint,
				id:  "settings-info-middle-click-open",
			}, "window.middleClick", func() bool { return values.MiddleClick }, disabled, apply),
		),
		settingsSection(cx, output, i18n.T(i18n.SettingsInteractionContent), nil,
			boolRow(i18n.T(i18n.SettingsCopyThenHide), "content.copyThenHideWindow", func() bool { return values.CopyThenHideWindow }, disabled, apply),
			infoSwitchRow(cx, output, i18n.T(i18n.SettingsUpdateOnReuse), settingsHelp{
				key: i18n.SettingsUpdateOnReuseHint,
				id:  "settings-info-update-on-reuse",
			}, "content.updateOnReuse", func() bool { return values.UpdateOnReuse }, disabled, apply),
			boolRow(i18n.T(i18n.SettingsAutoFavorite), "content.autoFavorite", func() bool { return values.AutoFavorite }, disabled, apply),
			settingsInfoRow(cx, output, i18n.T(i18n.SettingsNoteDisplay), settingsHelp{
				key: i18n.SettingsNoteDisplayHint,
				id:  "settings-info-note-display",
			}, ui.Select[string]{
				Value:     func() string { return values.NoteDisplay },
				LabelFunc: func() string { return i18n.T(i18n.SettingsNoteDisplay) },
				Options: []ui.Option[string]{
					{Value: string(settings.NoteDisplayBoth), LabelFunc: func() string { return i18n.T(i18n.SettingsNoteDisplayBoth) }},
					{Value: string(settings.NoteDisplayHover), LabelFunc: func() string { return i18n.T(i18n.SettingsNoteDisplayHover) }},
					{Value: string(settings.NoteDisplayOnly), LabelFunc: func() string { return i18n.T(i18n.SettingsNoteDisplayOnly) }},
				},
				Disabled: disabled,
				OnChange: func(value string) { apply("content.noteDisplay", value) },
				Style:    core.Style{Width: core.Pt(210)},
				TestID:   "settings-content-noteDisplay",
			}),
		),
	}
}

func interactionSoundSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	return []core.Node{
		settingsSection(cx, output, i18n.T(i18n.SettingsSounds), &settingsHelp{
			key: i18n.SettingsSoundsHint,
			id:  "settings-info-sounds",
		},
			soundRow(cx, state, "copy", values.CopySound, disabled, apply),
			soundRow(cx, state, "paste", values.PasteSound, disabled, apply),
		),
	}
}

func dataSettings(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) []core.Node {
	busy := func() bool {
		return disabled() || state.backupBusy.Get() || state.dataDirBusy.Get()
	}
	restoreDisabled := func() bool {
		return busy() || !state.values.Get().CanRestoreDataDir
	}
	storageButtons := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			settingsActionButton(func() string { return i18n.T(i18n.SettingsOpen) }, "settings-open-data-dir", false, busy, state.openDataDir),
			settingsActionButton(func() string { return i18n.T(i18n.SettingsChange) }, "settings-change-data-dir", false, busy, state.chooseDataDir),
			settingsActionButton(func() string { return i18n.T(i18n.SettingsRestoreDefault) }, "settings-restore-data-dir", true, restoreDisabled, state.confirmRestoreDefaultDataDir),
		},
	}
	return []core.Node{
		settingsSection(cx, output, i18n.T(i18n.SettingsHistorySensitive), &settingsHelp{
			key: i18n.SettingsHistoryHint,
			id:  "settings-info-sensitive",
		},
			selectRow(i18n.T(i18n.SettingsSecretHandling), "sensitive.handling",
				func() string { return values.SecretHandling },
				[]ui.Option[string]{
					{Value: "mask", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretMask) }},
					{Value: "skip", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretSkip) }},
					{Value: "show", LabelFunc: func() string { return i18n.T(i18n.SettingsSecretShow) }},
				}, disabled, apply),
		),
		settingsSection(cx, output, i18n.T(i18n.SettingsDeletionBehavior), &settingsHelp{
			key: i18n.SettingsDeletionIntro,
			id:  "settings-info-deletion",
		},
			boolRow(i18n.T(i18n.SettingsDeleteConfirm), "content.confirmDelete", func() bool { return values.ConfirmDelete }, disabled, apply),
		),
		ui.FormSection{
			Title: i18n.T(i18n.SettingsStorage),
			Children: []core.Node{
				settingsInfoRow(cx, output, i18n.T(i18n.SettingsDataDir), settingsHelp{
					key:    i18n.SettingsDataDirHint,
					detail: func() string { return state.values.Get().DataDir },
					id:     "settings-info-data-dir",
				}, storageButtons),
			},
		},
		backupSettingsSection(cx, state, output, disabled),
	}
}
