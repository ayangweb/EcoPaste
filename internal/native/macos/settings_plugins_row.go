//go:build darwin

package macos

import (
	"hash/fnv"
	"math"
	"strings"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo-icons-kubai"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	settingsPluginTileSize   = 32.0
	settingsPluginHeroTile   = 48.0
	settingsPluginTitleLine  = 18.0
	settingsPluginDescLine   = 15.0
	settingsPluginTitleSize  = 13.0
	settingsPluginDescSize   = 11.0
	settingsPluginRowInset   = 4.0
	settingsPluginRowRadius  = 9.0
	settingsPluginDotSize    = 8.0
	settingsPluginTagHeight  = 24.0
	settingsPluginTagRhythm  = 8.0
	settingsPluginTagPadding = 11.0
	settingsPluginTagText    = 12.0
)

type settingsPluginRowState struct {
	view       *SettingsView
	id         string
	hover      *transition
	pressed    bool
	switchView objc.ID
	linkView   objc.ID
}

var (
	registerSettingsPluginRowOnce sync.Once
	settingsPluginRowClass        objc.Class
	settingsPluginRows            = map[objc.ID]*settingsPluginRowState{}
)

func registerSettingsPluginRowClass() {
	registerSettingsPluginRowOnce.Do(func() {
		var err error
		settingsPluginRowClass, err = objc.RegisterClass("EcoPastePluginRow", class("NSView"), nil, nil, []objc.MethodDef{
			{Cmd: sel("isFlipped"), Fn: func(objc.ID, objc.SEL) bool { return true }},
			{Cmd: sel("drawRect:"), Fn: drawSettingsPluginRow},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, settingsPluginRowClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if state := settingsPluginRows[self]; state != nil {
					state.hover.setTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if state := settingsPluginRows[self]; state != nil {
					state.hover.setTarget(0)
					if state.pressed {
						state.pressed = false
						self.Send(sel("setNeedsDisplay:"), true)
					}
				}
			}},
			{Cmd: sel("mouseDown:"), Fn: settingsPluginRowMouseDown},
			{Cmd: sel("mouseDragged:"), Fn: settingsPluginRowMouseDragged},
			{Cmd: sel("mouseUp:"), Fn: settingsPluginRowMouseUp},
			{Cmd: sel("hitTest:"), Fn: settingsPluginRowHitTest},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
		if err != nil {
			panic(err)
		}
	})
}

func newSettingsPluginRow(view *SettingsView, id string, x, y, width, height float64) objc.ID {
	registerSettingsPluginRowClass()
	row := objc.ID(settingsPluginRowClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: width, Height: height},
	})
	settingsPluginRows[row] = &settingsPluginRowState{
		view:  view,
		id:    id,
		hover: newViewTransition(row),
	}
	return row
}

func drawSettingsPluginRow(self objc.ID, _ objc.SEL, _ CGRect) {
	state := settingsPluginRows[self]
	if state == nil {
		return
	}
	rect := bounds(self)
	if rect.Size.Width < 2*settingsPluginRowInset || rect.Size.Height < 6 {
		return
	}
	inner := CGRect{
		Origin: CGPoint{X: settingsPluginRowInset, Y: 3},
		Size:   CGSize{Width: rect.Size.Width - 2*settingsPluginRowInset, Height: rect.Size.Height - 6},
	}
	fill := settingsButtonNeutralFill(self, true, state.pressed, state.hover.value, 0, 0, 0.045, 0.07, 0.075, 0.11)
	if fill != 0 {
		fillRoundedRect(inner, settingsPluginRowRadius, fill)
	}
}

func settingsPluginRowEventInside(row, event objc.ID) bool {
	window := send[objc.ID](row, sel("window"))
	eventWindow := send[objc.ID](event, sel("window"))
	if window == 0 || eventWindow != window {
		return false
	}
	point := send[CGPoint](event, sel("locationInWindow"))
	local := send[CGPoint](row, sel("convertPoint:fromView:"), point, objc.ID(0))
	rect := bounds(row)
	return local.X >= 0 && local.Y >= 0 && local.X <= rect.Size.Width && local.Y <= rect.Size.Height
}

func settingsPluginRowMouseDown(self objc.ID, _ objc.SEL, _ objc.ID) {
	state := settingsPluginRows[self]
	if state == nil {
		return
	}
	state.pressed = true
	self.Send(sel("setNeedsDisplay:"), true)
}

func settingsPluginRowMouseDragged(self objc.ID, _ objc.SEL, event objc.ID) {
	state := settingsPluginRows[self]
	if state == nil {
		return
	}
	inside := settingsPluginRowEventInside(self, event)
	if state.pressed != inside {
		state.pressed = inside
		self.Send(sel("setNeedsDisplay:"), true)
	}
}

func settingsPluginRowMouseUp(self objc.ID, _ objc.SEL, event objc.ID) {
	state := settingsPluginRows[self]
	if state == nil {
		return
	}
	wasPressed := state.pressed
	state.pressed = false
	self.Send(sel("setNeedsDisplay:"), true)
	if wasPressed && settingsPluginRowEventInside(self, event) && state.view != nil {
		state.view.openPluginDetail(state.id)
	}
}

// hitTest keeps the row's controls interactive while routing clicks on any
// decorative content (icon, labels, chevron) to the row itself.
func settingsPluginRowHitTest(self objc.ID, _ objc.SEL, point CGPoint) objc.ID {
	state := settingsPluginRows[self]
	if state == nil {
		return 0
	}
	frame := send[CGRect](self, sel("frame"))
	if point.X < frame.Origin.X || point.X > frame.Origin.X+frame.Size.Width ||
		point.Y < frame.Origin.Y || point.Y > frame.Origin.Y+frame.Size.Height {
		return 0
	}
	for _, control := range []objc.ID{state.switchView, state.linkView} {
		if control == 0 {
			continue
		}
		child := send[CGRect](control, sel("frame"))
		x := frame.Origin.X + child.Origin.X
		y := frame.Origin.Y + child.Origin.Y
		if point.X >= x && point.X <= x+child.Size.Width && point.Y >= y && point.Y <= y+child.Size.Height {
			return control
		}
	}
	return self
}

func pluginNeutralFill(view objc.ID, light, dark float64) objc.ID {
	return settingsButtonNeutralFill(view, true, false, 0, light, dark, light, dark, light, dark)
}

func newPluginLabel(text string, x, y, width, height float64, font, color objc.ID, lines int) objc.ID {
	label := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(text))
	label.Send(sel("setFont:"), font)
	if color != 0 {
		label.Send(sel("setTextColor:"), color)
	}
	if lines == 1 {
		label.Send(sel("setLineBreakMode:"), int64(4))
		label.Send(sel("setMaximumNumberOfLines:"), int64(1))
	} else {
		label.Send(sel("setLineBreakMode:"), int64(0))
		label.Send(sel("setMaximumNumberOfLines:"), int64(lines))
	}
	label.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: width, Height: height},
	})
	return label
}

func pluginMediumFont(size float64) objc.ID {
	return objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, 0.23)
}

func pluginSemiboldFont(size float64) objc.ID {
	return objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, 0.3)
}

func pluginWrappedLines(text string, font objc.ID, width float64) int {
	if strings.TrimSpace(text) == "" || width <= 0 {
		return 0
	}
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
	rect := send[CGRect](nsString(text), sel("boundingRectWithSize:options:attributes:"),
		CGSize{Width: width, Height: 1e7}, uint64(1|2), attributes)
	lineHeight := fontLineHeight(font)
	if lineHeight <= 0 {
		lineHeight = 14
	}
	lines := int(math.Ceil(rect.Size.Height/lineHeight - 0.05))
	if lines < 1 {
		lines = 1
	}
	return lines
}

func pluginWrappedHeight(text string, font objc.ID, width, lineHeight float64) float64 {
	return float64(pluginWrappedLines(text, font, width)) * lineHeight
}

func addPluginDot(parent objc.ID, x, y float64, color objc.ID) objc.ID {
	dot := objc.ID(classNSBox).Send(sel("new"))
	dot.Send(sel("setBoxType:"), int64(4))
	dot.Send(sel("setTitlePosition:"), int64(0))
	dot.Send(sel("setBorderWidth:"), 0.0)
	dot.Send(sel("setCornerRadius:"), settingsPluginDotSize/2)
	dot.Send(sel("setFillColor:"), color)
	dot.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: settingsPluginDotSize, Height: settingsPluginDotSize},
	})
	dot.Send(sel("setAccessibilityHidden:"), true)
	parent.Send(sel("addSubview:"), dot)
	dot.Send(sel("release"))
	return dot
}

func pluginTagWidth(text string) float64 {
	return math.Ceil(settingsTextWidth(text, systemFont(settingsPluginTagText))) + 2*settingsPluginTagPadding + 6
}

func addPluginTag(parent objc.ID, x, y float64, text string) float64 {
	width := pluginTagWidth(text)
	tag := objc.ID(classNSBox).Send(sel("new"))
	tag.Send(sel("setBoxType:"), int64(4))
	tag.Send(sel("setTitlePosition:"), int64(0))
	tag.Send(sel("setBorderWidth:"), 0.0)
	tag.Send(sel("setCornerRadius:"), settingsPluginTagHeight/2)
	tag.Send(sel("setFillColor:"), pluginNeutralFill(parent, 0.055, 0.09))
	tag.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: width, Height: settingsPluginTagHeight},
	})
	label := newPluginLabel(text, settingsPluginTagPadding, 4, width-2*settingsPluginTagPadding, 16,
		systemFont(settingsPluginTagText), objc.ID(classNSColor).Send(sel("labelColor")), 1)
	tag.Send(sel("addSubview:"), label)
	parent.Send(sel("addSubview:"), tag)
	tag.Send(sel("release"))
	return width
}

type pluginTint struct {
	r, g, b float64
	color   core.Color
}

var pluginTints = []pluginTint{
	{0x00 / 255.0, 0x7A / 255.0, 0xFF / 255.0, core.RGB(0x007AFF)},
	{0x58 / 255.0, 0x56 / 255.0, 0xD6 / 255.0, core.RGB(0x5856D6)},
	{0xFF / 255.0, 0x95 / 255.0, 0x00 / 255.0, core.RGB(0xFF9500)},
	{0x34 / 255.0, 0xC7 / 255.0, 0x59 / 255.0, core.RGB(0x34C759)},
	{0xAF / 255.0, 0x52 / 255.0, 0xDE / 255.0, core.RGB(0xAF52DE)},
	{0x30 / 255.0, 0xB0 / 255.0, 0xC7 / 255.0, core.RGB(0x30B0C7)},
}

func pluginTintFor(id string) pluginTint {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(id))
	return pluginTints[int(hash.Sum32()%uint32(len(pluginTints)))]
}

// addPluginIconTile draws a rounded tinted tile with a Kubai glyph. Passing a
// nil tint uses the neutral empty-state treatment.
func (v *SettingsView) addPluginIconTile(document objc.ID, x, y, size float64, tint *pluginTint, symbol func() *kubai.Symbol) {
	tile := objc.ID(classNSBox).Send(sel("new"))
	tile.Send(sel("setBoxType:"), int64(4))
	tile.Send(sel("setTitlePosition:"), int64(0))
	tile.Send(sel("setBorderWidth:"), 0.0)
	tile.Send(sel("setCornerRadius:"), size*0.25)
	if tint != nil {
		tile.Send(sel("setFillColor:"), objc.ID(classNSColor).Send(sel("colorWithSRGBRed:green:blue:alpha:"),
			tint.r, tint.g, tint.b, 0.16))
	} else {
		tile.Send(sel("setFillColor:"), pluginNeutralFill(document, 0.055, 0.09))
	}
	tile.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: x, Y: y},
		Size:   CGSize{Width: size, Height: size},
	})
	document.Send(sel("addSubview:"), tile)
	tile.Send(sel("release"))

	iconSize := math.Round(size * 0.56)
	color := core.RGB(0x8E8E93)
	if tint != nil {
		color = tint.color
	}
	sizePt := core.Pt(core.Points(iconSize))
	icon := nsgo.NewView(func(*core.Scope) core.Node {
		return core.View{
			Style: core.Style{
				Width:          sizePt,
				Height:         sizePt,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{
				kubai.Icon{
					Symbol: symbol(),
					Size:   core.Points(iconSize),
					Color:  color,
				},
			},
		}
	})
	view := objc.ID(icon.Handle())
	view.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{X: x + (size-iconSize)/2, Y: y + (size-iconSize)/2},
		Size:   CGSize{Width: iconSize, Height: iconSize},
	})
	document.Send(sel("addSubview:"), view)
	v.pluginIcons = append(v.pluginIcons, icon)
}
