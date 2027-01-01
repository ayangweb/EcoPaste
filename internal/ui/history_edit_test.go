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

func TestItemActionsShowEditPublishesState(t *testing.T) {
	model := &stubHistoryModel{editContent: presentation.EditContent{
		ID: "one", Text: "edited body", Rich: true,
	}}
	h := newActionsHarness(t, model)
	h.preview.Set(presentation.PreviewContent{Active: true, Title: "open"})
	h.actions.showEdit("one")
	h.waitSettled(t)
	content := h.edit.GetUntracked()
	if !content.Active || content.ID != "one" || content.Text != "edited body" || !content.Rich {
		t.Fatalf("edit state = %+v", content)
	}
	if preview := h.preview.GetUntracked(); preview.Active {
		t.Fatalf("preview stayed open alongside the editor: %+v", preview)
	}
	if len(h.notices.notices) != 0 {
		t.Fatalf("notices = %+v, want none", h.notices.notices)
	}
}

func TestItemActionsShowEditReportsFailure(t *testing.T) {
	model := &stubHistoryModel{editErr: errors.New("database locked")}
	h := newActionsHarness(t, model)
	h.actions.showEdit("one")
	h.waitError(t, "database locked")
	notices := h.notices.notices
	if len(notices) != 1 || notices[0].Kind != macos.NoticeError || notices[0].Title != i18n.T(i18n.NoticeEditOpenFailed) {
		t.Fatalf("notices = %+v", notices)
	}
	if content := h.edit.GetUntracked(); content.Active {
		t.Fatalf("failed open published editor state %+v", content)
	}
}

type gatedEditModel struct {
	HistoryModel
	started chan string
	result  chan editResult
}

type editResult struct {
	content presentation.EditContent
	err     error
}

func (m *gatedEditModel) NeedsAccessibility(error) bool { return false }

func (m *gatedEditModel) EditContent(ctx context.Context, id string) (presentation.EditContent, error) {
	m.started <- id
	select {
	case out := <-m.result:
		return out.content, out.err
	case <-ctx.Done():
		return presentation.EditContent{}, ctx.Err()
	}
}

func TestItemActionsClearEditDropsLateResponse(t *testing.T) {
	model := &gatedEditModel{started: make(chan string, 2), result: make(chan editResult, 2)}
	h := newActionsHarness(t, model)
	h.actions.showEdit("one")
	select {
	case id := <-model.started:
		if id != "one" {
			t.Fatalf("requested %q, want one", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("edit request did not start")
	}
	h.actions.clearEdit()
	h.waitSettled(t)
	if content := h.edit.GetUntracked(); content.Active {
		t.Fatalf("late response reopened editor: %+v", content)
	}
	if len(h.notices.notices) != 0 {
		t.Fatalf("late response displayed notices %+v", h.notices.notices)
	}
	// The canceled request reports context.Canceled to the store, which a
	// later late result must also never surface.
	model.result <- editResult{content: presentation.EditContent{ID: "stale", Text: "stale"}}
}

// editPanelModel adds the panel wiring newHistoryPanel needs beyond the
// action-level stub.
type editPanelModel struct {
	stubHistoryModel
}

func (*editPanelModel) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
}

func newEditPanelHarness(t *testing.T, model *editPanelModel) (*historyPanel, chan func(), *noticeRecorder) {
	t.Helper()
	posts := make(chan func(), 16)
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	t.Cleanup(cx.Dispose)
	p := newHistoryPanel(cx, model, nil)
	recorder := captureWindowNotices(p.notices)
	return p, posts, recorder
}

func TestPanelSaveEditStoresTextAndClearsEditor(t *testing.T) {
	model := &editPanelModel{}
	p, posts, recorder := newEditPanelHarness(t, model)
	p.edit.Set(presentation.EditContent{Active: true, ID: "one", Text: "old"})
	p.handleEvent("saveEdit", presentation.EditSave{ID: "one", Text: "new body"})

	select {
	case fn := <-posts:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("save edit posted no result")
	}
	if model.editedID != "one" || model.editedText != "new body" {
		t.Fatalf("saved edit = (%q, %q)", model.editedID, model.editedText)
	}
	if content := p.edit.GetUntracked(); content.Active || content.ID != "" || content.Text != "" {
		t.Fatalf("editor state after save = %+v", content)
	}
	if len(recorder.notices) != 1 || recorder.notices[0].Kind != macos.NoticeSuccess ||
		recorder.notices[0].Title != i18n.T(i18n.NoticeEditSaved) {
		t.Fatalf("notices = %+v", recorder.notices)
	}
}

func TestPanelSaveEditFailureKeepsEditorOpen(t *testing.T) {
	model := &editPanelModel{stubHistoryModel: stubHistoryModel{saveEditErr: errors.New("disk full")}}
	p, posts, recorder := newEditPanelHarness(t, model)
	p.edit.Set(presentation.EditContent{Active: true, ID: "one", Text: "draft"})
	p.handleEvent("saveEdit", presentation.EditSave{ID: "one", Text: "draft"})

	select {
	case fn := <-posts:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("failed save posted no result")
	}
	if content := p.edit.GetUntracked(); !content.Active || content.ID != "one" || content.Text != "draft" {
		t.Fatalf("failed save discarded editor state: %+v", content)
	}
	if len(recorder.notices) != 1 || recorder.notices[0].Kind != macos.NoticeError ||
		recorder.notices[0].Title != i18n.T(i18n.NoticeEditSaveFailed) || recorder.notices[0].Message != "disk full" {
		t.Fatalf("notices = %+v", recorder.notices)
	}
}

func TestPanelCancelEditClearsEditor(t *testing.T) {
	model := &editPanelModel{}
	p, _, _ := newEditPanelHarness(t, model)
	p.edit.Set(presentation.EditContent{Active: true, ID: "one", Text: "draft"})
	p.handleEvent("cancelEdit", nil)
	if content := p.edit.GetUntracked(); content.Active || content.ID != "" || content.Text != "" {
		t.Fatalf("editor state after cancel = %+v", content)
	}
}

func TestPanelHidesClearsEditor(t *testing.T) {
	model := &editPanelModel{}
	p, _, _ := newEditPanelHarness(t, model)
	p.visible = true
	p.edit.Set(presentation.EditContent{Active: true, ID: "one", Text: "draft"})
	p.setVisible(false)
	if content := p.edit.GetUntracked(); content.Active || content.ID != "" {
		t.Fatalf("editor state after hide = %+v", content)
	}
}
