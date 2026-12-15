package ui

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

type noticeRecorder struct {
	notices []macos.Notice
}

func (r *noticeRecorder) Command(name string, args any) {
	if name == "notice" {
		r.notices = append(r.notices, args.(macos.Notice))
	}
}

func captureWindowNotices(n *windowNotices) *noticeRecorder {
	r := &noticeRecorder{}
	n.target = r
	return r
}

func TestWindowNoticesPreserveRepeatedErrorsAndIgnoreCanceledWork(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{})
	t.Cleanup(cx.Dispose)
	n := newWindowNotices(cx, nil)
	recorder := captureWindowNotices(n)
	failure := errors.New("copy failed")
	n.failure(i18n.NoticeOperationFailed, failure)
	n.failure(i18n.NoticeOperationFailed, failure)
	n.failure(i18n.NoticeOperationFailed, fmt.Errorf("stopped action: %w", context.Canceled))
	if len(recorder.notices) != 2 {
		t.Fatalf("notices = %+v, want both repeated errors", recorder.notices)
	}
	for _, notice := range recorder.notices {
		if notice.Kind != macos.NoticeError || notice.Message != failure.Error() || notice.ID != "" {
			t.Errorf("error notice = %+v", notice)
		}
	}
	cx.Dispose()
	n.failure(i18n.NoticeOperationFailed, failure)
	n.success(i18n.NoticeCopied)
	if len(recorder.notices) != 2 {
		t.Fatal("disposed window published feedback")
	}
}

func TestWindowNoticesKeepRecoveryActionAndIgnoreInactiveWork(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{})
	t.Cleanup(cx.Dispose)
	n := newWindowNotices(cx, nil)
	recorder := captureWindowNotices(n)
	invoked := false
	action := macos.NewNoticeAction("Open synthetic destination", func() { invoked = true })
	failure := errors.New("recovery required")
	n.failureWithAction("recovery", i18n.NoticeOperationFailed, failure, action)
	if len(recorder.notices) != 1 {
		t.Fatalf("recovery notices = %+v", recorder.notices)
	}
	notice := recorder.notices[0]
	if notice.ID != "recovery" || notice.Action != action || notice.Kind != macos.NoticeError || notice.Message != failure.Error() || invoked {
		t.Errorf("publishing recovery changed its action or executed it: notice=%+v, invoked=%t", notice, invoked)
	}
	n.failureWithAction("recovery", i18n.NoticeOperationFailed, nil, action)
	n.failureWithAction("recovery", i18n.NoticeOperationFailed, context.Canceled, action)
	cx.Dispose()
	n.failureWithAction("recovery", i18n.NoticeOperationFailed, failure, action)
	if len(recorder.notices) != 1 || invoked {
		t.Fatalf("inactive work published or executed recovery: notices=%+v, invoked=%t", recorder.notices, invoked)
	}
}
