package desktopui

import (
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

const settingsUpdateNoticeID = "settings-notice-update"

// checkForUpdates asks NSGo's built-in updater to check for a newer release.
// NSGo owns the whole flow (progress, update offer, download and install) in
// its own native window. The settings window only reports a failure to start
// the check, such as a missing platform updater callback.
func (s *settingsState) checkForUpdates() {
	if s.readOnly || s.model == nil || s.post == nil {
		return
	}
	s.notices.dismiss(settingsAboutNoticeID)
	s.notices.dismiss(settingsUpdateNoticeID)
	if err := s.model.CheckForUpdates(); err != nil {
		slog.Error("check for updates", "module", "desktopui.settings", "error", err)
		s.notices.notify(settingsUpdateNoticeID, noticeFailure, i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody))
	}
}
