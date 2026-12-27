package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

const hotKeyRegistrationTimeout = 5 * time.Second

// hotKeySet owns the configurable global shortcuts on the NSGo graph.
type hotKeySet struct {
	app            *core.Scope
	ctx            context.Context
	store          *settings.Store
	openClipboard  string
	openPreference string
	togglePanel    func()
	openSettings   func()
	db             *database.DB
	onItem         func(id string)

	owner     *core.Scope
	pending   *hotKeyRequest
	suspended bool
	closed    bool
}

type hotKeyRequest struct {
	ctx     context.Context
	changed string
	done    func(error)
}

func newHotKeySet(app *core.Scope, store *settings.Store) *hotKeySet {
	keys := &hotKeySet{app: app, store: store}
	keys.applyStored()
	if app != nil {
		keys.ctx = app.Context()
		app.Cleanup(func() {
			keys.closed = true
			keys.cancelPending(context.Canceled)
			keys.owner = nil
		})
	}
	return keys
}

func (k *hotKeySet) applyStored() {
	k.openClipboard, k.openPreference = panelHotKey, "alt+x"
	if k.store != nil {
		snapshot := k.store.Snapshot().Shortcuts
		// A disabled or empty binding disables the hotkey rather than restoring a default.
		k.openClipboard = strings.ToLower(snapshot.OpenClipboard.ActiveKey())
		k.openPreference = strings.ToLower(snapshot.OpenPreference.ActiveKey())
	}
	if custom := os.Getenv("ECOPASTE_HOTKEY"); custom != "" {
		k.openClipboard = strings.ToLower(custom)
	}
}

// reload waits on a worker; graph callers use reloadAsync so platform replies
// can reach the graph while a registration is pending.
// setItemSource connects per-item shortcuts once the clipboard database and
// item paste action exist.
func (k *hotKeySet) setItemSource(db *database.DB, onItem func(id string)) {
	k.db = db
	k.onItem = onItem
}

func (k *hotKeySet) reload() error { return k.reloadChanged("") }

func (k *hotKeySet) reloadChanged(changed string) error {
	ctx, cancel := context.WithTimeout(k.ctx, hotKeyRegistrationTimeout)
	defer cancel()
	err := k.reloadContext(ctx, changed)
	logHotKeyError(err)
	return err
}

func (k *hotKeySet) reloadContext(ctx context.Context, changed string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	request := &hotKeyRequest{ctx: ctx, changed: changed, done: func(err error) { done <- err }}
	k.app.Post(func() { k.register(request) })
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		k.app.Post(func() {
			if k.pending == request {
				k.cancelPending(ctx.Err())
				k.release()
			}
		})
		return ctx.Err()
	case <-k.ctx.Done():
		return k.ctx.Err()
	}
}

func (k *hotKeySet) reloadAsync() {
	k.register(&hotKeyRequest{ctx: k.ctx, done: logHotKeyError})
}

func logHotKeyError(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("register global shortcuts", "module", "app.hotkey", "error", err)
	}
}

func (k *hotKeySet) shortcuts() (string, string) {
	return k.openClipboard, k.openPreference
}

// suspend runs on the graph, as the recorder's events do. A submitted edit
// registers temporarily to check its result, then releases again until the
// recorder accepts the edit or ends the capture.
func (k *hotKeySet) suspend(suspended bool) {
	if k.closed || k.suspended == suspended {
		return
	}
	k.suspended = suspended
	if suspended {
		k.cancelPending(context.Canceled)
		k.release()
		return
	}
	k.reloadAsync()
}

func (k *hotKeySet) cancelPending(err error) {
	request := k.pending
	k.pending = nil
	if request != nil && request.done != nil {
		request.done(err)
	}
}

func (k *hotKeySet) release() {
	if k.owner != nil {
		owner := k.owner
		k.owner = nil
		owner.Dispose()
	}
}
