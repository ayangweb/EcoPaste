//go:build windows || linux

package desktopapp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/pluginservice"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	"github.com/nsgo-dev/nsgo/core"
)

const maxPendingPluginNotices = 16

// desktopPluginNotifier turns plugin notices into system notifications through
// the NSGo app scope. Notices that arrive before the app scope exists are kept
// briefly and delivered once it attaches.
type desktopPluginNotifier struct {
	mu      sync.Mutex
	scope   *core.Scope
	ctx     context.Context
	pending []pendingPluginNotice
	seq     atomic.Uint64
}

type pendingPluginNotice struct {
	pluginID string
	notice   pluginapi.NotifyParams
}

func (n *desktopPluginNotifier) setScope(app *core.Scope) {
	if n == nil || app == nil {
		return
	}
	n.mu.Lock()
	n.scope = app
	n.ctx = app.Context()
	pending := n.pending
	n.pending = nil
	n.mu.Unlock()
	for _, item := range pending {
		n.deliver(item.pluginID, item.notice)
	}
}

func (n *desktopPluginNotifier) notify(pluginID string, notice pluginapi.NotifyParams) {
	if n == nil {
		return
	}
	n.mu.Lock()
	hasScope := n.scope != nil
	if !hasScope {
		if len(n.pending) < maxPendingPluginNotices {
			n.pending = append(n.pending, pendingPluginNotice{pluginID: pluginID, notice: notice})
		}
		n.mu.Unlock()
		return
	}
	n.mu.Unlock()
	n.deliver(pluginID, notice)
}

func (n *desktopPluginNotifier) deliver(pluginID string, notice pluginapi.NotifyParams) {
	n.mu.Lock()
	scope := n.scope
	ctx := n.ctx
	n.mu.Unlock()
	if scope == nil || (ctx != nil && ctx.Err() != nil) {
		return
	}
	title := strings.TrimSpace(notice.Title)
	if title == "" {
		title = "EcoPaste"
	}
	id := fmt.Sprintf("plugin:%s:%d", pluginID, n.seq.Add(1))
	body := notice.Message
	scope.Post(func() {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		if err := scope.ShowNotification(core.Notification{ID: id, Title: title, Body: body}, nil); err != nil {
			slog.Warn("show plugin notification", "module", "desktopapp.plugins", "plugin", pluginID, "error", err)
		}
	})
}

func newDesktopPluginService(
	paths *storage.Paths,
	db *database.DB,
	images *storage.ImageStore,
	clipboardService *clipboard.Service,
	signal func(),
	notifier *desktopPluginNotifier,
) *pluginservice.Service {
	service := pluginservice.New(pluginservice.Options{
		Paths:       paths,
		DB:          db,
		Images:      images,
		Clipboard:   clipboardService,
		Signal:      signal,
		Notify:      notifier.notify,
		HostVersion: core.App().Version,
	})
	return service
}

// startDesktopPluginService loads installed plugins and starts OCR indexing.
// Desktop hosts call it once the app scope exists, and on Linux after the
// clipboard runtime has been bound so startup writes have a pasteboard.
func startDesktopPluginService(service *pluginservice.Service) {
	if service == nil {
		return
	}
	if err := service.Start(context.Background()); err != nil {
		slog.Warn("start plugins", "module", "desktopapp.plugins", "error", err)
	}
}
