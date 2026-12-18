package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const settingsUpdateNoticeID = "settings-notice-update"

// updatePrompt holds the release offered by the update alert dialog while it
// is open.
type updatePrompt struct {
	version string
	current string
	url     string
}

// checkForUpdates starts a manual update check from the settings window. The
// progress and outcome stay in the window like macOS notices: results share the
// settings toast stack and a newer release opens an in-window alert dialog.
func (s *settingsState) checkForUpdates() {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	s.notices.dismiss(settingsAboutNoticeID)
	s.notices.notify(settingsUpdateNoticeID, noticeLoading, i18n.T(i18n.NoticeUpdateChecking), "")
	invocation := s.updateSequence.Add(1)
	go func() {
		result, err := s.model.CheckForUpdates()
		s.post(func() {
			if s.updateSequence.Load() != invocation {
				return
			}
			s.showUpdateResult(result, err)
		})
	}()
}

func (s *settingsState) showUpdateResult(result UpdateCheck, err error) {
	switch {
	case err != nil:
		slog.Error("check for updates", "module", "desktopui.settings", "error", err)
		s.notices.notify(settingsUpdateNoticeID, noticeFailure, i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody))
	case result.Handled:
		// The platform updater showed its own window.
		s.notices.dismiss(settingsUpdateNoticeID)
	case result.Development:
		s.notices.notify(settingsUpdateNoticeID, noticeInfo, i18n.T(i18n.UpdateDevelopmentTitle), i18n.T(i18n.UpdateDevelopmentBody))
	case result.Version != "" && result.URL != "":
		s.notices.dismiss(settingsUpdateNoticeID)
		s.updatePrompt = updatePrompt{version: result.Version, current: result.Current, url: result.URL}
		s.updateOpen.Set(true)
	case result.Version != "":
		s.notices.notify(settingsUpdateNoticeID, noticeInfo, i18n.T(i18n.UpdateAvailableTitle),
			i18n.Tf(i18n.UpdateAvailableBody, result.Version, result.Current))
	default:
		s.notices.notify(settingsUpdateNoticeID, noticeSuccess, i18n.T(i18n.UpdateUpToDateTitle),
			i18n.Tf(i18n.UpdateUpToDateBody, result.Current))
	}
}

func (s *settingsState) closeUpdatePrompt() {
	s.updatePrompt = updatePrompt{}
	s.updateOpen.Set(false)
}

func (s *settingsState) openUpdateDownload() {
	target := s.updatePrompt.url
	if target == "" || s.model == nil || s.post == nil {
		return
	}
	go func() {
		err := s.model.OpenDownload(target)
		if err == nil {
			return
		}
		s.post(func() {
			slog.Error("open update download", "module", "desktopui.settings", "error", err)
			s.notices.notify(settingsUpdateNoticeID, noticeFailure, i18n.T(i18n.ErrorOpenLink), err.Error())
		})
	}()
}

func updateAlertDialog(state *settingsState) core.Node {
	return ui.AlertDialog{
		Open: func() bool { return state.updateOpen.Get() },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				state.closeUpdatePrompt()
			}
		},
		TitleFunc: func() string { return i18n.T(i18n.UpdateAvailableTitle) },
		DescriptionFunc: func() string {
			return i18n.Tf(i18n.UpdateAvailableBody, state.updatePrompt.version, state.updatePrompt.current)
		},
		TestID: "settings-update-dialog",
		Actions: []ui.AlertAction{
			{
				TextFunc: func() string { return i18n.T(i18n.UpdateOpenDownload) },
				Default:  true,
				TestID:   "settings-update-download",
				OnPress:  state.openUpdateDownload,
			},
			{
				TextFunc: func() string { return i18n.T(i18n.CommonCancel) },
				Variant:  ui.ButtonSecondary,
				Role:     core.AlertCancel,
				TestID:   "settings-update-cancel",
				OnPress:  state.closeUpdatePrompt,
			},
		},
	}
}
