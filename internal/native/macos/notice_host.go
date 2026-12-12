//go:build darwin

package macos

import (
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

const (
	noticeVisibleLimit = 3
	noticeQueueLimit   = 16
	noticeMotionTime   = 180 * time.Millisecond
	noticeTickInterval = 0.05
)

type noticeRecord struct {
	content    Notice
	handle     *NoticeHandle
	invocation uint64
	retired    bool
}

type noticeHost struct {
	owner       objc.ID
	inset       float64
	topInset    float64
	tablerIcons bool
	manager     toast.Manager[uint64, *noticeRecord]
	cards       map[uint64]*noticeCard
	stack       objc.ID
	tracking    objc.ID
	stackBounds CGRect
	hovered     bool
	expanded    bool
	used        uint64
	wasVisible  bool
	closed      bool
}

var (
	noticeHosts              = map[*noticeHost]struct{}{}
	noticeSequence           uint64
	noticeInvocationSequence uint64
	noticeEpoch              uint64
	noticeTimer              objc.ID
)

func newNoticeHost(owner objc.ID, inset float64) *noticeHost {
	return newNoticeHostWithIcons(owner, inset, false)
}

// newNoticeHostWithIcons selects the close and action glyphs. The clipboard
// panel uses the Tabler set for its own notices; the settings window keeps the
// system symbols.
func newNoticeHostWithIcons(owner objc.ID, inset float64, tablerIcons bool) *noticeHost {
	registerNoticeOnce.Do(registerNoticeClasses)
	startNoticeObservers()
	host := &noticeHost{
		owner: owner, inset: inset, topInset: noticeMargin,
		tablerIcons: tablerIcons, cards: map[uint64]*noticeCard{},
	}
	host.newStack()
	host.manager.Limit = noticeVisibleLimit
	host.syncMotion()
	noticeHosts[host] = struct{}{}
	return host
}

func (h *noticeHost) closeIcon() objc.ID {
	if h != nil && h.tablerIcons {
		return clipboardIconImage(clipboardIconX, panelNoticeIconSize)
	}
	return systemSymbol("xmark")
}

func (h *noticeHost) actionIcon() objc.ID {
	if h != nil && h.tablerIcons {
		return clipboardIconImage(clipboardIconArrowRight, panelNoticeArrowSize)
	}
	return systemSymbol("arrow.right")
}

func (h *noticeHost) window() objc.ID {
	if h == nil || h.closed || h.owner == 0 {
		return 0
	}
	return h.owner.Send(sel("window"))
}

func (h *noticeHost) visible() bool {
	window := h.window()
	return window != 0 && send[bool](window, sel("isVisible")) &&
		!send[bool](window, sel("isMiniaturized"))
}

func (h *noticeHost) show(n Notice, now time.Time) *NoticeHandle {
	if h.closed || (h != noticeHUDHost && h.window() != 0 && !h.visible()) {
		return currentNoticeHost().show(n, now)
	}
	n = normalizedNotice(n)
	noticeInvocationSequence++
	handle := &NoticeHandle{logicalID: n.ID, invocation: noticeInvocationSequence, epoch: noticeEpoch, active: true}
	for _, entry := range h.manager.Entries() {
		record := entry.Value
		sameID := n.ID != "" && record.content.ID == n.ID
		sameText := n.ID == "" && n.Kind != NoticeLoading && record.content.ID == "" &&
			record.content.Kind == n.Kind && record.content.Title == n.Title && record.content.Message == n.Message &&
			record.content.Action == n.Action
		if !sameID && !sameText {
			continue
		}
		h.replace(handle, entry.ID, record, n, now)
		return handle
	}
	h.adopt(handle, n, now)
	return handle
}

// A visible operation keeps its slot when loading becomes a lower-priority
// result. Otherwise waiting jobs could hide that result before it is read.
func (h *noticeHost) priorityForUpdate(id uint64, n Notice) toast.Priority {
	priority := noticePriority(n)
	for _, entry := range h.manager.Visible() {
		if entry.ID == id {
			return max(priority, entry.Priority)
		}
	}
	return priority
}

func (h *noticeHost) adopt(handle *NoticeHandle, n Notice, now time.Time) {
	n.ID = handle.logicalID
	n = normalizedNotice(n)
	if n.ID != "" {
		for _, entry := range h.manager.Entries() {
			record := entry.Value
			if record.content.ID != n.ID {
				continue
			}
			// A detached exit has no handle, but still owns its Show order.
			if record.invocation > handle.invocation {
				handle.active, handle.host = false, nil
				forgetNoticeOperation(handle)
				return
			}
			h.replace(handle, entry.ID, record, n, now)
			return
		}
	}
	if !h.trimQueue(now) {
		handle.host = nil
		if n.Kind != NoticeLoading {
			handle.active = false
			forgetNoticeOperation(handle)
		}
		h.sync(now)
		return
	}
	noticeSequence++
	h.used = noticeSequence
	handle.host, handle.id = h, noticeSequence
	h.manager.PushPriority(handle.id, &noticeRecord{content: n, handle: handle, invocation: handle.invocation},
		noticeDuration(n), noticePriority(n), now)
	h.sync(now)
}

// Only waiting entries are evicted; a flood cannot displace a card the user
// is reading. Evicted operation handles may still show their eventual result.
func (h *noticeHost) trimQueue(now time.Time) bool {
	h.consumeAdvance(now, h.paused())
	if h.manager.Len() < noticeQueueLimit {
		return true
	}
	visible := map[uint64]bool{}
	for _, entry := range h.manager.Visible() {
		visible[entry.ID] = true
	}
	for _, entry := range h.manager.Entries() {
		if visible[entry.ID] {
			continue
		}
		if handle := entry.Value.handle; handle != nil {
			handle.host = nil
			if entry.Value.content.Kind != NoticeLoading {
				handle.active = false
				forgetNoticeOperation(handle)
			}
		}
		entry.Value.handle = nil
		h.manager.Dismiss(entry.ID, now)
		h.consumeAdvance(now, h.paused())
		return true
	}
	return false
}

func (h *noticeHost) update(handle *NoticeHandle, n Notice, now time.Time) {
	previous, ok := h.manager.Get(handle.id)
	if !ok || previous.handle != handle {
		handle.active = false
		forgetNoticeOperation(handle)
		return
	}
	n.ID = previous.content.ID
	n = normalizedNotice(n)
	h.replace(handle, handle.id, previous, n, now)
}

func (h *noticeHost) replace(handle *NoticeHandle, id uint64, record *noticeRecord, n Notice, now time.Time) {
	unchanged := sameNoticePresentation(record.content, n)
	if record.handle != nil && record.handle != handle {
		record.handle.active = false
		forgetNoticeOperation(record.handle)
	}
	handle.host, handle.id = h, id
	record.content, record.handle, record.invocation = n, handle, handle.invocation
	record.retired = false
	h.manager.PushPriority(id, record, noticeDuration(n), h.priorityForUpdate(id, n), now)
	if card := h.cards[id]; unchanged && card != nil && card.status != toast.Ending {
		// Renew the manager's clock and callback ownership without touching the
		// native content, layout, focus or an animation already in progress.
		card.data = n
		refreshNoticeTimer()
		return
	}
	h.sync(now)
}

func (h *noticeHost) detach(handle *NoticeHandle, now time.Time) {
	if record, ok := h.manager.Get(handle.id); ok && record.handle == handle {
		record.handle = nil
		h.manager.Dismiss(handle.id, now)
		h.consumeAdvance(now, h.paused())
		h.sync(now)
	}
	handle.host = nil
}

func (h *noticeHost) dismiss(id uint64, now time.Time) {
	if record, ok := h.manager.Get(id); ok && record.handle != nil {
		record.handle.active = false
	}
	h.manager.Dismiss(id, now)
	h.consumeAdvance(now, h.paused())
	h.sync(now)
}

func (h *noticeHost) paused() bool {
	if !h.visible() {
		return true
	}
	// A pinned panel remains visible after losing key focus. Only active
	// control focus, not the window's stored first responder, pauses expiry.
	if h.controlFocused() {
		return true
	}
	if h.hovered {
		return true
	}
	for _, entry := range h.manager.Visible() {
		if entry.Status != toast.Ending && h.cards[entry.ID] == nil {
			return true
		}
	}
	return false
}

func (h *noticeHost) controlFocused() bool {
	if !h.visible() || !send[bool](h.window(), sel("isKeyWindow")) {
		return false
	}
	responder := h.window().Send(sel("firstResponder"))
	for _, card := range h.cards {
		if card.status != toast.Ending && card.data.Kind != NoticeLoading && (responder == card.closeButton ||
			(card.data.Action != nil && responder == card.actionButton)) {
			return true
		}
	}
	return false
}

func (h *noticeHost) advance(now time.Time) {
	if h.expanded != (h.hovered || h.controlFocused()) {
		h.consumeAdvance(now, true)
		h.sync(now)
		return
	}
	h.advancePaused(now, h.paused())
}

func (h *noticeHost) syncMotion() {
	duration := noticeMotionTime
	if reduceMotionEnabled() {
		duration = -1
	}
	h.manager.Motion = toast.Motion{Duration: duration, ExitDuration: duration}
}

// Every Advance must consume removals, including clock resets at interaction
// boundaries; otherwise a removed manager entry can leave a live card behind.
func (h *noticeHost) consumeAdvance(now time.Time, paused bool) bool {
	h.syncMotion()
	result := h.manager.Advance(now, paused)
	for _, entry := range result.Removed {
		if handle := entry.Value.handle; handle != nil {
			handle.active, handle.host = false, nil
			forgetNoticeOperation(handle)
		}
	}
	return result.Changed
}

func (h *noticeHost) advancePaused(now time.Time, paused bool) {
	if h.closed {
		return
	}
	if h.consumeAdvance(now, paused) {
		h.sync(now)
	}
}

func (h *noticeHost) sync(now time.Time) {
	if h.closed {
		return
	}
	if reduceMotionEnabled() {
		h.consumeAdvance(now, true)
	}
	if h == noticeHUDHost && h.manager.Len() > 0 {
		positionNoticeHUD()
		noticeHUD.Send(sel("orderFrontRegardless"))
	}
	h.fitVisible()
	visible := h.renderedEntries()
	shown := make(map[uint64]bool, len(visible))
	for _, entry := range visible {
		shown[entry.ID] = true
		card := h.cards[entry.ID]
		if card == nil {
			card = newNoticeCard(h, entry.ID)
			h.cards[entry.ID] = card
		}
		card.apply(entry.Value, entry.Status)
	}
	for id, card := range h.cards {
		if !shown[id] {
			card.close()
			delete(h.cards, id)
		}
	}
	h.expanded = h.hovered || h.controlFocused()
	h.layout()
	// NSGo panels keep a manual key loop. Integrate dynamic controls after their
	// final layout without changing the window's navigation policy or focus.
	if window := h.window(); h != noticeHUDHost && window != 0 &&
		!send[bool](window, sel("autorecalculatesKeyViewLoop")) {
		window.Send(sel("recalculateKeyViewLoop"))
	}
	h.wasVisible = h.visible()
	if h == noticeHUDHost && h.manager.Len() == 0 {
		noticeHUD.Send(sel("orderOut:"), objc.ID(0))
		resetNoticeHUDScreen()
	}
	refreshNoticeTimer()
}

func (h *noticeHost) visibilityChanged(now time.Time) {
	if h.closed {
		return
	}
	// Reset the clock on either side of visibility/focus changes; a hidden
	// interval must never be subtracted from a restored message's lifetime.
	h.consumeAdvance(now, true)
	if !h.visible() {
		h.hovered = false
	}
	h.sync(now)
}

func (h *noticeHost) needsClock() bool {
	if !h.visible() {
		// A hidden owner still needs to release dismissed cards and operation
		// ownership after their exit; visibility only pauses display lifetimes.
		for _, entry := range h.manager.Entries() {
			if entry.Status == toast.Ending {
				return true
			}
		}
		return false
	}
	paused := h.paused()
	// Native buttons do not post a notification on keyboard focus changes.
	// Retain the cheap clock while focused so Tab away resumes the timeout.
	focused := h.controlFocused()
	for _, entry := range h.manager.Visible() {
		if entry.Status != toast.Present || ((!paused || focused) && noticeDuration(entry.Value.content) > 0) {
			return true
		}
	}
	return false
}

func (h *noticeHost) close(allowResults bool) {
	if h == nil || h.closed {
		return
	}
	h.closed = true
	for _, entry := range h.manager.Entries() {
		if handle := entry.Value.handle; handle != nil {
			handle.host = nil
			handle.active = allowResults && entry.Value.content.Kind == NoticeLoading && handle.active
			if !handle.active {
				forgetNoticeOperation(handle)
			}
		}
	}
	for id, card := range h.cards {
		card.close()
		delete(h.cards, id)
	}
	h.closeStack()
	h.manager = toast.Manager[uint64, *noticeRecord]{}
	h.owner = 0
	delete(noticeHosts, h)
	refreshNoticeTimer()
}

func refreshNoticeTimer() {
	for host := range noticeHosts {
		if host.needsClock() {
			if noticeTimer == 0 {
				noticeTimer = objc.ID(class("NSTimer")).Send(sel("timerWithTimeInterval:target:selector:userInfo:repeats:"),
					noticeTickInterval, noticeTarget, sel("noticeTick:"), objc.ID(0), true)
				objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("addTimer:forMode:"),
					noticeTimer, runLoopCommonModes)
			}
			return
		}
	}
	stopNoticeTimer()
}

func stopNoticeTimer() {
	if noticeTimer != 0 {
		noticeTimer.Send(sel("invalidate"))
		noticeTimer = 0
	}
}
