//go:build darwin

package macos

import (
	"math"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// The plugin filter bar follows HeroUI's pill-style Tabs: a soft rounded track
// with a raised indicator that slides behind the selected label. AppKit's
// NSSegmentedControl cannot express the floating indicator or its slide
// transition, so the control is drawn in a small custom view. Height stays at
// settingsControlHeight to match every other control in the settings window.
const (
	settingsPluginFilterPadding         = 2.0
	settingsPluginFilterTextSize        = 12.0
	settingsPluginFilterTextWeight      = 0.23
	settingsPluginFilterTrackingOptions = 1 | 128 // mouse entered/exited, active always
)

type settingsPluginFilterTabsState struct {
	view     *SettingsView
	labels   []string
	selected int
	hover    int
	focused  bool
	slide    *transition
	hovers   [3]*transition
}

var (
	registerSettingsPluginFilterTabsOnce sync.Once
	settingsPluginFilterTabsClass        objc.Class
	settingsPluginFilterTabsByView       = map[objc.ID]*settingsPluginFilterTabsState{}
)

func registerSettingsPluginFilterTabsClass() {
	registerSettingsPluginFilterTabsOnce.Do(func() {
		var err error
		settingsPluginFilterTabsClass, err = objc.RegisterClass("EcoPastePluginFilterTabs", class("NSView"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("isFlipped"), Fn: func(objc.ID, objc.SEL) bool { return true }},
				{Cmd: sel("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
				{Cmd: sel("drawRect:"), Fn: drawSettingsPluginFilterTabs},
				{Cmd: sel("updateTrackingAreas"), Fn: settingsPluginFilterUpdateTracking},
				{Cmd: sel("mouseEntered:"), Fn: settingsPluginFilterMouseTracking},
				{Cmd: sel("mouseExited:"), Fn: settingsPluginFilterMouseTracking},
				{Cmd: sel("mouseDown:"), Fn: settingsPluginFilterMouseDown},
				{Cmd: sel("keyDown:"), Fn: settingsPluginFilterKeyDown},
				{Cmd: sel("becomeFirstResponder"), Fn: settingsPluginFilterBecomeFirstResponder},
				{Cmd: sel("resignFirstResponder"), Fn: settingsPluginFilterResignFirstResponder},
				{Cmd: sel("accessibilityValue"), Fn: settingsPluginFilterAccessibilityValue},
				{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
					sendSuper[objc.ID](self, settingsPluginFilterTabsClass, sel("viewDidChangeEffectiveAppearance"))
					self.Send(sel("setNeedsDisplay:"), true)
				}},
			})
		if err != nil {
			panic(err)
		}
	})
}

func newSettingsPluginFilterTabs(view *SettingsView, x, y, width, height float64) objc.ID {
	registerSettingsPluginFilterTabsClass()
	tabs := objc.ID(settingsPluginFilterTabsClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: width, Height: height},
	})
	labels := []string{
		i18n.T(i18n.SettingsPluginsFilterAll),
		i18n.T(i18n.SettingsPluginsFilterInstalled),
		i18n.T(i18n.SettingsPluginsFilterAvailable),
	}
	selected := view.pluginFilter
	if selected < 0 || selected >= len(labels) {
		selected = 0
	}
	state := &settingsPluginFilterTabsState{
		view:     view,
		labels:   labels,
		selected: selected,
		hover:    -1,
		slide:    newViewTransition(tabs),
	}
	state.slide.value = float64(selected)
	state.slide.target = float64(selected)
	for index := range state.hovers {
		state.hovers[index] = newViewTransition(tabs)
	}
	settingsPluginFilterTabsByView[tabs] = state
	tabs.Send(sel("setAccessibilityElement:"), true)
	tabs.Send(sel("setAccessibilityRole:"), nsString("AXTabGroup"))
	tabs.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsPluginsFilterA11y)))
	tabs.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.SettingsPluginsFilterHelp)))
	return tabs
}

func (s *settingsPluginFilterTabsState) stop() {
	s.slide.stop()
	for _, hover := range s.hovers {
		hover.stop()
	}
}

// selectFilter moves the indicator and selection state to index. The settings
// page updates pluginFilter before calling this so the control and the list
// always agree.
func (s *settingsPluginFilterTabsState) selectFilter(index int) {
	if index < 0 || index >= len(s.labels) || index == s.selected {
		return
	}
	s.selected = index
	if s.hover == index {
		s.hover = -1
	}
	s.syncHovers()
	target := float64(index)
	if reduceMotionEnabled() {
		s.slide.snap(target)
		return
	}
	s.slide.setTarget(target)
}

func (s *settingsPluginFilterTabsState) setHover(index int) {
	if index < 0 || index >= len(s.labels) || index == s.selected {
		index = -1
	}
	if index == s.hover {
		return
	}
	s.hover = index
	s.syncHovers()
}

func (s *settingsPluginFilterTabsState) syncHovers() {
	for index, hover := range s.hovers {
		target := 0.0
		if index == s.hover && index != s.selected {
			target = 1
		}
		if reduceMotionEnabled() {
			hover.snap(target)
		} else {
			hover.setTarget(target)
		}
	}
}

func settingsPluginFilterUpdateTracking(self objc.ID, _ objc.SEL) {
	sendSuper[objc.ID](self, settingsPluginFilterTabsClass, sel("updateTrackingAreas"))
	areas := self.Send(sel("trackingAreas"))
	count := int(send[uint](areas, sel("count")))
	for index := 0; index < count; index++ {
		area := areas.Send(sel("objectAtIndex:"), uint(index))
		if send[objc.ID](area, sel("owner")) == self &&
			send[uint64](area, sel("options")) == settingsPluginFilterTrackingOptions {
			return
		}
	}
	rect := bounds(self)
	slotWidth := (rect.Size.Width - 2*settingsPluginFilterPadding) / 3
	if slotWidth <= 0 {
		return
	}
	// One tracking area per slot lets mouseEntered/mouseExited fire when the
	// pointer crosses between labels; the whole-view hover tracking used by
	// buttons would only report entering and leaving the control.
	for index := range 3 {
		areaRect := CGRect{
			Origin: CGPoint{
				X: rect.Origin.X + settingsPluginFilterPadding + float64(index)*slotWidth,
				Y: rect.Origin.Y,
			},
			Size: CGSize{Width: slotWidth, Height: rect.Size.Height},
		}
		area := objc.ID(class("NSTrackingArea")).Send(sel("alloc")).
			Send(sel("initWithRect:options:owner:userInfo:"), areaRect, settingsPluginFilterTrackingOptions, self, objc.ID(0))
		self.Send(sel("addTrackingArea:"), area)
		area.Send(sel("release"))
	}
}

func settingsPluginFilterMouseTracking(self objc.ID, _ objc.SEL, event objc.ID) {
	state := settingsPluginFilterTabsByView[self]
	if state == nil {
		return
	}
	state.setHover(settingsPluginFilterIndexAtEvent(self, event))
}

func settingsPluginFilterMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	state := settingsPluginFilterTabsByView[self]
	if state == nil || state.view == nil {
		return
	}
	if index := settingsPluginFilterIndexAtEvent(self, event); index >= 0 {
		state.view.setPluginFilter(index)
	}
}

func settingsPluginFilterKeyDown(self objc.ID, _ objc.SEL, event objc.ID) {
	state := settingsPluginFilterTabsByView[self]
	if state == nil || state.view == nil {
		return
	}
	if send[uint](event, sel("modifierFlags"))&(1<<18|1<<19|1<<20) != 0 {
		sendSuper[objc.ID](self, settingsPluginFilterTabsClass, sel("keyDown:"), event)
		return
	}
	next := state.selected
	switch send[uint16](event, sel("keyCode")) {
	case 123: // left arrow
		next--
	case 124: // right arrow
		next++
	default:
		sendSuper[objc.ID](self, settingsPluginFilterTabsClass, sel("keyDown:"), event)
		return
	}
	if next >= 0 && next < len(state.labels) && next != state.selected {
		state.view.setPluginFilter(next)
	}
}

func settingsPluginFilterBecomeFirstResponder(self objc.ID, _ objc.SEL) bool {
	accepted := sendSuper[bool](self, settingsPluginFilterTabsClass, sel("becomeFirstResponder"))
	if state := settingsPluginFilterTabsByView[self]; state != nil && accepted {
		state.focused = true
		self.Send(sel("setNeedsDisplay:"), true)
	}
	return accepted
}

func settingsPluginFilterResignFirstResponder(self objc.ID, _ objc.SEL) bool {
	accepted := sendSuper[bool](self, settingsPluginFilterTabsClass, sel("resignFirstResponder"))
	if state := settingsPluginFilterTabsByView[self]; state != nil && accepted {
		state.focused = false
		self.Send(sel("setNeedsDisplay:"), true)
	}
	return accepted
}

func settingsPluginFilterAccessibilityValue(self objc.ID, _ objc.SEL) objc.ID {
	state := settingsPluginFilterTabsByView[self]
	if state == nil || state.selected < 0 || state.selected >= len(state.labels) {
		return nsString("")
	}
	return nsString(state.labels[state.selected])
}

func settingsPluginFilterIndexAtEvent(view objc.ID, event objc.ID) int {
	if event == 0 {
		return -1
	}
	point := send[CGPoint](event, sel("locationInWindow"))
	local := send[CGPoint](view, sel("convertPoint:fromView:"), point, objc.ID(0))
	return settingsPluginFilterIndexAtPoint(bounds(view), local)
}

func settingsPluginFilterIndexAtPoint(rect CGRect, point CGPoint) int {
	if rect.Size.Width <= 2*settingsPluginFilterPadding || rect.Size.Height <= 0 {
		return -1
	}
	if point.X < rect.Origin.X || point.X > rect.Origin.X+rect.Size.Width ||
		point.Y < rect.Origin.Y || point.Y > rect.Origin.Y+rect.Size.Height {
		return -1
	}
	innerWidth := rect.Size.Width - 2*settingsPluginFilterPadding
	x := point.X - rect.Origin.X - settingsPluginFilterPadding
	if x < 0 || x > innerWidth {
		return -1
	}
	index := int(x / (innerWidth / 3))
	if index >= 3 {
		index = 2
	}
	return index
}

func drawSettingsPluginFilterTabs(self objc.ID, _ objc.SEL, _ CGRect) {
	state := settingsPluginFilterTabsByView[self]
	if state == nil || len(state.labels) == 0 {
		return
	}
	rect := bounds(self)
	if rect.Size.Width < 2*settingsPluginFilterPadding+3 || rect.Size.Height < 2*settingsPluginFilterPadding+2 {
		return
	}
	trackRadius := rect.Size.Height / 2
	fillRoundedRect(rect, trackRadius, pluginNeutralFill(self, 0.06, 0.085))
	strokeRoundedRect(insetRect(rect, 0.25), trackRadius-0.25, 0.5, pluginNeutralFill(self, 0.045, 0.06))

	inner := insetRect(rect, settingsPluginFilterPadding)
	slotWidth := inner.Size.Width / float64(len(state.labels))
	slotHeight := inner.Size.Height
	slotRadius := slotHeight / 2
	slotRect := func(index int) CGRect {
		return CGRect{
			Origin: CGPoint{X: inner.Origin.X + float64(index)*slotWidth, Y: inner.Origin.Y},
			Size:   CGSize{Width: slotWidth, Height: slotHeight},
		}
	}

	for index := range state.labels {
		amount := state.hovers[index].value
		if index == state.selected || amount <= transitionSettle {
			continue
		}
		fillRoundedRect(slotRect(index), slotRadius, pluginNeutralFill(self, 0.04*amount, 0.055*amount))
	}

	position := min(max(state.slide.value, 0), float64(len(state.labels)-1))
	indicator := CGRect{
		Origin: CGPoint{X: inner.Origin.X + position*slotWidth, Y: inner.Origin.Y},
		Size:   CGSize{Width: slotWidth, Height: slotHeight},
	}
	dark := settingsPopupDark(self)
	indicatorFill := objc.ID(classNSColor).Send(sel("whiteColor"))
	shadowAlpha := 0.16
	indicatorBorder := 0.055
	if dark {
		indicatorFill = objc.ID(classNSColor).Send(sel("whiteColor")).Send(sel("colorWithAlphaComponent:"), 0.16)
		shadowAlpha = 0.50
		indicatorBorder = 0.075
	}
	graphics := objc.ID(class("NSGraphicsContext"))
	graphics.Send(sel("saveGraphicsState"))
	shadow := objc.ID(class("NSShadow")).Send(sel("alloc")).Send(sel("init"))
	shadow.Send(sel("setShadowOffset:"), CGSize{Width: 0, Height: -1})
	shadow.Send(sel("setShadowBlurRadius:"), 2.5)
	shadow.Send(sel("setShadowColor:"),
		objc.ID(classNSColor).Send(sel("blackColor")).Send(sel("colorWithAlphaComponent:"), shadowAlpha))
	shadow.Send(sel("set"))
	fillRoundedRect(indicator, slotRadius, indicatorFill)
	graphics.Send(sel("restoreGraphicsState"))
	shadow.Send(sel("release"))
	strokeRoundedRect(insetRect(indicator, 0.25), slotRadius-0.25, 0.5, pluginNeutralFill(self, indicatorBorder, indicatorBorder))

	labelColor := objc.ID(classNSColor).Send(sel("labelColor"))
	secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	font := objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), settingsPluginFilterTextSize, settingsPluginFilterTextWeight)
	for index, label := range state.labels {
		active := 1 - math.Min(1, math.Abs(state.slide.value-float64(index)))
		mix := active
		if hover := state.hovers[index].value; hover > 0 && active < 1 {
			mix = min(1, active+(1-active)*hover*0.6)
		}
		color := secondary
		if mix > 0 {
			color = blendColors(secondary, labelColor, mix)
		}
		attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
		attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
		attributes.Send(sel("setObject:forKey:"), color, nsString("NSColor"))
		size := send[CGSize](nsString(label), sel("sizeWithAttributes:"), attributes)
		slot := slotRect(index)
		point := CGPoint{
			X: slot.Origin.X + (slotWidth-size.Width)/2,
			Y: slot.Origin.Y + (slotHeight-size.Height)/2,
		}
		nsString(label).Send(sel("drawAtPoint:withAttributes:"), point, attributes)
	}

	if state.focused {
		if window := self.Send(sel("window")); window != 0 && send[bool](window, sel("isKeyWindow")) {
			strokeRoundedRect(insetRect(rect, settingsButtonFocusInset), trackRadius-settingsButtonFocusInset, settingsButtonFocusWidth,
				objc.ID(classNSColor).Send(sel("keyboardFocusIndicatorColor")))
		}
	}
}
