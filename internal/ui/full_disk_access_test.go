package ui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func assertFullDiskAccessNotice(t *testing.T, notice macos.Notice) {
	t.Helper()
	if notice.ID != "full-disk-access-permission" || notice.Kind != macos.NoticeError ||
		notice.Title != i18n.T(i18n.NoticePreviewFailed) ||
		notice.Message != i18n.T(i18n.ErrorFullDiskAccessPermission) || notice.Action == nil {
		t.Fatalf("full disk access notice = %+v", notice)
	}
}

func TestFullDiskAccessListNoticeFollowsRequirementAndVisibility(t *testing.T) {
	p, calls, posts, _ := newLoadingPanel(t)
	recorder := p.notices.target.(*noticeRecorder)
	denied := presentation.HistoryPage{
		Items: []presentation.HistoryItem{{ID: "image", Kind: "files", NeedsFullDiskAccess: true}},
		Total: 3, HasMore: true,
	}
	complete := func(page presentation.HistoryPage) {
		t.Helper()
		call := nextListCall(t, calls)
		call.result <- page
		runHistoryPost(t, posts)
	}
	assertCount := func(want int) {
		t.Helper()
		if got := len(recorder.notices); got != want {
			t.Fatalf("notice count = %d, want %d", got, want)
		}
	}
	p.setVisible(true)
	complete(denied)
	assertCount(1)
	assertFullDiskAccessNotice(t, recorder.notices[0])
	if got := p.items.GetUntracked(); len(got) != 1 || got[0].ID != "image" {
		t.Fatalf("permission hint replaced fallback rows: %+v", got)
	}

	p.reload()
	complete(denied)
	assertCount(1)
	p.handleListEvent("loadMore", nil)
	complete(presentation.HistoryPage{Items: []presentation.HistoryItem{{ID: "text", Kind: "text"}}, Total: 3})
	assertCount(1)
	if !p.fullDiskAccessNotified {
		t.Fatal("text-only appended page reset an earlier image's permission hint")
	}
	p.reload()
	complete(denied)
	assertCount(1)

	p.reload()
	complete(presentation.HistoryPage{Items: []presentation.HistoryItem{{ID: "image", Kind: "files", ImagePath: "/tmp/image.png"}}, Total: 1})
	assertCount(1)
	p.reload()
	complete(denied)
	assertCount(2)
	assertFullDiskAccessNotice(t, recorder.notices[1])

	p.setVisible(false)
	p.setVisible(true)
	complete(denied)
	assertCount(3)
	assertFullDiskAccessNotice(t, recorder.notices[2])
}

func TestFullDiskAccessPreviewNoticeKeepsTextFallbackAndAllowsRetry(t *testing.T) {
	model := &stubHistoryModel{preview: presentation.HistoryPreview{
		Enabled: true, Kind: "files", Title: "file preview", Text: "/tmp/image.png",
		NeedsFullDiskAccess: true,
	}}
	h := newActionsHarness(t, model)
	for attempt := range 2 {
		h.actions.showPreview("image")
		h.waitSettled(t)
		if got := len(h.notices.notices); got != attempt+1 {
			t.Fatalf("attempt %d: notice count = %d", attempt, got)
		}
		assertFullDiskAccessNotice(t, h.notices.notices[attempt])
		if got := h.preview.GetUntracked(); !got.Active || got.Text != model.preview.Text || got.ImagePath != "" {
			t.Fatalf("permission hint discarded text fallback: %+v", got)
		}
	}
}

func TestFullDiskAccessPreviewDoesNotPublishCanceledOrSupersededHints(t *testing.T) {
	for _, action := range []string{"close", "hide", "supersede"} {
		t.Run(action, func(t *testing.T) {
			h := newPreviewHarness(t, true)
			h.panel.visible = true
			h.panel.actions.showPreview("image")
			first := h.next(t)
			switch action {
			case "close":
				h.panel.actions.clearPreview()
			case "hide":
				h.panel.setVisible(false)
			case "supersede":
				h.panel.actions.showPreview("text")
				second := h.next(t)
				second.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, Title: "latest"}}
				h.post(t)
			}
			first.result <- previewResult{content: presentation.HistoryPreview{Enabled: true, NeedsFullDiskAccess: true}}
			h.post(t)
			if got := h.panel.notices.target.(*noticeRecorder).notices; len(got) != 0 {
				t.Fatalf("late preview displayed permission hint: %+v", got)
			}
			preview := h.panel.preview.GetUntracked()
			if action == "supersede" {
				if !preview.Active || preview.Title != "latest" {
					t.Fatalf("late preview replaced latest content: %+v", preview)
				}
			} else if preview.Active {
				t.Fatalf("late preview reopened canceled content: %+v", preview)
			}
		})
	}
}

func TestFullDiskAccessListDoesNotPublishCanceledOrSupersededHints(t *testing.T) {
	for _, action := range []string{"hide", "supersede"} {
		t.Run(action, func(t *testing.T) {
			p, calls, posts, _ := newLoadingPanel(t)
			p.setVisible(true)
			first := nextListCall(t, calls)
			first.result <- presentation.HistoryPage{Items: []presentation.HistoryItem{{ID: "image", NeedsFullDiskAccess: true}}, Total: 1}
			// Wait until the successful result is queued, then invalidate it.
			select {
			case <-first.ctx.Done():
			case <-time.After(2 * time.Second):
				t.Fatal("completed list did not release its context")
			}
			if action == "hide" {
				p.setVisible(false)
			} else {
				p.reload()
				second := nextListCall(t, calls)
				second.result <- presentation.HistoryPage{Items: []presentation.HistoryItem{{ID: "latest"}}, Total: 1}
			}
			runHistoryPost(t, posts)
			if action == "supersede" {
				runHistoryPost(t, posts)
			}
			if got := p.notices.target.(*noticeRecorder).notices; len(got) != 0 {
				t.Fatalf("late list displayed permission hint: %+v", got)
			}
			if p.fullDiskAccessNotified {
				t.Fatal("discarded list changed permission notification state")
			}
		})
	}
}
