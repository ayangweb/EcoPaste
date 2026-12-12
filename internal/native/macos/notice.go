//go:build darwin

package macos

import (
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

// NoticeKind describes the result of an operation, independently of its look.
type NoticeKind uint8

const (
	NoticeInfo NoticeKind = iota
	NoticeSuccess
	NoticeError
	NoticeWarning
	NoticeLoading
)

// Notice is lightweight feedback. A stable ID identifies an operation separately
// from its content. ShowNotice shares IDs across entry points; window commands
// keep IDs local to their owner. Identical feedback only renews its lifetime.
// Duration overrides the default; a negative value is sticky.
// Loading stays until updated or programmatically dismissed; it has no user
// close action while the operation is running.
type Notice struct {
	ID       string
	Kind     NoticeKind
	Title    string
	Message  string
	Duration time.Duration
	Action   *NoticeAction
}

// NoticeHandle belongs to one invocation. Showing the same ID again supersedes
// the old handle, so a late response cannot replace the newer operation.
// Its methods may be called from workers; AppKit owns all mutable state.
type NoticeHandle struct {
	host       *noticeHost
	id         uint64
	logicalID  string
	invocation uint64
	epoch      uint64
	active     bool
}

var noticeOperationHandles = map[string]*NoticeHandle{}

// ShowNotice shows feedback in the current EcoPaste window or a nonactivating
// HUD when the app has no visible window. An explicit ID keeps its existing
// visible owner across entry points. It never changes keyboard focus.
func ShowNotice(n Notice) *NoticeHandle {
	var handle *NoticeHandle
	onMain(func() {
		now := time.Now()
		handle = noticeOperationHost(n.ID, now).show(n, now)
		if n.ID != "" && handle.active {
			noticeOperationHandles[n.ID] = handle
		}
	})
	return handle
}

func noticeOperationHost(id string, now time.Time) *noticeHost {
	previous := noticeOperationHandles[id]
	if previous == nil {
		return currentNoticeHost()
	}
	if host := previous.host; host != nil && !host.closed {
		if record, ok := host.manager.Get(previous.id); ok && record.handle == previous {
			if host.window() == 0 || host.visible() {
				return host
			}
			// A relocated public operation has only one presentation, even when
			// its original window is shown again before the source exit finishes.
			record.retired = true
			host.detach(previous, now)
		}
	}
	previous.active = false
	forgetNoticeOperation(previous)
	return currentNoticeHost()
}

func forgetNoticeOperation(handle *NoticeHandle) {
	if handle != nil && noticeOperationHandles[handle.logicalID] == handle {
		delete(noticeOperationHandles, handle.logicalID)
	}
}

// Update replaces this operation's content in place. An explicitly dismissed
// notice stays dismissed, including when its background operation finishes.
func (h *NoticeHandle) Update(n Notice) {
	if h == nil {
		return
	}
	onMain(func() {
		if !h.active || h.epoch != noticeEpoch {
			return
		}
		n.ID = h.logicalID
		now := time.Now()
		if h.host == nil || (h.host.window() != 0 && !h.host.visible()) {
			if h.host != nil {
				if noticeOperationHandles[h.logicalID] == h {
					if record, ok := h.host.manager.Get(h.id); ok && record.handle == h {
						record.retired = true
					}
				}
				h.host.detach(h, now)
			}
			fallbackNoticeHost().adopt(h, n, now)
			return
		}
		h.host.update(h, n, now)
	})
}

// Dismiss closes feedback programmatically, including loading feedback after
// cancellation or when a native dialog takes over. It does not cancel the job.
func (h *NoticeHandle) Dismiss() {
	if h == nil {
		return
	}
	onMain(func() {
		if !h.active || h.epoch != noticeEpoch {
			return
		}
		if h.host != nil {
			h.host.dismiss(h.id, time.Now())
		} else {
			forgetNoticeOperation(h)
		}
		h.active = false
	})
}

// CloseNotices releases every message surface, including the windowless HUD.
func CloseNotices() {
	onMain(func() {
		noticeEpoch++
		clear(noticeOperationHandles)
		for host := range noticeHosts {
			host.close(false)
		}
		if noticeHUD != 0 {
			noticeHUD.Send(sel("close"))
			noticeHUD.Send(sel("release"))
			noticeHUD = 0
		}
		noticeHUDHost = nil
		resetNoticeHUDScreen()
		stopNoticeTimer()
		stopNoticeObservers()
	})
}

func normalizedNotice(n Notice) Notice {
	if n.Kind > NoticeLoading {
		n.Kind = NoticeInfo
	}
	n.Title = strings.TrimSpace(n.Title)
	n.Message = strings.TrimSpace(n.Message)
	if n.Action != nil && (n.Action.label == "" || n.Action.perform == nil) {
		n.Action = nil
	}
	if n.Title == "" {
		n.Title = noticeKindTitle(n.Kind)
	}
	return n
}

func sameNoticePresentation(a, b Notice) bool {
	if a.Kind != b.Kind || a.Title != b.Title || a.Message != b.Message {
		return false
	}
	actionA, actionB := noticeHasAction(a), noticeHasAction(b)
	return actionA == actionB && (!actionA || a.Action.label == b.Action.label)
}

func noticeKindTitle(kind NoticeKind) string {
	key := i18n.NoticeInfo
	switch kind {
	case NoticeSuccess:
		key = i18n.NoticeSuccess
	case NoticeError:
		key = i18n.NoticeError
	case NoticeWarning:
		key = i18n.NoticeWarning
	case NoticeLoading:
		key = i18n.NoticeLoading
	}
	return i18n.T(key)
}

func noticeDuration(n Notice) time.Duration {
	if n.Kind == NoticeLoading || n.Duration < 0 {
		return 0
	}
	if n.Duration > 0 {
		return n.Duration
	}
	if n.Kind == NoticeError || n.Kind == NoticeWarning {
		return 8 * time.Second
	}
	return 4 * time.Second
}

func noticePriority(n Notice) toast.Priority {
	if n.Kind == NoticeError || n.Kind == NoticeWarning || n.Kind == NoticeLoading {
		return toast.PriorityHigh
	}
	return toast.PriorityNormal
}

func currentNoticeHost() *noticeHost {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	for _, name := range []string{"keyWindow", "mainWindow"} {
		if name == "mainWindow" && !send[bool](app, sel("isActive")) {
			continue
		}
		window := app.Send(sel(name))
		for host := range noticeHosts {
			if host != noticeHUDHost && host.window() == window && host.visible() {
				return host
			}
		}
	}
	if !send[bool](app, sel("isActive")) {
		return fallbackNoticeHost()
	}
	var latest *noticeHost
	for host := range noticeHosts {
		if host != noticeHUDHost && host.visible() && (latest == nil || host.used > latest.used) {
			latest = host
		}
	}
	if latest != nil {
		return latest
	}
	return fallbackNoticeHost()
}
