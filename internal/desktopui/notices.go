package desktopui

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	panelNoticeID         = "panel-notice"
	noticeSuccessDuration = 4 * time.Second
	noticeFailureDuration = 8 * time.Second
)

type noticeKind uint8

const (
	noticeSuccess noticeKind = iota
	noticeInfo
	noticeWarning
	noticeFailure
	noticeLoading
)

// noticeCenter presents transient operation feedback with NSGo's official
// Toaster, keeping the toast lifecycle (stacking, close button, timeout and
// pause in the background) out of window state. Each operation uses a stable
// ID so its loading, success and failure states replace each other in place.
type noticeCenter struct {
	toaster *ui.Toaster
}

func newNoticeCenter(cx *core.Scope) *noticeCenter {
	toaster := ui.NewToaster(cx)
	toaster.Limit = 3
	return &noticeCenter{toaster: toaster}
}

func (n *noticeCenter) success(id, title string) {
	n.notify(id, noticeSuccess, title, "")
}

func (n *noticeCenter) info(id, title string) {
	n.notify(id, noticeInfo, title, "")
}

func (n *noticeCenter) failure(id, title string) {
	n.notify(id, noticeFailure, title, "")
}

func (n *noticeCenter) notify(id string, kind noticeKind, title, description string) {
	if id == "" || title == "" {
		return
	}
	content := ui.ToastContent{ID: id, Title: title, Description: description}
	switch kind {
	case noticeSuccess:
		content.Type = ui.ToastSuccess
		content.Duration = noticeSuccessDuration
	case noticeInfo:
		content.Type = ui.ToastInfo
		content.Duration = noticeSuccessDuration
	case noticeWarning:
		content.Type = ui.ToastWarning
		content.Duration = noticeFailureDuration
	case noticeFailure:
		content.Type = ui.ToastError
		content.Duration = noticeFailureDuration
	case noticeLoading:
		// A loading toast stays until the operation replaces or dismisses it.
		content.Type = ui.ToastPlain
		content.Duration = -1
		content.Leading = ui.Spinner{Size: 16}
	}
	n.toaster.Show(content)
}

func (n *noticeCenter) dismiss(id string) {
	if id == "" {
		return
	}
	n.toaster.Dismiss(id)
}

func (n *noticeCenter) toasts(placement ui.ToastPlacement, inset core.Points, testID string) core.Node {
	return ui.Toasts{
		Toaster:    n.toaster,
		Placement:  placement,
		Inset:      inset,
		CloseLabel: i18n.T(i18n.NoticeClose),
		Polite:     true,
		TestID:     testID,
	}
}
