//go:build darwin

package macos

import (
	"math"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	kubai "github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/base/toast"
	"github.com/nsgo-dev/nsgo/core"
)

type noticeCard struct {
	host          *noticeHost
	id            uint64
	view          objc.ID
	material      objc.ID
	border        objc.ID
	content       objc.ID
	title         objc.ID
	message       objc.ID
	closeButton   objc.ID
	actionButton  objc.ID
	spinner       objc.ID
	icon          *nsgo.View
	appearance    *transition
	contentFade   *transition
	positioning   *transition
	reveal        *transition
	frame         CGRect
	fromFrame     CGRect
	data          Notice
	status        toast.Status
	covered       bool
	announced     string
	actionRunning bool
}

func newNoticeCard(host *noticeHost, id uint64) *noticeCard {
	card := &noticeCard{host: host, id: id, status: toast.Starting}
	card.view = objc.ID(noticeCardClass).Send(sel("new"))
	card.view.Send(sel("setWantsLayer:"), true)
	card.view.Send(sel("setAccessibilityElement:"), true)
	card.view.Send(sel("setAccessibilityRole:"), nsString("AXGroup"))
	layer := card.view.Send(sel("layer"))
	layer.Send(sel("setShadowOpacity:"), float32(0.13))
	layer.Send(sel("setShadowRadius:"), 10.0)
	layer.Send(sel("setShadowOffset:"), CGSize{Width: 0, Height: -2})
	card.material = objc.ID(class("NSVisualEffectView")).Send(sel("new"))
	card.material.Send(sel("setMaterial:"), int64(6))
	card.material.Send(sel("setBlendingMode:"), int64(1))
	card.material.Send(sel("setState:"), int64(1))
	card.material.Send(sel("setWantsLayer:"), true)
	card.material.Send(sel("layer")).Send(sel("setCornerRadius:"), noticeRadius)
	card.material.Send(sel("layer")).Send(sel("setMasksToBounds:"), true)
	card.view.Send(sel("addSubview:"), card.material)
	card.material.Send(sel("release"))
	card.border = objc.ID(noticeBorderClass).Send(sel("new"))
	card.view.Send(sel("addSubview:"), card.border)
	card.border.Send(sel("release"))
	card.content = objc.ID(class("NSView")).Send(sel("new"))
	card.view.Send(sel("addSubview:"), card.content)
	card.content.Send(sel("release"))
	card.title = newNoticeLabel(13, true)
	card.title.Send(sel("setMaximumNumberOfLines:"), int64(2))
	card.content.Send(sel("addSubview:"), card.title)
	card.message = newNoticeLabel(12, false)
	card.message.Send(sel("setMaximumNumberOfLines:"), int64(3))
	card.message.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	card.content.Send(sel("addSubview:"), card.message)
	card.closeButton = newNoticeButton()
	card.closeButton.Send(sel("setBordered:"), false)
	card.closeButton.Send(sel("setImage:"), host.closeIcon())
	card.closeButton.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	card.closeButton.Send(sel("setTarget:"), noticeTarget)
	card.closeButton.Send(sel("setAction:"), sel("dismissNotice:"))
	card.closeButton.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.NoticeClose)))
	card.closeButton.Send(sel("setToolTip:"), nsString(i18n.T(i18n.NoticeClose)))
	card.view.Send(sel("addSubview:"), card.closeButton)
	card.closeButton.Send(sel("release"))
	card.spinner = objc.ID(class("NSProgressIndicator")).Send(sel("new"))
	card.spinner.Send(sel("setStyle:"), int64(1))
	card.spinner.Send(sel("setControlSize:"), int64(1))
	card.spinner.Send(sel("setIndeterminate:"), true)
	card.spinner.Send(sel("setDisplayedWhenStopped:"), false)
	card.content.Send(sel("addSubview:"), card.spinner)
	card.spinner.Send(sel("release"))
	card.appearance = &transition{view: card.view, redraw: card.paintPosition}
	card.positioning = &transition{view: card.view, value: 1, target: 1, redraw: card.paintPosition}
	card.contentFade = &transition{view: card.content, value: 1, target: 1, redraw: card.paintContent}
	card.reveal = &transition{view: card.view, value: 1, target: 1, redraw: card.paintContent}
	noticeCardsByView[card.view] = card
	noticeCardsByClose[card.closeButton] = card
	card.view.Send(sel("setAlphaValue:"), 0.0)
	host.stack.Send(sel("addSubview:"), card.view)
	return card
}

func newNoticeLabel(size float64, emphasized bool) objc.ID {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	font := systemFont(size)
	if emphasized {
		font = objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, 0.23)
	}
	label.Send(sel("setFont:"), font)
	label.Send(sel("setLineBreakMode:"), int64(0))
	label.Send(sel("setUsesSingleLineMode:"), false)
	return label
}

func (c *noticeCard) apply(record *noticeRecord, status toast.Status) {
	previous := c.data
	changed := !sameNoticePresentation(previous, record.content)
	c.data = record.content
	if status == toast.Ending && c.status != toast.Ending && c.frame.Size.Width > 0 {
		c.clearControlFocus()
		c.frame = c.currentFrame()
		c.positioning.stop()
		c.fromFrame = c.frame
		c.positioning.value, c.positioning.target = 1, 1
	}
	c.status = status
	c.closeButton.Send(sel("setEnabled:"), !c.covered && c.data.Kind != NoticeLoading && status != toast.Ending)
	if !changed {
		if c.actionButton != 0 {
			c.actionButton.Send(sel("setEnabled:"), !c.covered && c.hasAction() && status != toast.Ending)
		}
		return
	}
	wasInitialized := previous.Title != ""
	c.applyAction()
	dismissible := c.data.Kind != NoticeLoading
	if !dismissible {
		window := c.host.window()
		if window != 0 && window.Send(sel("firstResponder")) == c.closeButton {
			window.Send(sel("makeFirstResponder:"), objc.ID(0))
		}
		if hover := iconButtonHovers[c.closeButton]; hover != nil {
			hover.snap(0)
		}
	}
	c.closeButton.Send(sel("setHidden:"), !dismissible)
	c.closeButton.Send(sel("setEnabled:"), dismissible)
	c.title.Send(sel("setStringValue:"), nsString(c.data.Title))
	c.message.Send(sel("setStringValue:"), nsString(c.data.Message))
	c.message.Send(sel("setHidden:"), c.data.Message == "")
	c.view.Send(sel("setAccessibilityLabel:"), nsString(noticeKindTitle(c.data.Kind)+": "+c.data.Title))
	helpKey := i18n.NoticeHelp
	if !dismissible {
		helpKey = i18n.NoticeLoadingHelp
	}
	help := i18n.T(helpKey)
	if c.data.Message != "" {
		help = c.data.Message + " " + help
	}
	c.view.Send(sel("setAccessibilityHelp:"), nsString(help))
	c.view.Send(sel("setToolTip:"), nsString(c.data.Title+"\n"+c.data.Message))
	c.refreshAppearance()
	if wasInitialized && c.host.visible() && !reduceMotionEnabled() {
		c.contentFade.snap(0.45)
		c.contentFade.setTarget(1)
	}
}

func (c *noticeCard) measure(width float64) float64 {
	textWidth := noticeTextWidth(c.data, width)
	titleHeight := noticeLabelHeight(c.title, textWidth, 16, 34)
	messageHeight := 0.0
	if c.data.Message != "" {
		messageHeight = noticeLabelHeight(c.message, textWidth, 15, 45) + 3
	}
	height := max(48, titleHeight+messageHeight+2*noticeMargin)
	setFrame(c.material, 0, 0, width, height)
	setFrame(c.border, 0, 0, width, height)
	setFrame(c.content, 0, 0, width, height)
	textX := noticeMargin + noticeIconSize + 10
	top := height - noticeMargin
	setFrame(c.title, textX, top-titleHeight, textWidth, titleHeight)
	if messageHeight > 0 {
		setFrame(c.message, textX, top-titleHeight-messageHeight, textWidth, messageHeight-3)
	}
	setFrame(c.closeButton, width-noticeMargin-20, height-noticeMargin-20, 22, 22)
	if c.hasAction() {
		setFrame(c.actionButton, width-noticeMargin-22-noticeActionGap-noticeActionSize,
			(height-noticeActionSize)/2, noticeActionSize, noticeActionSize)
	}
	iconY := height - noticeMargin - noticeIconSize + 1
	setFrame(c.spinner, noticeMargin, iconY, noticeIconSize, noticeIconSize)
	if c.icon != nil {
		setFrame(objc.ID(c.icon.Handle()), noticeMargin, iconY, noticeIconSize, noticeIconSize)
	}
	return height
}

func noticeLabelHeight(label objc.ID, width, minimum, maximum float64) float64 {
	size := send[CGSize](label.Send(sel("cell")), sel("cellSizeForBounds:"),
		CGRect{Size: CGSize{Width: max(width, 1), Height: 1000}})
	return min(maximum, max(minimum, math.Ceil(size.Height)))
}

func (c *noticeCard) position(frame CGRect) {
	if c.frame == frame {
		return
	}
	initialized := c.frame.Size.Width > 0
	previous := c.currentFrame()
	c.frame = frame
	if initialized && c.host.visible() && !reduceMotionEnabled() {
		c.fromFrame = previous
		c.positioning.snap(0)
		c.positioning.setTarget(1)
	} else {
		c.positioning.snap(1)
	}
	c.paintPosition()
}

func (c *noticeCard) paintPosition() {
	frame := c.frame
	progress := c.positioning.value
	frame.Origin.X = c.fromFrame.Origin.X + (frame.Origin.X-c.fromFrame.Origin.X)*progress
	frame.Origin.Y = c.fromFrame.Origin.Y + (frame.Origin.Y-c.fromFrame.Origin.Y)*progress
	frame.Size.Width = c.fromFrame.Size.Width + (frame.Size.Width-c.fromFrame.Size.Width)*progress
	if frame.Size.Width > 0 {
		frame.Size.Height = c.measure(frame.Size.Width)
	}
	if !reduceMotionEnabled() {
		frame.Origin.Y -= 6 * (1 - c.appearance.value)
	}
	c.view.Send(sel("setFrame:"), frame)
	c.view.Send(sel("setAlphaValue:"), c.appearance.value)
}

func (c *noticeCard) currentFrame() CGRect {
	frame := send[CGRect](c.view, sel("frame"))
	if !reduceMotionEnabled() {
		frame.Origin.Y += 6 * (1 - c.appearance.value)
	}
	return frame
}

func (c *noticeCard) setCovered(covered bool) {
	if covered && !c.covered {
		c.clearControlFocus()
	}
	c.covered = covered
	c.view.Send(sel("setAccessibilityHidden:"), covered)
	c.closeButton.Send(sel("setHidden:"), covered || c.data.Kind == NoticeLoading)
	c.closeButton.Send(sel("setEnabled:"), !covered && c.data.Kind != NoticeLoading && c.status != toast.Ending)
	if c.actionButton != 0 {
		c.actionButton.Send(sel("setHidden:"), covered || !c.hasAction())
		c.actionButton.Send(sel("setEnabled:"), !covered && c.hasAction() && c.status != toast.Ending)
	}
	target := 1.0
	if covered {
		target = 0
	}
	if !c.host.visible() || reduceMotionEnabled() {
		c.reveal.snap(target)
	} else {
		c.reveal.setTarget(target)
	}
}

func (c *noticeCard) paintContent() {
	alpha := c.reveal.value
	c.content.Send(sel("setAlphaValue:"), c.contentFade.value*alpha)
	c.closeButton.Send(sel("setAlphaValue:"), alpha)
	if c.actionButton != 0 {
		c.actionButton.Send(sel("setAlphaValue:"), alpha)
	}
}

func (c *noticeCard) clearControlFocus() {
	window := c.host.window()
	if window == 0 {
		return
	}
	responder := window.Send(sel("firstResponder"))
	if responder != 0 && (responder == c.closeButton || responder == c.actionButton) {
		window.Send(sel("makeFirstResponder:"), objc.ID(0))
	}
}

func (c *noticeCard) syncVisibility(status toast.Status) {
	showing := c.host.visible()
	c.syncActionMotion(showing && !c.covered && status != toast.Ending)
	if c.data.Kind == NoticeLoading && showing && !c.covered && status != toast.Ending {
		c.spinner.Send(sel("startAnimation:"), objc.ID(0))
	} else {
		c.spinner.Send(sel("stopAnimation:"), objc.ID(0))
	}
	target := noticeMotion(status)
	if !showing || reduceMotionEnabled() {
		c.appearance.snap(target)
		c.positioning.snap(1)
		c.contentFade.snap(1)
	} else {
		c.appearance.setTarget(target)
	}
	if showing && !c.covered && status != toast.Ending {
		c.announce()
	}
}

func (c *noticeCard) refreshAppearance() {
	workspace := objc.ID(class("NSWorkspace")).Send(sel("sharedWorkspace"))
	opaque := send[bool](workspace, sel("accessibilityDisplayShouldReduceTransparency"))
	c.material.Send(sel("setHidden:"), opaque)
	background := objc.ID(classNSColor).Send(sel("clearColor"))
	if opaque {
		background = objc.ID(classNSColor).Send(sel("windowBackgroundColor"))
	}
	layer := c.view.Send(sel("layer"))
	layer.Send(sel("setCornerRadius:"), noticeRadius)
	layer.Send(sel("setBackgroundColor:"), background.Send(sel("CGColor")))
	layer.Send(sel("setShadowColor:"), objc.ID(classNSColor).Send(sel("shadowColor")).Send(sel("CGColor")))
	c.border.Send(sel("setNeedsDisplay:"), true)
	if c.icon != nil {
		objc.ID(c.icon.Handle()).Send(sel("removeFromSuperview"))
		c.icon.Close()
		c.icon = nil
	}
	if c.data.Kind == NoticeLoading {
		return
	}
	kind := c.data.Kind
	color := noticeIconColor(kind)
	c.icon = nsgo.NewView(func(*core.Scope) core.Node {
		return kubai.Icon{Symbol: noticeSymbol(kind), Size: noticeIconSize, Color: color,
			Hovered: func() bool { return false }}
	})
	c.content.Send(sel("addSubview:"), objc.ID(c.icon.Handle()))
	if c.frame.Size.Width > 0 {
		c.measure(c.frame.Size.Width)
	}
}

func noticeSymbol(kind NoticeKind) *kubai.Symbol {
	switch kind {
	case NoticeSuccess:
		return kubai.CircleCheck()
	case NoticeError:
		return kubai.CircleX()
	case NoticeWarning:
		return kubai.TriangleAlert()
	default:
		return kubai.Info()
	}
}

func noticeIconColor(kind NoticeKind) core.Color {
	name := "controlAccentColor"
	switch kind {
	case NoticeSuccess:
		name = "systemGreenColor"
	case NoticeError:
		name = "systemRedColor"
	case NoticeWarning:
		name = "systemOrangeColor"
	}
	color := objc.ID(classNSColor).Send(sel(name)).Send(sel("colorUsingColorSpace:"),
		objc.ID(class("NSColorSpace")).Send(sel("sRGBColorSpace")))
	r := uint32(send[float64](color, sel("redComponent")) * 255)
	g := uint32(send[float64](color, sel("greenComponent")) * 255)
	b := uint32(send[float64](color, sel("blueComponent")) * 255)
	return core.RGB(r<<16 | g<<8 | b)
}

func drawNoticeBorder(self objc.ID, _ objc.SEL, _ CGRect) {
	rect := bounds(self)
	rect.Origin.X, rect.Origin.Y = 0.5, 0.5
	rect.Size.Width -= 1
	rect.Size.Height -= 1
	path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithRoundedRect:xRadius:yRadius:"), rect, noticeRadius, noticeRadius)
	objc.ID(classNSColor).Send(sel("separatorColor")).Send(sel("setStroke"))
	path.Send(sel("setLineWidth:"), 0.5)
	path.Send(sel("stroke"))
}

func (c *noticeCard) announce() {
	text := noticeKindTitle(c.data.Kind) + ": " + c.data.Title
	if c.data.Message != "" {
		text += ". " + c.data.Message
	}
	if text == c.announced || postNoticeAnnouncement == nil {
		return
	}
	c.announced = text
	priority := int64(50)
	if c.data.Kind == NoticeError {
		priority = 90
	}
	info := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	info.Send(sel("setObject:forKey:"), nsString(text), nsString("AXAnnouncementKey"))
	info.Send(sel("setObject:forKey:"), objc.ID(class("NSNumber")).Send(sel("numberWithInteger:"), priority),
		nsString("AXPriorityKey"))
	postNoticeAnnouncement(uintptr(c.view), uintptr(nsString("AXAnnouncementRequested")), uintptr(info))
}

func (c *noticeCard) close() {
	c.clearControlFocus()
	for _, button := range []objc.ID{c.closeButton, c.actionButton} {
		if button != 0 && noticeTarget != 0 {
			objc.ID(class("NSObject")).Send(sel("cancelPreviousPerformRequestsWithTarget:selector:object:"),
				noticeTarget, sel("noticeFocusChanged:"), button)
		}
	}
	c.appearance.stop()
	c.contentFade.stop()
	c.positioning.stop()
	c.reveal.stop()
	c.spinner.Send(sel("stopAnimation:"), objc.ID(0))
	discardIconButton(c.closeButton)
	c.closeAction()
	delete(noticeCardsByView, c.view)
	delete(noticeCardsByClose, c.closeButton)
	if c.icon != nil {
		c.icon.Close()
		c.icon = nil
	}
	c.view.Send(sel("removeFromSuperview"))
	c.view.Send(sel("release"))
	c.data = Notice{}
}
