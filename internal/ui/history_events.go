package ui

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

var historyRowEvents = map[string]func(*historyPanel, any){
	"toggleFavorite":   toggleRowFavorite,
	"togglePinned":     toggleRowPinned,
	"delete":           deleteRow,
	"preview":          previewRow,
	"previewSelection": previewSelection,
	"hidePreview":      hideRowPreview,
	"open":             openRow,
	"reveal":           revealRow,
	"saveImage":        saveRowImage,
	"saveNote":         saveRowNote,
	"setItemShortcut":  changeRowShortcut,
	"moveGroup":        moveRowGroup,
}

var historyGroupEvents = map[string]func(*historyPanel, any){
	"createGroup":  createGroup,
	"renameGroup":  renameGroup,
	"deleteGroup":  deleteGroup,
	"clearHistory": clearHistory,
}

func toggleRowFavorite(p *historyPanel, data any) {
	p.actions.run(p.actionID(data), true, i18n.NoticeFavoriteFailed, func(ctx context.Context, id string) error {
		_, err := p.model.ToggleFavorite(ctx, id)
		return err
	})
}

func toggleRowPinned(p *historyPanel, data any) {
	p.actions.run(p.actionID(data), true, i18n.NoticePinFailed, func(ctx context.Context, id string) error {
		_, err := p.model.TogglePinned(ctx, id)
		return err
	})
}

func deleteRow(p *historyPanel, data any) {
	id := p.actionID(data)
	if id == "" {
		return
	}
	p.runTask("delete history item", i18n.NoticeDeleteFailed, func(ctx context.Context) error {
		return p.model.Delete(ctx, id)
	}, func() {
		if p.selectedID == id {
			p.selectedID = ""
		}
		p.reload()
	})
}

func previewRow(p *historyPanel, data any) {
	if p.preview.GetUntracked().Active {
		p.actions.clearPreview()
		return
	}
	p.actions.showPreview(p.actionID(data))
}

// previewSelection refreshes an open preview after keyboard navigation moved
// the selection, without toggling it closed.
func previewSelection(p *historyPanel, data any) {
	p.actions.showPreview(p.actionID(data))
}

func hideRowPreview(p *historyPanel, _ any) {
	p.actions.clearPreview()
}

func openRow(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, i18n.NoticeOpenFailed, p.model.Open)
	}
}

func revealRow(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, i18n.NoticeRevealFailed, p.model.Reveal)
	}
}

func saveRowImage(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, i18n.NoticeImageSaveFailed, p.model.SaveImage)
	}
}

func saveRowNote(p *historyPanel, data any) {
	payload, ok := data.(presentation.NoteSave)
	if !ok || payload.ID == "" {
		return
	}
	p.runTask("save history note", i18n.NoticeNoteSaveFailed, func(ctx context.Context) error {
		return p.model.SaveNote(ctx, payload.ID, payload.Text)
	}, func() {
		p.reload()
		p.notices.success(i18n.NoticeNoteSaved)
	})
}

func changeRowShortcut(p *historyPanel, data any) {
	change, ok := data.(presentation.ItemShortcutChange)
	if !ok || change.ID == "" || p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		value, err := p.model.SetShortcut(ctx, change.ID, change.Value)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("set item shortcut", err)
				p.ref.Command("itemShortcutRejected", presentation.ItemShortcutResult{ID: change.ID, Error: err.Error()})
				p.notices.failure(i18n.NoticeShortcutFailed, err)
				return
			}
			p.ref.Command("itemShortcutAccepted", presentation.ItemShortcutResult{ID: change.ID, Value: value})
			if value == "" {
				p.notices.success(i18n.NoticeShortcutCleared)
			} else {
				p.notices.success(i18n.NoticeShortcutSaved)
			}
			p.reload()
		})
	}()
}

func moveRowGroup(p *historyPanel, data any) {
	groupID, _ := data.(string)
	p.actions.run(p.selectedID, true, i18n.NoticeGroupMoveFailed, func(ctx context.Context, id string) error {
		return p.model.MoveToGroup(ctx, id, groupID)
	})
}

func createGroup(p *historyPanel, data any) {
	name, _ := data.(string)
	if name == "" {
		return
	}
	created := false
	p.runTask("create group", i18n.NoticeGroupCreateFailed, func(ctx context.Context) error {
		group, err := p.model.CreateGroup(ctx, name)
		created = group != nil
		return err
	}, func() {
		if !created {
			return
		}
		// Creating a group refreshes the group list without leaving the
		// group the user is currently viewing.
		p.loadGroups("", false)
		p.notices.success(i18n.NoticeGroupCreated)
	})
}

func renameGroup(p *historyPanel, data any) {
	payload, ok := data.(presentation.GroupRename)
	if !ok || payload.ID == "" || payload.Name == "" {
		return
	}
	renamed := false
	p.runTask("rename group", i18n.NoticeGroupRenameFailed, func(ctx context.Context) error {
		result, err := p.model.RenameGroup(ctx, payload.ID, payload.Name)
		renamed = result
		return err
	}, func() {
		if renamed {
			// Refresh names without touching the current collection; renaming
			// a group must not select it.
			p.loadGroups("", false)
			p.notices.success(i18n.NoticeGroupRenamed)
		}
	})
}

func deleteGroup(p *historyPanel, data any) {
	id, _ := data.(string)
	if id == "" {
		return
	}
	deleted := false
	p.runTask("delete group", i18n.NoticeGroupDeleteFailed, func(ctx context.Context) error {
		result, err := p.model.DeleteGroup(ctx, id)
		deleted = result
		return err
	}, func() {
		if !deleted {
			return
		}
		if p.groupID == id {
			p.groupID = ""
			p.group.Set("")
			p.loadGroups("", true)
		} else {
			p.loadGroups("", false)
		}
		p.notices.success(i18n.NoticeGroupDeleted)
	})
}

func clearHistory(p *historyPanel, _ any) {
	p.runTask("clear history", i18n.NoticeHistoryClearFailed, func(ctx context.Context) error {
		return p.model.ClearHistory(ctx)
	}, func() {
		p.selectedID = ""
		p.reload()
	})
}

// runTask performs one history mutation off the main thread and applies its
// success callback on the graph goroutine. Cancellation is dropped without
// feedback, and failures share the same logging and notice path.
func (p *historyPanel) runTask(action string, failure i18n.Key, run func(context.Context) error, done func()) {
	if p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		err := run(ctx)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure(action, err)
				p.notices.failure(failure, err)
				return
			}
			done()
		})
	}()
}
