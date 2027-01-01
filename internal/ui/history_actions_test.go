package ui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// stubHistoryModel implements only the calls itemActions makes in tests.
// The embedded nil interface covers the rest of HistoryModel.
type stubHistoryModel struct {
	HistoryModel
	hideAfter   bool
	err         error
	preview     presentation.HistoryPreview
	previewErr  error
	editContent presentation.EditContent
	editErr     error
	saveEditErr error
	editedID    string
	editedText  string
	pasteErr    error
	pastes      int
	plainCalls  int
	accessError bool
	clickPaste  bool
}

func (s *stubHistoryModel) Copy(context.Context, string) (bool, error) {
	return s.hideAfter, s.err
}

func (s *stubHistoryModel) CopyPlain(context.Context, string) (bool, error) {
	return s.hideAfter, s.err
}

func (s *stubHistoryModel) Activate(context.Context, string) (bool, bool, error) {
	return true, s.hideAfter, s.err
}

func (s *stubHistoryModel) ActivatePlain(context.Context, string) (bool, bool, error) {
	s.plainCalls++
	return true, s.hideAfter, s.err
}

func (s *stubHistoryModel) SendPaste() error {
	s.pastes++
	return s.pasteErr
}

func (s *stubHistoryModel) NeedsAccessibility(error) bool { return s.accessError }

func (s *stubHistoryModel) PanelOptions() presentation.HistoryPanelOptions {
	return presentation.HistoryPanelOptions{Behavior: presentation.PanelBehavior{Paste: s.clickPaste}}
}

func (s *stubHistoryModel) Preview(context.Context, string) (presentation.HistoryPreview, error) {
	return s.preview, s.previewErr
}

func (s *stubHistoryModel) EditContent(context.Context, string) (presentation.EditContent, error) {
	return s.editContent, s.editErr
}

func (s *stubHistoryModel) SaveEdit(_ context.Context, id, text string) error {
	s.editedID = id
	s.editedText = text
	return s.saveEditErr
}

type actionsHarness struct {
	actions *itemActions
	notices *noticeRecorder
	loading *core.Signal[bool]
	preview *core.Signal[presentation.PreviewContent]
	edit    *core.Signal[presentation.EditContent]
	reloads chan struct{}
	posted  chan struct{}
	pending *sync.WaitGroup
	hides   int
	pinned  bool
}

func newActionsHarness(t *testing.T, model HistoryModel) *actionsHarness {
	t.Helper()
	// Serialize posted callbacks on one goroutine, like the app's graph, so
	// the harness does not race with the test's own reads.
	queue := make(chan func())
	var posted sync.WaitGroup
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for fn := range queue {
			fn()
		}
	}()
	postedCh := make(chan struct{}, 8)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) {
		posted.Add(1)
		queue <- func() {
			defer posted.Done()
			fn()
		}
		select {
		case postedCh <- struct{}{}:
		default:
		}
	}})
	t.Cleanup(cx.Dispose)
	t.Cleanup(func() { close(queue); <-stopped; posted.Wait() })

	h := &actionsHarness{
		notices: &noticeRecorder{},
		loading: core.NewSignal(cx, true),
		preview: core.NewSignal(cx, presentation.PreviewContent{}),
		edit:    core.NewSignal(cx, presentation.EditContent{}),
		reloads: make(chan struct{}, 8),
		posted:  postedCh,
		pending: &posted,
	}
	h.actions = &itemActions{
		cx:       cx,
		ctx:      cx.Context(),
		model:    model,
		ref:      &core.Ref{},
		notices:  newWindowNotices(cx, h.notices),
		loading:  h.loading,
		preview:  h.preview,
		edit:     h.edit,
		pinned:   &h.pinned,
		hide:     func() { h.hides++ },
		schedule: func(_ time.Duration, fn func()) { fn() },
		reload: func() {
			select {
			case h.reloads <- struct{}{}:
			default:
			}
		},
	}
	return h
}

// waitSettled waits for the action to post its result and for that result to
// run, so the test can read signals without racing the action goroutine.
func (h *actionsHarness) waitSettled(t *testing.T) {
	t.Helper()
	select {
	case <-h.posted:
	case <-time.After(2 * time.Second):
		t.Fatal("action posted no result")
	}
	h.pending.Wait()
}

func (h *actionsHarness) waitError(t *testing.T, want string) {
	t.Helper()
	h.waitSettled(t)
	notices := h.notices.notices
	if len(notices) == 0 || notices[len(notices)-1].Kind != macos.NoticeError || notices[len(notices)-1].Message != want {
		t.Fatalf("notices = %+v, want error %q", notices, want)
	}
}

func (h *actionsHarness) expectNoReload(t *testing.T) {
	t.Helper()
	select {
	case <-h.reloads:
		t.Fatal("copy or paste reloaded the list")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestItemActionsCopyHidesWithoutReloading(t *testing.T) {
	model := &stubHistoryModel{hideAfter: true}
	h := newActionsHarness(t, model)
	h.actions.copy("1", true)
	h.waitSettled(t)
	h.expectNoReload(t)
	if h.hides != 1 {
		t.Errorf("hide calls = %d", h.hides)
	}
	if len(h.notices.notices) != 0 {
		t.Errorf("hidden copy displayed notices: %+v", h.notices.notices)
	}
}

func TestItemActionsCopyConfirmsWhenPanelRemainsVisible(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		t.Run(fmt.Sprint("pinned=", pinned), func(t *testing.T) {
			h := newActionsHarness(t, &stubHistoryModel{hideAfter: pinned})
			h.pinned = pinned
			h.actions.copy("1", false)
			h.waitSettled(t)
			if h.hides != 0 || len(h.notices.notices) != 1 {
				t.Fatalf("visible copy: hides=%d, notices=%+v", h.hides, h.notices.notices)
			}
			notice := h.notices.notices[0]
			if notice.Kind != macos.NoticeSuccess || notice.Title != i18n.T(i18n.NoticeCopied) || notice.Message != "" {
				t.Fatalf("copy notice = %+v", notice)
			}
		})
	}
}

func TestItemActionsRepeatFailureRenewsFeedback(t *testing.T) {
	h := newActionsHarness(t, &stubHistoryModel{err: errors.New("copy failed")})
	for range 2 {
		h.actions.copy("1", false)
		h.waitError(t, "copy failed")
	}
	if len(h.notices.notices) != 2 {
		t.Fatalf("repeated failure notices = %+v", h.notices.notices)
	}
	for _, notice := range h.notices.notices {
		if notice.Action != nil || notice.ID != "" {
			t.Errorf("ordinary failure acquired a recovery action: %+v", notice)
		}
	}
}

func TestItemActionsCanceledFailureDoesNotChangeFeedback(t *testing.T) {
	h := newActionsHarness(t, &stubHistoryModel{err: context.Canceled})
	h.actions.copy("1", false)
	h.waitSettled(t)
	if len(h.notices.notices) != 0 || !h.loading.GetUntracked() || h.hides != 0 {
		t.Fatalf("canceled copy changed state: notices=%+v, loading=%t, hides=%d", h.notices.notices, h.loading.GetUntracked(), h.hides)
	}
}

func TestItemActionsCopyReportsFailureWithoutReloading(t *testing.T) {
	model := &stubHistoryModel{err: errors.New("copy failed")}
	h := newActionsHarness(t, model)
	h.actions.copy("1", false)
	h.waitError(t, "copy failed")
	if got := h.notices.notices[len(h.notices.notices)-1].Title; got != i18n.T(i18n.NoticeCopyFailed) {
		t.Fatalf("copy failure title = %q", got)
	}
	h.expectNoReload(t)
	if h.hides != 0 {
		t.Errorf("hide calls = %d", h.hides)
	}
}

func TestItemActionsClickFailureTitleMatchesConfiguredAction(t *testing.T) {
	for _, test := range []struct {
		name  string
		paste bool
		want  i18n.Key
	}{
		{name: "copy", want: i18n.NoticeCopyFailed},
		{name: "paste", paste: true, want: i18n.NoticePasteFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newActionsHarness(t, &stubHistoryModel{clickPaste: test.paste})
			if got := h.actions.clickFailureTitle(); got != test.want {
				t.Fatalf("click failure title = %q, want %q", got, test.want)
			}
		})
	}
}

func TestItemActionsActivatePastesWithoutReloading(t *testing.T) {
	model := &stubHistoryModel{}
	h := newActionsHarness(t, model)
	h.actions.activate("1")
	h.waitSettled(t)
	h.expectNoReload(t)
	if model.pastes != 1 {
		t.Errorf("paste calls = %d", model.pastes)
	}
	if !h.loading.GetUntracked() {
		t.Error("activate cleared the loading state")
	}
}

func TestItemActionsActivatePlainPastesWithoutReloading(t *testing.T) {
	model := &stubHistoryModel{hideAfter: true}
	h := newActionsHarness(t, model)
	h.actions.activatePlain("1")
	h.waitSettled(t)
	h.expectNoReload(t)
	if model.plainCalls != 1 || model.pastes != 1 {
		t.Errorf("plain activate calls = %d, paste calls = %d", model.plainCalls, model.pastes)
	}
	if h.hides != 1 {
		t.Errorf("hide calls = %d, want 1", h.hides)
	}
	if !h.loading.GetUntracked() {
		t.Error("plain activate cleared the loading state")
	}
}

func TestItemActionsActivateReportsPermissionFailure(t *testing.T) {
	model := &stubHistoryModel{err: errors.New("permission"), accessError: true}
	h := newActionsHarness(t, model)
	// Permission recovery belongs to the toast, without an additional modal
	// command or any system-settings operation before the user chooses it.
	h.actions.ref = nil
	for range 2 {
		h.actions.activate("1")
		h.waitError(t, "permission")
	}
	if len(h.notices.notices) != 2 {
		t.Fatalf("permission errors emitted extra feedback: %+v", h.notices.notices)
	}
	for _, notice := range h.notices.notices {
		if notice.ID != "accessibility-permission" || notice.Action == nil || notice.Title != i18n.T(i18n.NoticePasteFailed) {
			t.Errorf("permission failure lacks reusable, replaceable recovery: %+v", notice)
		}
	}
	if h.loading.GetUntracked() {
		t.Error("loading stayed set after a failure")
	}
	h.expectNoReload(t)
}

func TestItemActionsPermissionRecoveryIgnoresCanceledAndDisposedWork(t *testing.T) {
	h := newActionsHarness(t, &stubHistoryModel{accessError: true})
	h.actions.ref = nil
	h.actions.reportError(i18n.NoticePasteFailed, nil)
	h.actions.reportError(i18n.NoticePasteFailed, fmt.Errorf("permission lookup canceled: %w", context.Canceled))
	h.actions.cx.Dispose()
	h.actions.reportError(i18n.NoticePasteFailed, errors.New("permission"))
	if len(h.notices.notices) != 0 || !h.loading.GetUntracked() {
		t.Fatalf("ignored permission failure changed feedback: notices=%+v, loading=%t", h.notices.notices, h.loading.GetUntracked())
	}
}

func TestItemActionsPastePermissionFailureOffersRecovery(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		t.Run(fmt.Sprint("pinned=", pinned), func(t *testing.T) {
			model := &stubHistoryModel{pasteErr: errors.New("paste permission"), accessError: true}
			h := newActionsHarness(t, model)
			h.pinned = pinned
			h.actions.activate("1")
			h.waitError(t, "paste permission")
			if model.pastes != 1 || len(h.notices.notices) != 1 || h.loading.GetUntracked() {
				t.Fatalf("paste failure did not settle once: pastes=%d, notices=%+v, loading=%t", model.pastes, h.notices.notices, h.loading.GetUntracked())
			}
			notice := h.notices.notices[0]
			if notice.ID != "accessibility-permission" || notice.Action == nil {
				t.Errorf("paste permission failure lacks recovery: %+v", notice)
			}
		})
	}
}

func TestItemActionsPreviewPublishesEnabledContent(t *testing.T) {
	fileList := &presentation.FilePreviewList{Files: []presentation.HistoryFile{{Name: "notes.txt", Path: "/tmp/notes.txt", Detail: "TXT · 5 B"}}}
	model := &stubHistoryModel{preview: presentation.HistoryPreview{Enabled: true, Title: "hello", Text: "body", FileList: fileList}}
	h := newActionsHarness(t, model)
	h.actions.showPreview("1")
	h.waitSettled(t)
	content := h.preview.GetUntracked()
	if !content.Active || content.Title != "hello" || content.Text != "body" {
		t.Errorf("preview = %+v", content)
	}
	if content.FileList != fileList {
		t.Errorf("preview file list was not published: %+v", content.FileList)
	}
}
