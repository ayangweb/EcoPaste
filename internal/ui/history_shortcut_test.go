package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type shortcutRowModel struct {
	HistoryModel
	savedID    string
	savedValue string
	savedErr   error
}

func (m *shortcutRowModel) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
}

func (m *shortcutRowModel) SetShortcut(_ context.Context, id, value string) (string, error) {
	m.savedID = id
	m.savedValue = value
	if m.savedErr != nil {
		return "", m.savedErr
	}
	return value, nil
}

func runShortcutRowChange(t *testing.T, model *shortcutRowModel, value string) *noticeRecorder {
	t.Helper()
	posts := make(chan func(), 4)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(cx.Dispose)
	p := newHistoryPanel(cx, model, nil)
	recorder := captureWindowNotices(p.notices)
	changeRowShortcut(p, presentation.ItemShortcutChange{ID: "one", Value: value})
	select {
	case fn := <-posts:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("item shortcut result was not posted")
	}
	return recorder
}

func TestChangeRowShortcutReportsSuccessAndFailure(t *testing.T) {
	model := &shortcutRowModel{}
	recorder := runShortcutRowChange(t, model, "Control+Alt+K")
	if model.savedID != "one" || model.savedValue != "Control+Alt+K" {
		t.Fatalf("saved shortcut = (%q, %q), want (one, Control+Alt+K)", model.savedID, model.savedValue)
	}
	if len(recorder.notices) != 1 || recorder.notices[0].Kind != macos.NoticeSuccess || recorder.notices[0].Title != i18n.T(i18n.NoticeShortcutSaved) {
		t.Fatalf("saved notice = %+v", recorder.notices)
	}

	cleared := runShortcutRowChange(t, model, "")
	if len(cleared.notices) != 1 || cleared.notices[0].Title != i18n.T(i18n.NoticeShortcutCleared) {
		t.Fatalf("cleared notice = %+v", cleared.notices)
	}

	failing := &shortcutRowModel{savedErr: errors.New("Shortcut already in use")}
	failed := runShortcutRowChange(t, failing, "Control+Alt+K")
	if len(failed.notices) != 1 || failed.notices[0].Kind != macos.NoticeError || failed.notices[0].Title != i18n.T(i18n.NoticeShortcutFailed) || failed.notices[0].Message != "Shortcut already in use" {
		t.Fatalf("failure notice = %+v", failed.notices)
	}
}
