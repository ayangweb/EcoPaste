package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type backupNoticeKind uint8

const (
	backupNoticeSuccess backupNoticeKind = iota
	backupNoticeWarning
	backupNoticeLoading
)

type backupNotice struct {
	kind    backupNoticeKind
	title   string
	message string
}

func (s *settingsState) canStartBackup() bool {
	return !s.readOnly && s.model != nil && s.post != nil && s.scope != nil && !s.backupBusy.Get() && !s.dataDirBusy.Get()
}

func (s *settingsState) startBackupExport() {
	if !s.canStartBackup() {
		return
	}
	s.backupNotice.Set(backupNotice{})
	encrypted := i18n.T(i18n.BackupExportEncrypted)
	plain := i18n.T(i18n.BackupExportPlain)
	base.ShowAlertDialog(s.scope, base.AlertDialog{
		Title:         i18n.T(i18n.BackupExportTitle),
		Description:   i18n.T(i18n.BackupExportBody),
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: encrypted, Role: core.AlertDefault},
			{Label: plain},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		switch label {
		case encrypted:
			s.askBackupPassword(func(password string) {
				if password == "" {
					s.backupNotice.Set(backupNotice{
						kind:    backupNoticeWarning,
						title:   i18n.T(i18n.BackupExportFailed),
						message: i18n.T(i18n.BackupPasswordRequired),
					})
					return
				}
				s.runBackupExport(presentation.BackupModeEncrypted, password)
			})
		case plain:
			confirm := i18n.T(i18n.BackupUnencryptedConfirm)
			base.ShowAlertDialog(s.scope, base.AlertDialog{
				Title:         i18n.T(i18n.BackupUnencryptedTitle),
				Description:   i18n.T(i18n.BackupUnencryptedBody),
				CloseOnEscape: core.ToggleOn,
				Actions: []core.AlertAction{
					{Label: confirm, Role: core.AlertDefault},
					{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
				},
			}, func(label string) {
				if label == confirm {
					s.runBackupExport(presentation.BackupModePlain, "")
				}
			})
		}
	})
}

func (s *settingsState) askBackupPassword(onConfirm func(string)) {
	s.backupPasswordValue.Set("")
	s.backupPasswordAction = onConfirm
	s.backupPasswordOpen.Set(true)
}

func (s *settingsState) dismissBackupPassword() {
	s.backupPasswordAction = nil
	s.backupPasswordValue.Set("")
	s.backupPasswordOpen.Set(false)
}

func (s *settingsState) confirmBackupPassword() {
	action := s.backupPasswordAction
	password := s.backupPasswordValue.Get()
	s.dismissBackupPassword()
	if action != nil {
		action(password)
	}
}

func (s *settingsState) runBackupExport(mode, password string) {
	if s.model == nil || s.post == nil {
		return
	}
	s.failure.Set("")
	s.backupBusy.Set(true)
	s.backupNotice.Set(backupNotice{kind: backupNoticeLoading, title: i18n.T(i18n.NoticeBackupExporting)})
	go func() {
		result, err := s.model.ExportBackup(mode, password)
		s.post(func() {
			s.backupBusy.Set(false)
			if err != nil {
				slog.Error("export desktop backup", "module", "desktopui.settings", "mode", mode, "error", err)
				s.backupNotice.Set(backupNotice{})
				s.failure.Set(backupFailureMessage(i18n.BackupExportFailed, err))
				return
			}
			if !result.Saved {
				s.backupNotice.Set(backupNotice{})
				return
			}
			s.failure.Set("")
			s.backupNotice.Set(backupNotice{
				kind:  backupNoticeSuccess,
				title: i18n.T(i18n.BackupExportedTitle),
				message: i18n.Tf(i18n.BackupExportedBody, result.Path, result.Items,
					presentation.FormatBytes(result.TotalBytes)),
			})
		})
	}()
}

func (s *settingsState) startBackupImport() {
	if !s.canStartBackup() {
		return
	}
	s.backupNotice.Set(backupNotice{})
	s.scope.PickFiles(core.PickFilesOptions{
		Limit:     1,
		Types:     presentation.BackupFileTypes(),
		TypesName: "EcoPaste Backup",
		Title:     i18n.T(i18n.BackupImportPanelTitle),
	}, func(files []core.File, err error) {
		if err != nil {
			s.backupNotice.Set(backupNotice{})
			s.failure.Set(backupFailureMessage(i18n.BackupImportFailed, err))
			return
		}
		if len(files) == 0 || files[0].Path == "" {
			return
		}
		s.inspectBackupPath(files[0].Path)
	})
}

func (s *settingsState) inspectBackupPath(path string) {
	if path == "" || s.backupBusy.Get() || s.model == nil || s.post == nil {
		return
	}
	s.backupBusy.Set(true)
	go func() {
		mode, inspectErr := s.model.InspectBackup(path)
		s.post(func() {
			s.backupBusy.Set(false)
			if inspectErr != nil {
				slog.Error("inspect desktop backup", "module", "desktopui.settings", "error", inspectErr)
				s.backupNotice.Set(backupNotice{})
				s.failure.Set(backupFailureMessage(i18n.BackupImportFailed, inspectErr))
				return
			}
			if mode == presentation.BackupModeEncrypted {
				s.askBackupPassword(func(password string) {
					s.chooseBackupImport(path, password)
				})
				return
			}
			s.chooseBackupImport(path, "")
		})
	}()
}

func (s *settingsState) chooseBackupImport(path, password string) {
	if s.scope == nil {
		return
	}
	merge := i18n.T(i18n.BackupImportMerge)
	overwrite := i18n.T(i18n.BackupImportOverwrite)
	base.ShowAlertDialog(s.scope, base.AlertDialog{
		Title:         i18n.T(i18n.BackupImportTitle),
		Description:   i18n.T(i18n.BackupImportBody),
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: merge, Role: core.AlertDefault},
			{Label: overwrite, Role: core.AlertDestructive},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		switch label {
		case merge:
			s.runBackupImport(path, password, presentation.BackupImportMerge)
		case overwrite:
			confirm := i18n.T(i18n.BackupOverwriteConfirm)
			base.ShowAlertDialog(s.scope, base.AlertDialog{
				Title:         i18n.T(i18n.BackupOverwriteTitle),
				Description:   i18n.T(i18n.BackupOverwriteBody),
				CloseOnEscape: core.ToggleOn,
				Actions: []core.AlertAction{
					{Label: confirm, Role: core.AlertDestructive},
					{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
				},
			}, func(label string) {
				if label == confirm {
					s.runBackupImport(path, password, presentation.BackupImportOverwrite)
				}
			})
		}
	})
}

func (s *settingsState) runBackupImport(path, password, action string) {
	if s.model == nil || s.post == nil {
		return
	}
	loading := i18n.NoticeBackupImporting
	failure := i18n.BackupImportFailed
	if action == presentation.BackupImportMerge {
		loading = i18n.NoticeBackupMerging
		failure = i18n.BackupMergeFailed
	}
	s.failure.Set("")
	s.backupBusy.Set(true)
	s.backupNotice.Set(backupNotice{kind: backupNoticeLoading, title: i18n.T(loading)})
	go func() {
		result, err := s.model.ImportBackup(path, password, action)
		s.post(func() {
			s.backupBusy.Set(false)
			if err != nil {
				slog.Error("import desktop backup", "module", "desktopui.settings", "mode", action, "error", err)
				s.backupNotice.Set(backupNotice{})
				s.failure.Set(backupFailureMessage(failure, err))
				return
			}
			s.failure.Set("")
			if s.model != nil {
				s.values.Set(s.model.Load())
			}
			s.backupNotice.Set(backupImportNotice(result))
		})
	}()
}

func backupFailureMessage(title i18n.Key, err error) string {
	prefix := i18n.T(title)
	if err == nil || err.Error() == "" {
		return prefix
	}
	return prefix + ": " + err.Error()
}

func backupImportNotice(result presentation.BackupImportResult) backupNotice {
	if result.Action == presentation.BackupImportMerge {
		if result.SettingsError != "" {
			return backupNotice{
				kind:    backupNoticeWarning,
				title:   i18n.T(i18n.BackupMergedNoSettings),
				message: result.SettingsError,
			}
		}
		message := i18n.Tf(i18n.BackupMergeSummary, result.Items, result.Skipped, result.Resources)
		kind := backupNoticeSuccess
		if result.AutostartError != "" {
			message += "\n" + i18n.T(i18n.BackupAutostartFailed) + result.AutostartError
			kind = backupNoticeWarning
		}
		return backupNotice{kind: kind, title: i18n.T(i18n.BackupMergedDoneTitle), message: message}
	}
	return backupNotice{
		kind:    backupNoticeSuccess,
		title:   i18n.T(i18n.BackupOverwrittenTitle),
		message: i18n.Tf(i18n.BackupOverwrittenBody, result.Items),
	}
}

func backupSettingsSection(state *settingsState, output ui.Colors, dark bool, disabled func() bool) core.Node {
	busy := func() bool { return disabled() || state.backupBusy.Get() }
	return ui.FormSection{
		Title: i18n.T(i18n.SettingsBackupIntro),
		Children: []core.Node{
			ui.FormRow{
				Leading:      settingsLeading(kubai.FileArchive, blueTint, dark),
				LeadingWidth: 24,
				Title:        i18n.T(i18n.SettingsExportBackup),
				Detail:       i18n.T(i18n.SettingsExportBackupHint),
				Control: pillButton(state.scope, pillButtonSpec{
					icon:     kubaiPillIcon(kubai.Download),
					text:     func() string { return i18n.T(i18n.SettingsExportBackupAction) },
					testID:   "settings-backup-export",
					variant:  pillBordered,
					disabled: busy,
					onPress:  state.startBackupExport,
				}),
			},
			ui.FormRow{
				Leading:      settingsLeading(kubai.Import, tealTint, dark),
				LeadingWidth: 24,
				Title:        i18n.T(i18n.SettingsImportBackup),
				Detail:       i18n.T(i18n.SettingsImportBackupHint),
				Control: pillButton(state.scope, pillButtonSpec{
					icon:     kubaiPillIcon(kubai.Import),
					text:     func() string { return i18n.T(i18n.SettingsImportBackupAction) },
					testID:   "settings-backup-import",
					variant:  pillBordered,
					disabled: busy,
					onPress:  state.startBackupImport,
				}),
			},
		},
	}
}

func backupNoticeCard(state *settingsState, output ui.Colors, dark bool) core.Node {
	return settingsNoticeCard(state.backupNotice, "settings-backup-notice", output, dark)
}

func settingsNoticeCard(signal *core.Signal[backupNotice], testID string, output ui.Colors, dark bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		notice := signal.Get()
		if notice.title == "" {
			return core.View{}
		}
		symbol := kubai.CircleCheck()
		color := output.Up()
		switch notice.kind {
		case backupNoticeWarning:
			symbol = kubai.TriangleAlert()
			color = orangeTint(dark)
		case backupNoticeLoading:
			symbol = kubai.Loader()
			color = output.Accent()
		}
		texts := []core.Node{core.Text{
			Content:  notice.title,
			MaxLines: 2,
			Style: core.Style{
				Color:      output.Text(),
				FontSize:   12,
				FontWeight: ui.Semibold,
				LineHeight: 16,
			},
		}}
		if notice.message != "" {
			texts = append(texts, core.Text{
				Content: notice.message,
				Style: core.Style{
					Color:      output.Muted(),
					FontSize:   12,
					LineHeight: 17,
				},
			})
		}
		return core.View{
			TestID: testID,
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignStart,
				Gap:          10,
				Padding:      core.All(12),
				CornerRadius: 12,
				BorderCurve:  core.BorderCurveContinuous,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: ui.Alpha(output.Text(), 0.045), BorderColor: output.Border()}
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.NoShrink,
						AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
						Margin: core.Edges{Top: 1},
					},
					Children: []core.Node{kubai.Icon{Symbol: symbol, Size: 16, Color: color}},
				},
				core.View{
					Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 4},
					Children: texts,
				},
			},
		}
	})
}

func backupPasswordDialog(state *settingsState, output ui.Colors) core.Node {
	return base.Dialog{
		Open: state.backupPasswordOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.dismissBackupPassword()
			}
		},
		OnConfirm:                    state.confirmBackupPassword,
		Role:                         core.RoleAlertDialog,
		LabelFunc:                    func() string { return i18n.T(i18n.BackupPasswordTitle) },
		AccessibilityDescriptionFunc: func() string { return i18n.T(i18n.BackupPasswordBody) },
		TestID:                       "settings-backup-password",
		NoCloseOnBackdropPress:       true,
		BackdropStyle:                core.Style{Background: ui.Black(0.4)},
		PopupStyleFunc: func() core.Style {
			return ui.FinOf(state.scope).Menu().Over(core.Style{
				CornerRadius: 14,
				BorderWidth:  1,
				Color:        output.Text(),
			}).Merge(core.Style{
				Padding: core.All(20),
				Gap:     12,
				Width:   core.Pt(340),
			})
		},
		Children: []core.Node{
			core.Text{
				Content: i18n.T(i18n.BackupPasswordTitle),
				Style:   core.Style{Color: output.Text(), FontSize: 15, FontWeight: ui.Semibold},
			},
			core.Text{
				Content:  i18n.T(i18n.BackupPasswordBody),
				MaxLines: 3,
				Style:    core.Style{Color: output.Muted(), FontSize: 12, LineHeight: 17},
			},
			ui.Input{
				Value:       state.backupPasswordValue.Get,
				OnChange:    func(value string) { state.backupPasswordValue.Set(value) },
				Masked:      true,
				AutoFocus:   true,
				Placeholder: i18n.T(i18n.BackupPasswordField),
				TestID:      "settings-backup-password-input",
				OnSubmit:    func(string) { state.confirmBackupPassword() },
				Style: core.Style{
					Width:        core.Pct(100),
					Height:       core.Pt(32),
					Padding:      core.Edges{Left: 10, Right: 10},
					CornerRadius: 8,
					BorderCurve:  core.BorderCurveContinuous,
					Background:   output.Field(),
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 8},
				Children: []core.Node{
					ui.Button{
						Text:    i18n.T(i18n.CommonCancel),
						Variant: ui.ButtonSecondary,
						Size:    ui.SizeSmall,
						TestID:  "settings-backup-password-cancel",
						OnPress: state.dismissBackupPassword,
					},
					ui.Button{
						Text:    i18n.T(i18n.CommonConfirm),
						Size:    ui.SizeSmall,
						TestID:  "settings-backup-password-confirm",
						OnPress: state.confirmBackupPassword,
					},
				},
			},
		},
	}
}
