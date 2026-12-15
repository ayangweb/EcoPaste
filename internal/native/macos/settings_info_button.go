//go:build darwin

package macos

import (
	"math"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

const (
	settingsInfoButtonSize  = 15.0
	settingsInfoButtonGap   = 6.0
	settingsInfoTextSize    = 12.0
	settingsInfoPadding     = popoverContentPadding
	settingsInfoMinWidth    = 120.0
	settingsInfoMaxWidth    = 260.0
	settingsInfoDetailWidth = 312.0
	settingsInfoDetailGap   = 6.0
	settingsInfoMinHeight   = 40.0
	settingsInfoBubbleSlack = 26.0
	settingsInfoPopoverEdge = 3
)

// settingsInfo owns a hover hint. A hint with selectable detail can also
// stay open on click so the pointer can move into the popover.
type settingsInfo struct {
	button     objc.ID
	popover    objc.ID
	controller objc.ID
	view       objc.ID
	label      objc.ID
	detail     objc.ID
	key        i18n.Key
	pinned     bool
	hover      transition
}

var (
	registerSettingsInfoOnce sync.Once
	settingsInfoButtonClass  objc.Class
	settingsInfos            = map[objc.ID]*settingsInfo{}
)

func registerSettingsInfoTargets() {
	var err error
	settingsInfoButtonClass, err = objc.RegisterClass("EcoPasteSettingsInfoButton", class("NSButton"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, settingsInfoButtonClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if info := settingsInfos[self]; info != nil {
					info.hover.setTarget(1)
					info.show()
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if info := settingsInfos[self]; info != nil {
					info.hover.setTarget(0)
					if !info.pinned {
						info.hide()
					}
				}
			}},
			{Cmd: sel("showDetails:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if info := settingsInfos[self]; info != nil {
					info.toggleDetails()
				}
			}},
			// A new click can arrive before the previous close animation finishes.
			{Cmd: sel("popoverWillClose:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if info := settingsInfos[self]; info != nil {
					info.pinned = false
					self.Send(sel("setKeyEquivalent:"), nsString(""))
				}
			}},
		})
	if err != nil {
		panic(err)
	}
}

// newSettingsInfoButton builds a borderless "?" button that owns its popover.
func (v *SettingsView) newSettingsInfoButton(key i18n.Key) *settingsInfo {
	registerSettingsInfoOnce.Do(registerSettingsInfoTargets)
	button := objc.ID(settingsInfoButtonClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	button.Send(sel("setBordered:"), false)
	button.Send(sel("setImagePosition:"), int64(1))
	button.Send(sel("setImageScaling:"), int64(2))
	button.Send(sel("setFocusRingType:"), int64(1))
	button.Send(sel("setRefusesFirstResponder:"), true)
	button.Send(sel("setImage:"), settingsInfoSymbol())
	button.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))

	info := &settingsInfo{button: button, key: key}
	info.hover.view = button
	info.hover.redraw = func() {
		secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
		accent := objc.ID(classNSColor).Send(sel("controlAccentColor"))
		button.Send(sel("setContentTintColor:"), blendColors(secondary, accent, info.hover.value))
	}
	info.buildPopover()
	settingsInfos[button] = info
	v.infoButtons = append(v.infoButtons, button)
	v.bindText(func() {
		info.hide()
		info.layout()
	})
	return info
}

// addInfoAfterText places a "?" immediately after a title label and keeps it
// aligned whenever the title's translated width changes.
func (v *SettingsView) addInfoAfterText(content objc.ID, x, centerY float64, title i18n.Key, font objc.ID, key i18n.Key) *settingsInfo {
	info := v.newSettingsInfoButton(key)
	content.Send(sel("addSubview:"), info.button)
	place := func() {
		width := settingsTextWidth(i18n.T(title), font)
		setFrame(info.button, x+width+settingsInfoButtonGap, centerY-settingsInfoButtonSize/2,
			settingsInfoButtonSize, settingsInfoButtonSize)
	}
	place()
	v.bindText(place)
	return info
}

func settingsInfoSymbol() objc.ID {
	image := systemSymbol("questionmark.circle")
	image.Send(sel("setSize:"), CGSize{Width: 13, Height: 13})
	return image
}

func settingsTextWidth(text string, font objc.ID) float64 {
	attributes := objc.ID(class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"),
		font, nsString("NSFont"))
	return send[CGSize](nsString(text), sel("sizeWithAttributes:"), attributes).Width
}

func (i *settingsInfo) addLabel() objc.ID {
	label := objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(""))
	label.Send(sel("setFont:"), systemFont(settingsInfoTextSize))
	label.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("labelColor")))
	label.Send(sel("setMaximumNumberOfLines:"), int64(0))
	i.view.Send(sel("addSubview:"), label)
	return label
}

func (i *settingsInfo) buildPopover() {
	i.view = newPopoverContentView(settingsInfoMinWidth, settingsInfoMinHeight)
	i.label = i.addLabel()
	i.controller = newPopoverController(i.view)
	i.popover = objc.ID(class("NSPopover")).Send(sel("new"))
	// Hover-only hints own dismissal. Selectable details also close on outside clicks.
	i.popover.Send(sel("setBehavior:"), int64(0))
	i.popover.Send(sel("setAnimates:"), true)
	i.popover.Send(sel("setContentViewController:"), i.controller)
	i.layout()
}

func (i *settingsInfo) setDetail(text string) {
	if i.detail == 0 {
		i.detail = i.addLabel()
		i.detail.Send(sel("setSelectable:"), true)
		i.label.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
		i.button.Send(sel("setRefusesFirstResponder:"), false)
		i.button.Send(sel("setFocusRingType:"), int64(0))
		i.button.Send(sel("setTarget:"), i.button)
		i.button.Send(sel("setAction:"), sel("showDetails:"))
		i.popover.Send(sel("setDelegate:"), i.button)
		i.popover.Send(sel("setBehavior:"), int64(1))
	}
	i.detail.Send(sel("setStringValue:"), nsString(text))
	i.layout()
}

func (i *settingsInfo) layout() {
	text := i18n.T(i.key)
	i.label.Send(sel("setStringValue:"), nsString(text))
	width := settingsInfoPopoverWidth(text)
	y := settingsInfoPadding
	if i.detail != 0 {
		detail := goString(i.detail.Send(sel("stringValue")))
		i.detail.Send(sel("setHidden:"), detail == "")
		if detail != "" {
			width = settingsInfoDetailWidth
			y += layoutInfoLabel(i.detail, y, width) + settingsInfoDetailGap
			text += "\n" + detail
		}
	}
	y += layoutInfoLabel(i.label, y, width)
	setPopoverContentSize(i.popover, i.view, width, max(settingsInfoMinHeight, y+settingsInfoPadding))
	i.button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsInfoA11y)))
	i.button.Send(sel("setAccessibilityHelp:"), nsString(text))
}

func layoutInfoLabel(label objc.ID, y, width float64) float64 {
	innerWidth := width - 2*settingsInfoPadding
	label.Send(sel("setPreferredMaxLayoutWidth:"), innerWidth)
	size := send[CGSize](label.Send(sel("cell")), sel("cellSizeForBounds:"),
		CGRect{Size: CGSize{Width: innerWidth, Height: 1e6}})
	height := math.Ceil(size.Height)
	setFrame(label, settingsInfoPadding, y, innerWidth, height)
	return height
}

func (i *settingsInfo) toggleDetails() {
	if i.pinned {
		i.hide()
		return
	}
	i.show()
	if send[bool](i.view.Send(sel("window")), sel("isVisible")) {
		i.pinned = true
		// The settings window keeps keyboard focus while the path is read.
		i.button.Send(sel("setKeyEquivalent:"), nsString("\x1b"))
		i.button.Send(sel("setKeyEquivalentModifierMask:"), uint64(0))
	}
}

func (i *settingsInfo) show() {
	if i.popover == 0 || i.button.Send(sel("window")) == 0 {
		return
	}
	// Always (re)anchor the popover. Guarding this on isShown drops hints
	// when a previous close is still animating and isShown lags behind.
	showPopover(i.popover, i.button, bounds(i.button), uint64(settingsInfoPopoverEdge))
}

func (i *settingsInfo) hide() {
	if i.popover == 0 {
		return
	}
	// A quick return to the button must be able to pin the hint immediately.
	if i.detail != 0 && send[bool](i.popover, sel("animates")) {
		i.popover.Send(sel("setAnimates:"), false)
		defer i.popover.Send(sel("setAnimates:"), true)
	}
	i.popover.Send(sel("close"))
}

func (i *settingsInfo) close() {
	i.hover.stop()
	i.hide()
	if i.popover != 0 {
		i.popover.Send(sel("release"))
		i.popover = 0
	}
	if i.controller != 0 {
		i.controller.Send(sel("release"))
		i.controller = 0
	}
	if i.view != 0 {
		i.view.Send(sel("release"))
		i.view = 0
	}
	// The view owns both autoreleased labels.
	i.label = 0
	i.detail = 0
}

func settingsInfoPopoverWidth(text string) float64 {
	// NSPopover insets its content view, so leave extra room on top of the
	// measured text to avoid clipping the last glyphs of a single line.
	width := settingsTextWidth(text, systemFont(settingsInfoTextSize)) + 2*settingsInfoPadding + settingsInfoBubbleSlack
	return min(settingsInfoMaxWidth, max(settingsInfoMinWidth, math.Ceil(width)))
}

func (v *SettingsView) closeSettingsInfoButtons() {
	for _, button := range v.infoButtons {
		if info := settingsInfos[button]; info != nil {
			info.close()
			delete(settingsInfos, button)
		}
		button.Send(sel("release"))
	}
	v.infoButtons = nil
}
