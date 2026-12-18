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

// noticeCenter presents transient operation feedback with NSGo's official
// Toaster, keeping the toast lifecycle (stacking, close button, timeout and
// pause in the background) out of panel state.
type noticeCenter struct {
	toaster *ui.Toaster
}

func newNoticeCenter(cx *core.Scope) *noticeCenter {
	toaster := ui.NewToaster(cx)
	toaster.Limit = 3
	return &noticeCenter{toaster: toaster}
}

func (n *noticeCenter) success(text string) {
	n.show(ui.ToastSuccess, text, noticeSuccessDuration)
}

func (n *noticeCenter) info(text string) {
	n.show(ui.ToastInfo, text, noticeSuccessDuration)
}

func (n *noticeCenter) failure(text string) {
	n.show(ui.ToastError, text, noticeFailureDuration)
}

func (n *noticeCenter) show(kind ui.ToastType, text string, duration time.Duration) {
	if text == "" {
		return
	}
	n.toaster.Show(ui.ToastContent{
		ID:       panelNoticeID,
		Type:     kind,
		Title:    text,
		Duration: duration,
	})
}

func (n *noticeCenter) clear() {
	n.toaster.Dismiss(panelNoticeID)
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
