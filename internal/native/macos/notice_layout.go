//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

const (
	noticeWidth    = 356.0
	noticeMargin   = 14.0
	noticeGap      = 8.0
	noticeRadius   = 12.0
	noticeIconSize = 20.0
)

var (
	noticeHUD       objc.ID
	noticeHUDHost   *noticeHost
	noticeHUDScreen objc.ID
)

// Short windows show one complete card rather than covering the search or
// navigation. The lifecycle manager keeps the remaining messages waiting.
func (h *noticeHost) fitVisible() {
	h.manager.Limit = noticeVisibleLimit
	if h == noticeHUDHost {
		return
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	available := area.Height - h.inset - h.topInset
	height := 0.0
	for _, entry := range h.manager.Visible() {
		if entry.Value.retired {
			continue
		}
		height += measuredNoticeHeight(entry.Value, width) + noticeGap
	}
	if height-noticeGap > available {
		h.manager.Limit = 1
	}
}

func measuredNoticeHeight(record *noticeRecord, width float64) float64 {
	title := newNoticeLabel(13, true)
	message := newNoticeLabel(12, false)
	title.Send(sel("setMaximumNumberOfLines:"), int64(2))
	message.Send(sel("setMaximumNumberOfLines:"), int64(3))
	title.Send(sel("setStringValue:"), nsString(record.content.Title))
	message.Send(sel("setStringValue:"), nsString(record.content.Message))
	textWidth := noticeTextWidth(record.content, width)
	height := noticeLabelHeight(title, textWidth, 16, 34)
	if record.content.Message != "" {
		height += noticeLabelHeight(message, textWidth, 15, 45) + 3
	}
	return max(48, height+2*noticeMargin)
}

// Manager intentionally keeps every Ending entry visible. Reserve the bounded
// physical slots for those exits before promoting new cards, so a burst of
// dismiss/show events cannot stack fading cards over the search field.
func (h *noticeHost) renderedEntries() []toast.Entry[uint64, *noticeRecord] {
	entries := h.manager.Visible()
	ordered := make([]toast.Entry[uint64, *noticeRecord], 0, len(entries))
	for _, entry := range entries {
		if entry.Status == toast.Ending && !entry.Value.retired {
			ordered = append(ordered, entry)
		}
	}
	for _, entry := range entries {
		if entry.Status != toast.Ending && !entry.Value.retired {
			ordered = append(ordered, entry)
		}
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	y := h.inset
	shown := make([]toast.Entry[uint64, *noticeRecord], 0, noticeVisibleLimit)
	for _, entry := range ordered {
		height := measuredNoticeHeight(entry.Value, width)
		if len(shown) == noticeVisibleLimit || (h != noticeHUDHost && y+height > area.Height-h.topInset) {
			break
		}
		shown = append(shown, entry)
		y += height + noticeGap
	}
	return shown
}

func (h *noticeHost) layout() {
	if h == nil || h.closed {
		return
	}
	area := bounds(h.owner).Size
	width := min(noticeWidth, max(120, area.Width-2*noticeMargin))
	entries := h.renderedEntries()
	var live []toast.Entry[uint64, *noticeRecord]
	for _, entry := range entries {
		if entry.Status != toast.Ending {
			live = append(live, entry)
		}
	}
	if h == noticeHUDHost {
		h.sizeHUD(entries, live, width)
		area = bounds(h.owner).Size
	}
	y := h.inset
	stackBounds := CGRect{}
	for index := len(live) - 1; index >= 0; index-- {
		entry := live[index]
		card := h.cards[entry.ID]
		if card == nil {
			continue
		}
		rank := len(live) - 1 - index
		cardWidth := width
		if !h.expanded {
			cardWidth *= 1 - noticeCollapsedScaleStep*float64(rank)
			y = h.inset + noticeCollapsedPeek*float64(rank)
		}
		height := card.measure(cardWidth)
		cardY := y
		if h == noticeHUDHost {
			cardY = area.Height - y - height
		}
		frame := CGRect{Origin: CGPoint{X: (area.Width - cardWidth) / 2, Y: cardY}, Size: CGSize{Width: cardWidth, Height: height}}
		card.setCovered(!h.expanded && rank > 0)
		card.position(frame)
		stackBounds = unionNoticeRect(stackBounds, frame)
		y += height + noticeGap
	}
	// Reorder siblings oldest first so the newest surface covers the older
	// cards. Leaving cards keep their current geometry above the live stack.
	for _, entry := range live {
		if card := h.cards[entry.ID]; card != nil {
			h.stack.Send(sel("addSubview:positioned:relativeTo:"), card.view, int64(1), objc.ID(0))
		}
	}
	for _, entry := range entries {
		if card := h.cards[entry.ID]; card != nil && entry.Status == toast.Ending {
			stackBounds = unionNoticeRect(stackBounds, card.frame)
			h.stack.Send(sel("addSubview:positioned:relativeTo:"), card.view, int64(1), objc.ID(0))
		}
	}
	h.trackStack(stackBounds)
	for _, entry := range entries {
		if card := h.cards[entry.ID]; card != nil {
			card.syncVisibility(entry.Status)
		}
	}
}

func (h *noticeHost) sizeHUD(entries, live []toast.Entry[uint64, *noticeRecord], width float64) {
	previousHeight := bounds(h.owner).Size.Height
	bottom, distance := 0.0, h.inset
	for index := len(live) - 1; index >= 0; index-- {
		rank := len(live) - 1 - index
		cardWidth := width
		if !h.expanded {
			cardWidth *= 1 - noticeCollapsedScaleStep*float64(rank)
			distance = h.inset + noticeCollapsedPeek*float64(rank)
		}
		height := measuredNoticeHeight(live[index].Value, cardWidth)
		bottom = max(bottom, distance+height)
		distance += height + noticeGap
	}
	for _, entry := range entries {
		if card := h.cards[entry.ID]; card != nil && entry.Status == toast.Ending {
			bottom = max(bottom, previousHeight-card.frame.Origin.Y)
		}
	}
	height := max(60, bottom+noticeMargin)
	frame := send[CGRect](noticeHUD, sel("frame"))
	if frame.Size.Height == height {
		return
	}
	frame.Origin.Y += frame.Size.Height - height
	frame.Size.Height = height
	noticeHUD.Send(sel("setFrame:display:"), frame, true)
	// The HUD is anchored to the screen's top. Shift local coordinates with
	// its growing content area so the front card stays beneath the pointer.
	for _, card := range h.cards {
		if card.frame.Size.Width > 0 {
			card.frame.Origin.Y += height - previousHeight
			card.fromFrame.Origin.Y += height - previousHeight
			card.paintPosition()
		}
	}
}

func fallbackNoticeHost() *noticeHost {
	if noticeHUDHost != nil && !noticeHUDHost.closed {
		return noticeHUDHost
	}
	registerNoticeOnce.Do(registerNoticeClasses)
	// Borderless and nonactivating: feedback must not steal paste focus from
	// the frontmost application, even when its close button is clicked.
	noticeHUD = objc.ID(noticeWindowClass).Send(sel("alloc")).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		CGRect{Size: CGSize{Width: noticeWidth + 2*noticeMargin, Height: 100}}, uint64(128), uint64(2), false)
	noticeHUD.Send(sel("setReleasedWhenClosed:"), false)
	noticeHUD.Send(sel("setOpaque:"), false)
	noticeHUD.Send(sel("setBackgroundColor:"), objc.ID(classNSColor).Send(sel("clearColor")))
	noticeHUD.Send(sel("setHasShadow:"), false)
	noticeHUD.Send(sel("setHidesOnDeactivate:"), false)
	noticeHUD.Send(sel("setLevel:"), int64(25))
	noticeHUD.Send(sel("setCollectionBehavior:"), uint64(1|256))
	root := objc.ID(noticeHUDRootClass).Send(sel("new"))
	noticeHUD.Send(sel("setContentView:"), root)
	root.Send(sel("release"))
	noticeHUDHost = newNoticeHost(root, noticeMargin)
	positionNoticeHUD()
	return noticeHUDHost
}

func positionNoticeHUD() {
	if noticeHUD == 0 {
		return
	}
	screen := noticeHUDScreen
	if screen == 0 {
		screen = noticeScreenAtPointer()
		noticeHUDScreen = screen
		if screen != 0 {
			screen.Send(sel("retain"))
		}
	}
	if screen == 0 {
		return
	}
	visible := send[CGRect](screen, sel("visibleFrame"))
	frame := send[CGRect](noticeHUD, sel("frame"))
	frame.Origin.X = visible.Origin.X + (visible.Size.Width-frame.Size.Width)/2
	frame.Origin.Y = visible.Origin.Y + visible.Size.Height - frame.Size.Height - 24
	noticeHUD.Send(sel("setFrame:display:"), frame, true)
}

func resetNoticeHUDScreen() {
	if noticeHUDScreen != 0 {
		noticeHUDScreen.Send(sel("release"))
		noticeHUDScreen = 0
	}
}

func noticeScreenAtPointer() objc.ID {
	point := send[CGPoint](objc.ID(class("NSEvent")), sel("mouseLocation"))
	screens := objc.ID(class("NSScreen")).Send(sel("screens"))
	for index := uint(0); index < send[uint](screens, sel("count")); index++ {
		screen := screens.Send(sel("objectAtIndex:"), index)
		if pointInRect(point, send[CGRect](screen, sel("frame"))) {
			return screen
		}
	}
	return objc.ID(class("NSScreen")).Send(sel("mainScreen"))
}

func noticeMotion(status toast.Status) float64 {
	if status == toast.Ending {
		return 0
	}
	return 1
}
