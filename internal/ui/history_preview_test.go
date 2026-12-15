package ui

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type previewResult struct {
	content presentation.HistoryPreview
	err     error
}

type previewCall struct {
	ctx    context.Context
	id     string
	result chan previewResult
}

type previewModel struct {
	behaviorModel
	calls              chan previewCall
	stop               chan struct{}
	ignoreCancellation bool
}

func (m *previewModel) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	call := previewCall{ctx: ctx, id: id, result: make(chan previewResult, 1)}
	m.calls <- call
	canceled := ctx.Done()
	if m.ignoreCancellation {
		canceled = nil
	}
	select {
	case result := <-call.result:
		return result.content, result.err
	case <-canceled:
		return presentation.HistoryPreview{}, ctx.Err()
	case <-m.stop:
		return presentation.HistoryPreview{}, context.Canceled
	}
}

func (*previewModel) NeedsAccessibility(error) bool { return false }

type previewHarness struct {
	panel *historyPanel
	model *previewModel
	posts chan func()
}

func newPreviewHarness(t *testing.T, ignoreCancellation bool) *previewHarness {
	t.Helper()
	posts := make(chan func(), 16)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	model := &previewModel{
		calls: make(chan previewCall, 16), stop: make(chan struct{}),
		ignoreCancellation: ignoreCancellation,
	}
	h := &previewHarness{panel: newHistoryPanel(cx, model, nil), model: model, posts: posts}
	captureWindowNotices(h.panel.notices)
	t.Cleanup(func() {
		cx.Dispose()
		close(model.stop)
	})
	return h
}

func (h *previewHarness) next(t *testing.T) previewCall {
	t.Helper()
	select {
	case call := <-h.model.calls:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("preview request did not start")
		return previewCall{}
	}
}

func (h *previewHarness) post(t *testing.T) {
	t.Helper()
	select {
	case fn := <-h.posts:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("preview request posted no result")
	}
}

func (h *previewHarness) assertUnchangedState(t *testing.T) {
	t.Helper()
	if got := h.panel.notices.target.(*noticeRecorder).notices; len(got) != 0 {
		t.Errorf("canceled preview displayed notices %+v", got)
	}
	if !h.panel.loading.GetUntracked() {
		t.Error("canceled preview changed the list loading state")
	}
}

func TestPreviewSelectionCancelsSupersededRequest(t *testing.T) {
	h := newPreviewHarness(t, false)
	h.panel.actions.showPreview("first")
	first := h.next(t)
	h.panel.actions.showPreview("second")
	second := h.next(t)
	if first.ctx.Err() != context.Canceled {
		t.Fatal("new preview left the superseded request running")
	}
	if second.id != "second" || second.ctx.Err() != nil {
		t.Fatal("new preview did not start a fresh request")
	}
	h.post(t)
	h.assertUnchangedState(t)
	second.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "second"}}
	h.post(t)
	if got := h.panel.preview.GetUntracked(); !got.Active || got.Title != "second" {
		t.Fatalf("latest preview = %+v", got)
	}
}

func TestClearPreviewCancelsPendingRequest(t *testing.T) {
	h := newPreviewHarness(t, false)
	h.panel.preview.Set(presentation.PreviewContent{Active: true, Title: "open"})
	h.panel.actions.showPreview("pending")
	call := h.next(t)
	h.panel.actions.clearPreview()
	if call.ctx.Err() != context.Canceled {
		t.Fatal("closing the preview left its request running")
	}
	h.post(t)
	h.assertUnchangedState(t)
	if got := h.panel.preview.GetUntracked(); got != (presentation.PreviewContent{}) {
		t.Fatalf("canceled request reopened preview: %+v", got)
	}
}

func TestPreviewDisposeCancelsPendingRequest(t *testing.T) {
	h := newPreviewHarness(t, false)
	h.panel.actions.showPreview("pending")
	call := h.next(t)
	h.panel.cx.Dispose()
	if call.ctx.Err() != context.Canceled {
		t.Fatal("disposing the panel left its preview request running")
	}
	h.post(t)
	h.assertUnchangedState(t)
	if got := h.panel.preview.GetUntracked(); got.Active {
		t.Fatalf("disposed panel published preview: %+v", got)
	}
}

func TestHiddenPanelCancelsPendingPreview(t *testing.T) {
	h := newPreviewHarness(t, false)
	h.panel.visible = true
	h.panel.actions.showPreview("pending")
	call := h.next(t)
	h.panel.setVisible(false)
	if call.ctx.Err() != context.Canceled {
		t.Fatal("hiding the panel left its preview request running")
	}
	h.post(t)
	if got := h.panel.notices.target.(*noticeRecorder).notices; len(got) != 0 {
		t.Fatalf("hidden preview displayed notices %+v", got)
	}
	if got := h.panel.preview.GetUntracked(); got.Active {
		t.Fatalf("hidden panel published preview: %+v", got)
	}
}

func TestHiddenPanelDiscardsLatePreview(t *testing.T) {
	for _, active := range []bool{false, true} {
		name := "pending"
		if active {
			name = "open"
		}
		t.Run(name, func(t *testing.T) {
			h := newPreviewHarness(t, true)
			h.panel.visible = true
			if active {
				h.panel.preview.Set(presentation.PreviewContent{Active: true, Title: "open"})
			}
			h.panel.actions.showPreview("pending")
			call := h.next(t)
			h.panel.setVisible(false)
			if got := h.panel.preview.GetUntracked(); got.Active {
				t.Error("hiding the panel kept its preview active")
			}
			call.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "late"}}
			h.post(t)
			if got := h.panel.preview.GetUntracked(); got.Active {
				t.Fatalf("late result activated hidden preview: %+v", got)
			}
		})
	}
}

func TestCanceledPreviewLateResultCannotReplaceLatest(t *testing.T) {
	h := newPreviewHarness(t, true)
	h.panel.actions.showPreview("first")
	first := h.next(t)
	h.panel.actions.showPreview("second")
	second := h.next(t)
	second.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "second"}}
	h.post(t)
	first.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "first"}}
	h.post(t)
	h.assertUnchangedState(t)
	if got := h.panel.preview.GetUntracked(); !got.Active || got.Title != "second" {
		t.Fatalf("late result replaced latest preview: %+v", got)
	}
}

func TestStalePreviewResultKeepsLatestCancellation(t *testing.T) {
	h := newPreviewHarness(t, true)
	h.panel.actions.showPreview("first")
	first := h.next(t)
	h.panel.actions.showPreview("second")
	second := h.next(t)
	first.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "first"}}
	h.post(t)
	h.panel.actions.clearPreview()
	if second.ctx.Err() != context.Canceled {
		t.Fatal("stale callback removed the latest request's cancellation")
	}
	second.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "second"}}
	h.post(t)
	h.assertUnchangedState(t)
	if got := h.panel.preview.GetUntracked(); got.Active {
		t.Fatalf("late result reopened closed preview: %+v", got)
	}
}

func TestCompletedPreviewPublishesAfterContextReleased(t *testing.T) {
	h := newPreviewHarness(t, false)
	h.panel.actions.showPreview("completed")
	call := h.next(t)
	call.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "completed", Text: "body"}}
	select {
	case <-call.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("completed request did not release its context")
	}
	h.post(t)
	h.assertUnchangedState(t)
	if got := h.panel.preview.GetUntracked(); !got.Active || got.Title != "completed" || got.Text != "body" {
		t.Fatalf("completed preview was discarded: %+v", got)
	}
}
