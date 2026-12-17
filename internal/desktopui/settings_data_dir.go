package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *settingsState) canRelocateDataDir() bool {
	return !s.readOnly && s.model != nil && s.post != nil && s.scope != nil &&
		!s.backupBusy.Get() && !s.dataDirBusy.Get()
}

func (s *settingsState) chooseDataDir() {
	if !s.canRelocateDataDir() {
		return
	}
	s.failure.Set("")
	s.dataDirNotice.Set(backupNotice{})
	start := s.values.Get().DataDir
	s.scope.PickDirectories(core.PickDirectoriesOptions{
		Title: i18n.T(i18n.SettingsChooseDataDir),
		Start: start,
	}, func(dirs []core.Directory, err error) {
		if err != nil {
			s.dataDirNotice.Set(backupNotice{})
			s.failure.Set(backupFailureMessage(i18n.NoticeDataDirMoveFailed, err))
			return
		}
		if len(dirs) == 0 || dirs[0].Path == "" {
			return
		}
		parent := dirs[0].Path
		confirm := i18n.T(i18n.SettingsMigrateConfirm)
		base.ShowAlertDialog(s.scope, base.AlertDialog{
			Title:         i18n.T(i18n.SettingsChangeDataDirTitle),
			Description:   i18n.T(i18n.SettingsChangeDataDirBody),
			CloseOnEscape: core.ToggleOn,
			Actions: []core.AlertAction{
				{Label: confirm, Role: core.AlertDefault},
				{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
			},
		}, func(label string) {
			if label == confirm {
				s.runDataDirChange(parent)
			}
		})
	})
}

func (s *settingsState) confirmRestoreDefaultDataDir() {
	if !s.canRelocateDataDir() || !s.values.Get().CanRestoreDataDir {
		return
	}
	confirm := i18n.T(i18n.SettingsMigrateConfirm)
	base.ShowAlertDialog(s.scope, base.AlertDialog{
		Title:         i18n.T(i18n.SettingsRestoreDirTitle),
		Description:   i18n.T(i18n.SettingsRestoreDirBody),
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: confirm, Role: core.AlertDestructive},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		if label == confirm {
			s.runDataDirRestore()
		}
	})
}

func (s *settingsState) runDataDirChange(parent string) {
	s.runDataDirAction(i18n.NoticeDataDirMoving, i18n.NoticeDataDirMoveFailed, i18n.NoticeDataDirMoved, func() error {
		return s.model.ChangeDataDir(parent)
	})
}

func (s *settingsState) runDataDirRestore() {
	s.runDataDirAction(i18n.NoticeDataDirRestoring, i18n.NoticeDataDirRestoreFailed, i18n.NoticeDataDirRestored, func() error {
		return s.model.RestoreDefaultDataDir()
	})
}

func (s *settingsState) runDataDirAction(loadingKey, failureKey, successKey i18n.Key, run func() error) {
	if s.model == nil || s.post == nil {
		return
	}
	s.failure.Set("")
	s.dataDirBusy.Set(true)
	s.dataDirNotice.Set(backupNotice{kind: backupNoticeLoading, title: i18n.T(loadingKey)})
	go func() {
		err := run()
		s.post(func() {
			s.dataDirBusy.Set(false)
			if err != nil {
				slog.Error("relocate desktop data directory", "module", "desktopui.settings", "error", err)
				s.dataDirNotice.Set(backupNotice{})
				s.failure.Set(backupFailureMessage(failureKey, err))
				return
			}
			s.failure.Set("")
			values := s.model.Load()
			s.values.Set(values)
			s.dataDirNotice.Set(backupNotice{
				kind:    backupNoticeSuccess,
				title:   i18n.T(successKey),
				message: values.DataDir,
			})
		})
	}()
}

func dataDirNoticeCard(state *settingsState, output ui.Colors, dark bool) core.Node {
	return settingsNoticeCard(state.dataDirNotice, "settings-data-dir-notice", output, dark)
}
