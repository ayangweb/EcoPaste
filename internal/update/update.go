package update

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

const checkUpdatesNoticeID = "check-updates"

type noticeHandle interface {
	Update(macos.Notice)
	Dismiss()
}

var (
	showNotice      = func(n macos.Notice) noticeHandle { return macos.ShowNotice(n) }
	checkForUpdates = func(cx *core.Scope, done func(core.UpdateCheck)) {
		cx.CheckForUpdates(core.UpdateRequest{Background: false}, done)
	}
	confirmUpdate = macos.Confirm
	openUpdateURL = macos.OpenURL
	activateApp   = macos.Activate
	// A native dialog can outlive the toast invocation that opened it.
	updateCheckSequence atomic.Uint64
)

// CheckNow asks the platform updater for a newer release. Sparkle owns
// its download, signature verification, install and restart on macOS.
func CheckNow(cx *core.Scope) {
	parent := cx.Context()
	invocation := updateCheckSequence.Add(1)
	if developmentBuild(cx) {
		showNotice(macos.Notice{ID: checkUpdatesNoticeID, Kind: macos.NoticeInfo,
			Title: i18n.T(i18n.UpdateDevelopmentTitle), Message: i18n.T(i18n.UpdateDevelopmentBody)})
		return
	}
	var progress noticeHandle
	if nativeUpdater(cx) {
		activateApp()
	} else {
		progress = showNotice(macos.Notice{ID: checkUpdatesNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeUpdateChecking)})
	}
	checkForUpdates(cx, func(result core.UpdateCheck) {
		if updateCheckSequence.Load() != invocation {
			return
		}
		if result.Shown || parent.Err() != nil || errors.Is(result.Err, context.Canceled) {
			dismissNotice(progress)
			return
		}
		if result.Err != nil {
			slog.Error("check for updates", "module", "update", "error", result.Err)
		}
		title, message := Describe(result, core.App().Version)
		if result.Err == nil && result.Version != "" && result.URL != "" {
			dismissNotice(progress)
			confirmed := confirmUpdate(title, message, i18n.T(i18n.UpdateOpenDownload))
			if !confirmed || parent.Err() != nil || updateCheckSequence.Load() != invocation {
				return
			}
			if err := openUpdateURL(result.URL); err != nil && parent.Err() == nil && updateCheckSequence.Load() == invocation {
				showNotice(macos.Notice{ID: checkUpdatesNoticeID, Kind: macos.NoticeError,
					Title: i18n.T(i18n.ErrorOpenLink), Message: err.Error()})
			}
			return
		}
		kind := macos.NoticeSuccess
		if result.Err != nil {
			kind = macos.NoticeError
		} else if result.Version != "" {
			kind = macos.NoticeInfo
		}
		notice := macos.Notice{ID: checkUpdatesNoticeID, Kind: kind, Title: title, Message: message}
		if progress == nil {
			showNotice(notice)
			return
		}
		progress.Update(notice)
	})
}

// nativeUpdater reports whether Sparkle owns the check, download and install.
// Its standard user driver presents the whole flow, so a toast would only
// duplicate the native window.
func nativeUpdater(cx *core.Scope) bool {
	state := core.UpdaterStatus(cx)
	return state.NativePreferences && state.Managed == core.UpdaterSelf
}

// developmentBuild reports whether NSGo built this copy for development. Such
// a build carries no updater feed or framework, so a check must say why it
// cannot run instead of asking the platform for an answer it cannot give.
func developmentBuild(cx *core.Scope) bool {
	return core.UpdaterStatus(cx).Managed == core.UpdaterDevelopment
}

func dismissNotice(handle noticeHandle) {
	if handle != nil {
		handle.Dismiss()
	}
}

// Describe turns an updater answer into the feedback shown where the
// platform does not own the update window.
func Describe(result core.UpdateCheck, fallbackVersion string) (title, message string) {
	current := result.Current
	if current == "" {
		current = fallbackVersion
	}
	switch {
	case result.Err != nil:
		return i18n.T(i18n.UpdateCheckFailedTitle), i18n.T(i18n.UpdateCheckFailedBody)
	case result.Version == "":
		return i18n.T(i18n.UpdateUpToDateTitle), i18n.Tf(i18n.UpdateUpToDateBody, current)
	default:
		return i18n.T(i18n.UpdateAvailableTitle),
			i18n.Tf(i18n.UpdateAvailableBody, result.Version, current)
	}
}
