package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

// progressNotice is the handle a progress task settles. Production uses the
// native operation handle; tests substitute a recorder.
type progressNotice interface {
	Update(macos.Notice)
	Dismiss()
}

// showProgressNotice keeps the native notice creation replaceable in worker
// tests without an AppKit loop, like showNotice does for one-shot notices.
var showProgressNotice = func(notice macos.Notice) progressNotice {
	return showNotice(notice)
}

// progressTask describes one action that runs behind a loading notice. The
// helper owns the bounded context, cancellation handling and the hand-off to
// the graph, so every caller settles its notice the same way.
type progressTask[T any] struct {
	NoticeID string
	Loading  i18n.Key
	Failure  i18n.Key
	Action   string
	Module   string
	// Timeout bounds the work when positive; zero keeps the parent deadline.
	Timeout time.Duration
	Work    func(context.Context) (T, error)
	// Finish runs on the graph's goroutine after Work succeeded.
	Finish func(notice progressNotice, result T)
}

// progressAction is runProgress for work that reports no result.
type progressAction struct {
	NoticeID string
	Loading  i18n.Key
	Failure  i18n.Key
	Action   string
	Module   string
	Timeout  time.Duration
	Work     func(context.Context) error
	Finish   func(notice progressNotice)
}

func runProgressAction(app *core.Scope, parent context.Context, action progressAction) {
	runProgress(app, parent, progressTask[struct{}]{
		NoticeID: action.NoticeID,
		Loading:  action.Loading,
		Failure:  action.Failure,
		Action:   action.Action,
		Module:   action.Module,
		Timeout:  action.Timeout,
		Work: func(ctx context.Context) (struct{}, error) {
			return struct{}{}, action.Work(ctx)
		},
		Finish: func(notice progressNotice, _ struct{}) {
			action.Finish(notice)
		},
	})
}

// runProgress keeps a loading notice visible while Work runs off the graph.
// A canceled or already ended app drops the notice without publishing; a
// failure logs once and becomes the shared error notice; a success hands its
// result to Finish on the graph.
func runProgress[T any](app *core.Scope, parent context.Context, task progressTask[T]) {
	if app == nil || parent == nil || parent.Err() != nil {
		return
	}
	notice := showProgressNotice(macos.Notice{ID: task.NoticeID, Kind: macos.NoticeLoading, Title: i18n.T(task.Loading)})
	go func() {
		ctx := parent
		if task.Timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(parent, task.Timeout)
			defer cancel()
		}
		result, err := task.Work(ctx)
		if parent.Err() != nil || errors.Is(err, context.Canceled) {
			notice.Dismiss()
			return
		}
		if err != nil {
			slog.Error(task.Action, "module", task.Module, "error", err)
		}
		app.Post(func() {
			if parent.Err() != nil {
				notice.Dismiss()
				return
			}
			if err != nil {
				notice.Update(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(task.Failure), Message: err.Error()})
				return
			}
			task.Finish(notice, result)
		})
	}()
}
