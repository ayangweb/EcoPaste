package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

const settingsUpdateNoticeID = "settings-notice-update"

// checkForUpdates asks the platform updater to check for a newer release.
// Production builds hand the whole flow (progress, offer, download and
// install) to Sparkle or WinSparkle's own windows, so nothing is shown here;
// development builds have no updater and the settings window explains that in
// a toast like macOS.
func (s *settingsState) checkForUpdates() {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	s.notices.dismiss(settingsAboutNoticeID)
	s.notices.dismiss(settingsUpdateNoticeID)
	go func() {
		result, err := s.model.CheckForUpdates()
		s.post(func() {
			switch {
			case err != nil:
				slog.Error("check for updates", "module", "desktopui.settings", "error", err)
				s.notices.notify(settingsUpdateNoticeID, noticeFailure, i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody))
			case result.Development:
				s.notices.notify(settingsUpdateNoticeID, noticeInfo, i18n.T(i18n.UpdateDevelopmentTitle), i18n.T(i18n.UpdateDevelopmentBody))
			}
		})
	}()
}
