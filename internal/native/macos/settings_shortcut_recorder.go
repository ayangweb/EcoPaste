//go:build darwin

package macos

import (
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

const (
	shortcutRecorderWidth   = 120.0
	shortcutRecorderHeight  = settingsControlHeight
	shortcutResetButtonSize = 20.0
	shortcutControlGap      = 8.0
	shortcutRecorderInset   = 14.0
	// shortcutLabelWidth leaves room for the recorder, reset button and switch
	// on the right side of a row.
	shortcutLabelWidth = settingsContentWidth - 2*settingsRowInset -
		shortcutRecorderWidth - shortcutResetButtonSize - settingsSwitchWidth -
		3*shortcutControlGap - 12
)

func shortcutRecorderX() float64 {
	return settingsContentX + settingsContentWidth - settingsRowInset -
		settingsSwitchWidth - shortcutControlGap - shortcutResetButtonSize -
		shortcutControlGap - shortcutRecorderWidth
}

func shortcutResetX() float64 {
	return shortcutRecorderX() + shortcutRecorderWidth + shortcutControlGap
}

type shortcutRecorder struct {
	owner          *SettingsView
	action         shortcut.Action
	path           string
	tab            string
	title          i18n.Key
	defaultBinding string
	control        objc.ID
	reset          objc.ID
	editable       bool
	value          string
	enabled        bool

	recording  bool
	draft      shortcutRecording
	submitting bool
	attempted  bool
	monitor    objc.ID

	chrome *inputChrome
}

var (
	registerShortcutRecorderOnce sync.Once
	shortcutRecorderClass        objc.Class
	shortcutRecorders            = map[objc.ID]*shortcutRecorder{}
	shortcutResetButtons         = map[objc.ID]*shortcutRecorder{}
)

// addShortcutRow adds one complete shortcut row: label (with optional info
// button), recorder or fixed binding field, reset button and enable switch.
// Fixed actions keep a disabled field and can still be toggled or reset.
func (v *SettingsView) addShortcutRow(content objc.ID, y float64, action shortcut.Action, infoKey i18n.Key) {
	registerShortcutRecorderOnce.Do(registerShortcutRecorderTargets)
	v.addLabelWidth(content, y, action.Label, shortcutLabelWidth)
	if infoKey != "" {
		v.addInfoAfterText(content, settingsContentX+settingsRowInset,
			y+settingsRowHeight/2, action.Label, systemFont(13), infoKey)
	}
	control := objc.ID(shortcutRecorderClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{
		Origin: CGPoint{
			X: shortcutRecorderX(),
			Y: y + (settingsRowHeight-shortcutRecorderHeight)/2,
		},
		Size: CGSize{Width: shortcutRecorderWidth, Height: shortcutRecorderHeight},
	})
	control.Send(sel("setAccessibilityElement:"), true)
	control.Send(sel("setAccessibilityRole:"), nsString("AXTextField"))
	control.Send(sel("setAccessibilityLabel:"), nsString(i18n.Tf(i18n.SettingsShortcutFieldA11y, i18n.T(action.Label))))

	recorder := &shortcutRecorder{
		owner:          v,
		action:         action,
		path:           shortcut.ActionPath(action.ID),
		tab:            v.currentTab,
		title:          action.Label,
		defaultBinding: shortcut.DefaultBinding(action, true),
		control:        control,
		editable:       action.Customizable,
	}
	recorder.chrome = newInputChrome(control, 0)
	shortcutRecorders[control] = recorder
	content.Send(sel("addSubview:"), control)
	control.Send(sel("release"))

	recorder.reset = newShortcutResetButton(recorder)
	recorder.reset.Send(sel("setFrame:"), CGRect{
		Origin: CGPoint{
			X: shortcutResetX(),
			Y: y + (settingsRowHeight-shortcutResetButtonSize)/2,
		},
		Size: CGSize{Width: shortcutResetButtonSize, Height: shortcutResetButtonSize},
	})
	content.Send(sel("addSubview:"), recorder.reset)
	recorder.reset.Send(sel("release"))

	v.addSwitchControl(content, y, action.Label, shortcut.ActionEnabledPath(action.ID),
		func(s presentation.SettingsValues) bool { return s.Shortcuts[action.ID].Enabled })

	v.shortcutRecorders = append(v.shortcutRecorders, recorder)
	recorder.refresh()
}

func newShortcutResetButton(recorder *shortcutRecorder) objc.ID {
	button := newSettingsIconButton("arrow.counterclockwise", shortcutResetButtonSize, true)
	button.Send(sel("setTarget:"), settingsTarget)
	button.Send(sel("setAction:"), sel("shortcutResetPressed:"))
	// The tooltip explains the outcome of the icon-only action, not just its name.
	applyText := func() {
		button.Send(sel("setToolTip:"), nsString(i18n.T(i18n.SettingsShortcutResetHelp)))
		button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.SettingsShortcutReset)))
		button.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.SettingsShortcutResetHelp)))
	}
	applyText()
	recorder.owner.bindText(applyText)
	shortcutResetButtons[button] = recorder
	return button
}

func (v *SettingsView) applyShortcuts(values presentation.SettingsValues) {
	for _, recorder := range v.shortcutRecorders {
		if recorder.recording {
			continue
		}
		value := values.Shortcuts[recorder.action.ID]
		recorder.value = value.Binding
		recorder.enabled = value.Enabled
		recorder.refresh()
	}
}

func (r *shortcutRecorder) helpText() string {
	if !r.editable {
		return i18n.T(i18n.ShortcutFixed)
	}
	return i18n.T(i18n.SettingsShortcutHelp)
}

func (r *shortcutRecorder) resetAvailable() bool {
	if r.recording {
		return false
	}
	return !r.enabled || (r.value != "" && !shortcut.Equal(r.value, r.defaultBinding))
}

func (r *shortcutRecorder) refresh() {
	help := r.helpText()
	r.control.Send(sel("setAccessibilityLabel:"),
		nsString(i18n.Tf(i18n.SettingsShortcutFieldA11y, i18n.T(r.title))))
	r.control.Send(sel("setAccessibilityHelp:"), nsString(help))
	r.control.Send(sel("setToolTip:"), nsString(help))
	if r.reset != 0 {
		r.reset.Send(sel("setEnabled:"), r.resetAvailable())
	}
	text, _, _ := r.presentation()
	r.control.Send(sel("setAccessibilityValue:"), nsString(text))
	r.control.Send(sel("setNeedsDisplay:"), true)
}

func (r *shortcutRecorder) presentation() (string, objc.ID, float64) {
	secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if r.recording {
		if text := r.draft.display(); text != "" {
			return text, objc.ID(classNSColor).Send(sel("controlAccentColor")), 13
		}
		return i18n.T(i18n.SettingsRecording), secondary, 11.5
	}
	if r.value != "" {
		text := formatShortcutGlyphs(r.value)
		if r.action.ID == "pasteNth" {
			text = pasteNthGlyphs(r.value)
		}
		if r.editable && r.enabled {
			return text, objc.ID(classNSColor).Send(sel("controlAccentColor")), 13
		}
		return text, secondary, 13
	}
	return i18n.T(i18n.SettingsShortcutIdle), secondary, 11.5
}

func (r *shortcutRecorder) beginRecording() {
	if r.recording || !r.editable {
		return
	}
	r.recording = true
	r.draft = shortcutRecording{}
	r.submitting = false
	r.attempted = false
	r.installBlurMonitor()
	r.owner.cx.Emit("suspendShortcuts", true)
	r.setFocusTarget(1)
	r.refresh()
}

func (r *shortcutRecorder) cancelRecording() {
	if !r.recording {
		return
	}
	r.recording = false
	r.draft = shortcutRecording{}
	r.submitting = false
	r.attempted = false
	r.removeBlurMonitor()
	r.refresh()
	r.owner.cx.Emit("suspendShortcuts", false)
}

func (r *shortcutRecorder) submitRecording(value string) {
	if !r.recording || r.submitting || r.attempted {
		return
	}
	r.submitting = true
	r.attempted = true
	r.refresh()
	r.owner.cx.Emit("change", presentation.SettingsChange{Path: r.path, Value: value})
}

func (r *shortcutRecorder) acceptRecording(value string) {
	r.submitting = false
	r.attempted = false
	r.value = value
	if !r.recording {
		r.refresh()
		return
	}
	r.recording = false
	r.draft = shortcutRecording{}
	r.removeBlurMonitor()
	r.refresh()
	r.setFocusTarget(0)
	if window := send[objc.ID](r.control, sel("window")); window != 0 {
		window.Send(sel("makeFirstResponder:"), objc.ID(0))
	}
}

func (r *shortcutRecorder) rejectRecording() {
	if !r.recording {
		return
	}
	r.submitting = false
	r.refresh()
}

func (r *shortcutRecorder) resetBinding() {
	if r.recording {
		return
	}
	r.owner.cx.Emit("change", presentation.SettingsChange{
		Path:  shortcut.ActionResetPath(r.action.ID),
		Value: true,
	})
}

func (r *shortcutRecorder) capture(event objc.ID) {
	if !r.recording || !r.editable {
		return
	}
	keyCode := send[uint16](event, sel("keyCode"))
	flags := uint64(send[uint](event, sel("modifierFlags")))
	r.draft.updateModifiers(shortcutModifiersFromFlags(flags))
	if keyCode == keyEscape {
		r.cancelRecording()
		if window := send[objc.ID](r.control, sel("window")); window != 0 {
			window.Send(sel("makeFirstResponder:"), objc.ID(0))
		}
		return
	}
	// Plain Delete/Backspace cannot be recorded; turning an action off uses
	// its switch instead of clearing the binding.
	if (keyCode == keyDelete || keyCode == keyForwardDelete) && flags&shortcutModifierMask() == 0 {
		return
	}
	name := shortcutKeyName(keyCode)
	if name == "" {
		name = shortcutCharacter(goString(send[objc.ID](event, sel("charactersIgnoringModifiers"))))
	}
	if name == "" {
		return
	}
	if !r.draft.holdsKey(name) {
		r.attempted = false
	}
	r.draft.press(name)
	r.refresh()
}

func (r *shortcutRecorder) installBlurMonitor() {
	if r.monitor != 0 {
		return
	}
	block := apple.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if !r.recording || r.pointInside(event) {
			return event
		}
		if window := send[objc.ID](r.control, sel("window")); window != 0 {
			window.Send(sel("makeFirstResponder:"), objc.ID(0))
		}
		return event
	})
	r.monitor = objc.ID(class("NSEvent")).Send(
		sel("addLocalMonitorForEventsMatchingMask:handler:"),
		uint64(1<<eventLeftMouseDown), objc.ID(block))
	block.Release()
}

func (r *shortcutRecorder) pointInside(event objc.ID) bool {
	window := send[objc.ID](r.control, sel("window"))
	eventWindow := send[objc.ID](event, sel("window"))
	if window == 0 || eventWindow != window {
		return false
	}
	point := send[CGPoint](event, sel("locationInWindow"))
	local := send[CGPoint](r.control, sel("convertPoint:fromView:"), point, objc.ID(0))
	rect := bounds(r.control)
	return local.X >= 0 && local.Y >= 0 && local.X <= rect.Size.Width && local.Y <= rect.Size.Height
}

func (r *shortcutRecorder) removeBlurMonitor() {
	if r.monitor == 0 {
		return
	}
	objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), r.monitor)
	r.monitor = 0
}

func shortcutModifiersFromFlags(flags uint64) []string {
	modifiers := make([]string, 0, 4)
	if flags&commandModifier != 0 {
		modifiers = append(modifiers, "command")
	}
	if flags&controlModifier != 0 {
		modifiers = append(modifiers, "control")
	}
	if flags&alternateModifier != 0 {
		modifiers = append(modifiers, "alt")
	}
	if flags&shiftModifier != 0 {
		modifiers = append(modifiers, "shift")
	}
	return modifiers
}

func shortcutModifierMask() uint64 {
	return commandModifier | controlModifier | alternateModifier | shiftModifier
}

func (r *shortcutRecorder) setFocusTarget(target float64) {
	if r.chrome != nil {
		r.chrome.syncFocus(target > 0)
	}
}

func (r *shortcutRecorder) setHoverTarget(target float64) {
	if !r.editable {
		return
	}
	if r.chrome != nil {
		r.chrome.setHoverTarget(target)
	}
}

func (r *shortcutRecorder) close() {
	if r.recording {
		r.recording = false
		r.removeBlurMonitor()
		r.owner.cx.Emit("suspendShortcuts", false)
	}
	if r.chrome != nil {
		r.chrome.close()
	}
}

func (v *SettingsView) closeShortcutRecorders() {
	for _, recorder := range v.shortcutRecorders {
		recorder.close()
		delete(shortcutRecorders, recorder.control)
		if recorder.reset != 0 {
			discardSettingsButton(recorder.reset)
			delete(shortcutResetButtons, recorder.reset)
		}
	}
	v.shortcutRecorders = nil
}

func registerShortcutRecorderTargets() {
	var err error
	shortcutRecorderClass, err = objc.RegisterClass("EcoPasteShortcutRecorder", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: drawShortcutRecorder},
			{Cmd: sel("acceptsFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				recorder := shortcutRecorders[self]
				return recorder != nil && recorder.editable
			}},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
				recorder := shortcutRecorders[self]
				return recorder != nil && recorder.editable
			}},
			{Cmd: sel("becomeFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				recorder := shortcutRecorders[self]
				if recorder == nil || !recorder.editable {
					return false
				}
				recorder.beginRecording()
				return true
			}},
			{Cmd: sel("resignFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				if recorder := shortcutRecorders[self]; recorder != nil {
					recorder.cancelRecording()
					recorder.setFocusTarget(0)
				}
				return true
			}},
			{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := shortcutRecorders[self]; recorder == nil || !recorder.editable {
					return
				}
				if window := send[objc.ID](self, sel("window")); window != 0 {
					window.Send(sel("makeFirstResponder:"), self)
				}
			}},
			{Cmd: sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				if recorder := shortcutRecorders[self]; recorder != nil {
					recorder.capture(event)
				}
			}},
			{Cmd: sel("keyUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				recorder := shortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return
				}
				keyCode := send[uint16](event, sel("keyCode"))
				name := shortcutKeyName(keyCode)
				if name == "" {
					name = shortcutCharacter(goString(send[objc.ID](event, sel("charactersIgnoringModifiers"))))
				}
				if recorder.draft.holdsKey(name) {
					if value := recorder.draft.complete(); value != "" {
						recorder.submitRecording(value)
					}
				}
				recorder.draft.release(name)
				flags := uint64(send[uint](event, sel("modifierFlags")))
				recorder.draft.updateModifiers(shortcutModifiersFromFlags(flags))
				recorder.refresh()
			}},
			{Cmd: sel("flagsChanged:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				recorder := shortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return
				}
				flags := uint64(send[uint](event, sel("modifierFlags")))
				next := shortcutModifiersFromFlags(flags)
				if shortcut.ModifiersReduced(recorder.draft.Modifiers(), next) {
					if value := recorder.draft.complete(); value != "" {
						recorder.submitRecording(value)
					}
				} else if len(next) > len(recorder.draft.Modifiers()) {
					recorder.attempted = false
				}
				recorder.draft.updateModifiers(next)
				recorder.refresh()
			}},
			{Cmd: sel("performKeyEquivalent:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) bool {
				recorder := shortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return false
				}
				recorder.capture(event)
				return true
			}},
			{Cmd: sel("cancelOperation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				recorder := shortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return
				}
				recorder.cancelRecording()
				if window := send[objc.ID](self, sel("window")); window != 0 {
					window.Send(sel("makeFirstResponder:"), objc.ID(0))
				}
			}},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, shortcutRecorderClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := shortcutRecorders[self]; recorder != nil {
					recorder.setHoverTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := shortcutRecorders[self]; recorder != nil {
					recorder.setHoverTarget(0)
				}
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, shortcutRecorderClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
	if err != nil {
		panic(err)
	}
}

func drawShortcutRecorder(self objc.ID, _ objc.SEL, _ CGRect) {
	recorder := shortcutRecorders[self]
	if recorder == nil {
		return
	}
	drawInputChrome(self)
	rect := bounds(self)
	rect.Size.Width -= 1
	rect.Size.Height -= 1

	text, color, size := recorder.presentation()
	if text == "" {
		return
	}
	left := shortcutRecorderInset
	right := rect.Size.Width - shortcutRecorderInset
	available := right - left
	if available <= 0 {
		return
	}
	font := objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, shortcutFontWeight(recorder))
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), color, nsString("NSColor"))
	measured := send[CGSize](nsString(text), sel("sizeWithAttributes:"), attributes)
	point := CGPoint{
		X: left + (available-measured.Width)/2,
		Y: (rect.Size.Height - measured.Height) / 2,
	}
	nsString(text).Send(sel("drawAtPoint:withAttributes:"), point, attributes)
}

func shortcutFontWeight(recorder *shortcutRecorder) float64 {
	if recorder.recording && recorder.draft.display() != "" {
		return 0.23
	}
	if !recorder.recording && recorder.editable && recorder.enabled && recorder.value != "" {
		return 0.23
	}
	return 0.0
}
