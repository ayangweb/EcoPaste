package ui

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// itemActions runs row actions off the main thread and publishes their results
// into the owning panel's feedback, preview and list state.
type itemActions struct {
	cx            *core.Scope
	ctx           context.Context
	model         HistoryModel
	ref           *core.Ref
	notices       *windowNotices
	loading       *core.Signal[bool]
	preview       *core.Signal[presentation.PreviewContent]
	previewSeq    atomic.Int64
	previewCancel context.CancelFunc
	edit          *core.Signal[presentation.EditContent]
	editSeq       atomic.Int64
	editCancel    context.CancelFunc
	pinned        *bool
	hide          func()
	reload        func()
	schedule      func(time.Duration, func())
}

func (a *itemActions) copy(id string, forcePlain bool) {
	if id == "" || a.model == nil {
		return
	}
	ctx := a.ctx
	go func() {
		copyAction := a.model.Copy
		if forcePlain {
			copyAction = a.model.CopyPlain
		}
		hideAfter, err := copyAction(ctx, id)
		a.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.reportError(i18n.NoticeCopyFailed, err)
				return
			}
			if presentation.HideAfterAction(*a.pinned, hideAfter) && a.hide != nil {
				a.hide()
				return
			}
			a.notices.success(i18n.NoticeCopied)
		})
	}()
}

func (a *itemActions) activate(id string) {
	if a.model == nil {
		return
	}
	a.activateWith(id, i18n.NoticePasteFailed, a.model.Activate)
}

func (a *itemActions) activatePlain(id string) {
	if a.model == nil {
		return
	}
	a.activateWith(id, i18n.NoticePasteFailed, a.model.ActivatePlain)
}

func (a *itemActions) activateSingleClick(id string) {
	if a.model == nil {
		return
	}
	a.activateWith(id, a.clickFailureTitle(), a.model.ActivateSingleClick)
}

func (a *itemActions) activateDoubleClick(id string) {
	if a.model == nil {
		return
	}
	a.activateWith(id, a.clickFailureTitle(), a.model.ActivateDoubleClick)
}

func (a *itemActions) clickFailureTitle() i18n.Key {
	if a.model.PanelOptions().Behavior.Paste {
		return i18n.NoticePasteFailed
	}
	return i18n.NoticeCopyFailed
}

func (a *itemActions) activateWith(id string, failure i18n.Key, action func(context.Context, string) (bool, bool, error)) {
	if id == "" || a.model == nil {
		return
	}
	ctx := a.ctx
	go func() {
		paste, hideAfter, err := action(ctx, id)
		a.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.reportError(failure, err)
				return
			}
			if presentation.HideAfterAction(*a.pinned, hideAfter) && a.hide != nil {
				a.hide()
			}
			if paste {
				a.sendPaste()
			}
		})
	}()
}

func (a *itemActions) sendPaste() {
	ctx := a.ctx
	if *a.pinned {
		a.ref.Command("resignKey", nil)
	}
	a.after(70*time.Millisecond, func() {
		if ctx.Err() != nil {
			return
		}
		if err := a.model.SendPaste(); err != nil {
			a.reportError(i18n.NoticePasteFailed, err)
			return
		}
		if *a.pinned {
			a.after(50*time.Millisecond, func() {
				a.ref.Command("makeKey", nil)
			})
		}
	})
	return
}

func (a *itemActions) after(delay time.Duration, fn func()) {
	if a.schedule != nil {
		a.schedule(delay, fn)
		return
	}
	a.cx.AfterFunc(delay, fn)
}

// run performs one item action. Actions that change the list ask for a
// reload once they succeed.
func (a *itemActions) run(id string, reloadAfter bool, failure i18n.Key, run func(context.Context, string) error) {
	if id == "" || a.model == nil {
		return
	}
	ctx := a.ctx
	go func() {
		err := run(ctx, id)
		a.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.reportError(failure, err)
				return
			}
			if reloadAfter {
				a.reload()
			}
		})
	}()
}

func (a *itemActions) showPreview(id string) {
	if id == "" || a.model == nil {
		return
	}
	// Keep the sequence guard for models that return after cancellation.
	a.cancelPreviewRequest()
	seq := a.previewSeq.Load()
	ctx, cancel := context.WithCancel(a.ctx)
	a.previewCancel = cancel
	go func() {
		defer cancel()
		content, err := a.model.Preview(ctx, id)
		a.cx.Post(func() {
			if a.ctx.Err() != nil || a.previewSeq.Load() != seq {
				return
			}
			a.previewCancel = nil
			if err != nil {
				a.reportError(i18n.NoticePreviewFailed, err)
				return
			}
			if !content.Enabled {
				return
			}
			if content.NeedsFullDiskAccess {
				a.notices.fullDiskAccessRequired()
			}
			a.preview.Set(presentation.PreviewContent{
				Active:     true,
				Kind:       content.Kind,
				Title:      content.Title,
				Meta:       content.Meta,
				Text:       content.Text,
				RichText:   content.RichText,
				RichFormat: content.RichFormat,
				ImagePath:  content.ImagePath,
				FileList:   content.FileList,
			})
		})
	}()
}

// showEdit loads the editor's starting text for one text row. Like preview,
// it closes the other surface and guards against late responses.
func (a *itemActions) showEdit(id string) {
	if id == "" || a.model == nil {
		return
	}
	a.cancelEditRequest()
	seq := a.editSeq.Load()
	ctx, cancel := context.WithCancel(a.ctx)
	a.editCancel = cancel
	go func() {
		defer cancel()
		content, err := a.model.EditContent(ctx, id)
		a.cx.Post(func() {
			if a.ctx.Err() != nil || a.editSeq.Load() != seq {
				return
			}
			a.editCancel = nil
			if err != nil {
				a.reportError(i18n.NoticeEditOpenFailed, err)
				return
			}
			a.cancelPreviewRequest()
			a.preview.Set(presentation.PreviewContent{})
			a.edit.Set(presentation.EditContent{
				Active: true,
				ID:     content.ID,
				Text:   content.Text,
				Rich:   content.Rich,
			})
		})
	}()
}

// clearEdit closes the editor and invalidates any in-flight open request so a
// late response cannot reopen a dismissed popover.
func (a *itemActions) clearEdit() {
	a.cancelEditRequest()
	a.edit.Set(presentation.EditContent{})
}

func (a *itemActions) cancelEditRequest() {
	a.editSeq.Add(1)
	if a.editCancel != nil {
		a.editCancel()
		a.editCancel = nil
	}
}

// clearPreview closes the preview and invalidates any in-flight preview
// request so a late response cannot reopen a dismissed popover.
func (a *itemActions) clearPreview() {
	a.cancelPreviewRequest()
	a.preview.Set(presentation.PreviewContent{})
}

func (a *itemActions) cancelPreviewRequest() {
	a.previewSeq.Add(1)
	if a.previewCancel != nil {
		a.previewCancel()
		a.previewCancel = nil
	}
}

// reportError keeps permission recovery beside the failure that requires it.
func (a *itemActions) reportError(title i18n.Key, err error) {
	if err == nil || a.ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return
	}
	logHistoryFailure("item action", err)
	a.loading.Set(false)
	if a.model.NeedsAccessibility(err) {
		a.notices.permissions = a.model
		a.notices.failureWithAction("accessibility-permission", i18n.NoticePasteFailed, err,
			a.notices.permissionAction(core.PermissionAccessibility))
		return
	}
	a.notices.failure(title, err)
}

func logHistoryFailure(action string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("history operation failed", "module", "ui.history", "action", action, "error", err)
}
