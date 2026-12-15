//go:build darwin

package macos

import (
	"math"
	"strings"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/base/toast"
)

const (
	noticeActionSize         = 26.0
	noticeActionGap          = 6.0
	noticeActionAnimationKey = "noticeActionNudge"
	noticeActionShift        = 3.0
	noticeActionLegDuration  = 0.36
)

// NoticeAction is immutable. Reuse an instance to merge identical anonymous
// notices; use a stable Notice.ID when replacing an action with a new instance.
type NoticeAction struct {
	label   string
	perform func()
}

// NewNoticeAction creates an optional arrow action. Label is its VoiceOver name
// and tooltip, not visible button text. Missing labels or callbacks disable it.
// Perform runs on the AppKit main thread and must return promptly; callers own
// any background work and cancellation. Clicking does not dismiss or renew the
// notice. Loading suppresses actions until updated to a terminal state.
func NewNoticeAction(label string, perform func()) *NoticeAction {
	label = strings.TrimSpace(label)
	if label == "" || perform == nil {
		return nil
	}
	return &NoticeAction{label: label, perform: perform}
}

func noticeHasAction(n Notice) bool {
	return n.Kind != NoticeLoading && n.Action != nil && n.Action.label != "" && n.Action.perform != nil
}

func noticeTextWidth(n Notice, width float64) float64 {
	textWidth := width - 2*noticeMargin - noticeIconSize - 10 - 22
	if noticeHasAction(n) {
		textWidth -= noticeActionSize + 2*noticeActionGap
	}
	return max(1, textWidth)
}

func (c *noticeCard) hasAction() bool { return noticeHasAction(c.data) }

func (c *noticeCard) newActionButton() {
	c.actionButton = newNoticeButton()
	c.actionButton.Send(sel("setBordered:"), false)
	c.actionButton.Send(sel("setImage:"), c.host.actionIcon())
	c.actionButton.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("controlAccentColor")))
	c.actionButton.Send(sel("setTarget:"), noticeTarget)
	c.actionButton.Send(sel("setAction:"), sel("activateNotice:"))
	c.actionButton.Send(sel("setWantsLayer:"), true)
	c.actionButton.Send(sel("setHidden:"), true)
	c.actionButton.Send(sel("setEnabled:"), false)
	c.view.Send(sel("addSubview:"), c.actionButton)
	c.actionButton.Send(sel("release"))
	noticeCardsByAction[c.actionButton] = c
}

func (c *noticeCard) applyAction() {
	available := c.hasAction()
	if c.actionButton == 0 {
		if !available {
			return
		}
		c.newActionButton()
	}
	if !available {
		c.actionButton.Send(sel("layer")).Send(sel("removeAnimationForKey:"), nsString(noticeActionAnimationKey))
		window := c.host.window()
		if window != 0 && window.Send(sel("firstResponder")) == c.actionButton {
			window.Send(sel("makeFirstResponder:"), objc.ID(0))
		}
		if hover := iconButtonHovers[c.actionButton]; hover != nil {
			hover.snap(0)
		}
	}
	label := ""
	if available {
		label = c.data.Action.label
	}
	c.actionButton.Send(sel("setAccessibilityLabel:"), nsString(label))
	c.actionButton.Send(sel("setToolTip:"), nsString(label))
	c.actionButton.Send(sel("setHidden:"), !available)
	c.actionButton.Send(sel("setEnabled:"), available && c.status != toast.Ending)
}

func (c *noticeCard) activateAction() {
	if c.actionRunning || c.covered || !c.hasAction() || c.status == toast.Ending || c.host.closed || !c.host.visible() ||
		c.host.cards[c.id] != c {
		return
	}
	record, ok := c.host.manager.Get(c.id)
	if !ok || record.content.Action != c.data.Action || record.handle == nil || !record.handle.active {
		return
	}
	perform := c.data.Action.perform
	c.actionRunning = true
	defer func() { c.actionRunning = false }()
	perform()
}

func (c *noticeCard) syncActionMotion(showing bool) {
	if c.actionButton == 0 {
		return
	}
	layer := c.actionButton.Send(sel("layer"))
	if !showing || !c.hasAction() || reduceMotionEnabled() {
		layer.Send(sel("removeAnimationForKey:"), nsString(noticeActionAnimationKey))
		return
	}
	if layer.Send(sel("animationForKey:"), nsString(noticeActionAnimationKey)) != 0 {
		return
	}
	// Core Animation owns the continuous motion without moving the model frame
	// or hit target. Starting halfway through a leg keeps the initial arrow centered.
	animation := objc.ID(class("CABasicAnimation")).Send(sel("animationWithKeyPath:"), nsString("transform.translation.x"))
	animation.Send(sel("setFromValue:"), objc.ID(class("NSNumber")).Send(sel("numberWithDouble:"), -noticeActionShift))
	animation.Send(sel("setToValue:"), objc.ID(class("NSNumber")).Send(sel("numberWithDouble:"), noticeActionShift))
	animation.Send(sel("setDuration:"), noticeActionLegDuration)
	animation.Send(sel("setTimeOffset:"), noticeActionLegDuration/2)
	animation.Send(sel("setAutoreverses:"), true)
	animation.Send(sel("setRepeatCount:"), float32(math.MaxFloat32))
	animation.Send(sel("setTimingFunction:"), objc.ID(class("CAMediaTimingFunction")).Send(
		sel("functionWithName:"), nsString("easeInEaseOut")))
	layer.Send(sel("addAnimation:forKey:"), animation, nsString(noticeActionAnimationKey))
}

func (c *noticeCard) closeAction() {
	if c.actionButton == 0 {
		return
	}
	c.actionButton.Send(sel("layer")).Send(sel("removeAnimationForKey:"), nsString(noticeActionAnimationKey))
	discardIconButton(c.actionButton)
	delete(noticeCardsByAction, c.actionButton)
}
