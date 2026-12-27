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

// The item shortcut editor is a popover beside the panel, mirroring the note
// editor so editing a row never covers the history list.
const (
	itemShortcutPopoverWidth   = 300.0
	itemShortcutPopoverPadding = popoverContentPadding
	itemShortcutTitleHeight    = 17.0
	itemShortcutTitleGap       = 6.0
	itemShortcutHintHeight     = 34.0
	itemShortcutHintGap        = 8.0
	itemShortcutFieldWidth     = 200.0
	itemShortcutFieldHeight    = shortcutRecorderHeight
	itemShortcutFieldGap       = 8.0
	itemShortcutErrorHeight    = 40.0
	itemShortcutErrorGap       = 8.0
	itemShortcutButtonHeight   = 30.0
	itemShortcutButtonWidth    = 88.0
)

func itemShortcutPopoverHeight() float64 {
	return itemShortcutPopoverPadding*2 + itemShortcutTitleHeight + itemShortcutTitleGap +
		itemShortcutHintHeight + itemShortcutHintGap + itemShortcutFieldHeight +
		itemShortcutFieldGap + itemShortcutErrorHeight + itemShortcutErrorGap +
		itemShortcutButtonHeight
}

type itemShortcutRecorder struct {
	panel      *Panel
	control    objc.ID
	recording  bool
	submitting bool
	attempted  bool
	draft      shortcutRecording
	monitor    objc.ID
	chrome     *inputChrome
}

var (
	registerItemShortcutPopoverOnce  sync.Once
	registerItemShortcutRecorderOnce sync.Once
	itemShortcutControllerClass      objc.Class
	itemShortcutPopoverTarget        objc.ID
	itemShortcutRecorderClass        objc.Class

	panelsByItemShortcutController = map[objc.ID]*Panel{}
	panelsByItemShortcutPopover    = map[objc.ID]*Panel{}
	itemShortcutRecorders          = map[objc.ID]*itemShortcutRecorder{}
)

func registerItemShortcutPopoverClass() error {
	var err error
	itemShortcutControllerClass, err = objc.RegisterClass("EcoPasteItemShortcutPopoverController",
		class("NSViewController"), nil, nil, nil)
	if err != nil {
		return err
	}
	target, err := objc.RegisterClass("EcoPasteItemShortcutPopoverTarget", class("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("itemShortcutClosePressed:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				if p := itemShortcutActivePanel(); p != nil {
					p.dismissItemShortcutPopover(true)
				}
			}},
			{Cmd: sel("popoverDidClose:"), Fn: panelItemShortcutPopoverDidClose},
			{Cmd: sel("popoverDidShow:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				if p := panelsByItemShortcutPopover[send[objc.ID](note, sel("object"))]; p != nil {
					p.focusItemShortcutRecorder()
				}
			}},
		})
	if err != nil {
		return err
	}
	itemShortcutPopoverTarget = objc.ID(target).Send(sel("new"))
	return nil
}

func registerItemShortcutRecorderClass() error {
	var err error
	itemShortcutRecorderClass, err = objc.RegisterClass("EcoPastePanelItemShortcutRecorder", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: drawItemShortcutRecorder},
			{Cmd: sel("acceptsFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				return itemShortcutRecorders[self] != nil
			}},
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
				return itemShortcutRecorders[self] != nil
			}},
			{Cmd: sel("becomeFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				if recorder := itemShortcutRecorders[self]; recorder != nil {
					recorder.beginRecording()
				}
				return true
			}},
			{Cmd: sel("resignFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
				if recorder := itemShortcutRecorders[self]; recorder != nil {
					recorder.cancelRecording()
					recorder.setFocusTarget(0)
				}
				return true
			}},
			{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if window := send[objc.ID](self, sel("window")); window != 0 {
					window.Send(sel("makeFirstResponder:"), self)
				}
			}},
			{Cmd: sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				if recorder := itemShortcutRecorders[self]; recorder != nil {
					recorder.capture(event)
				}
			}},
			{Cmd: sel("keyUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				recorder := itemShortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return
				}
				keyCode := send[uint16](event, sel("keyCode"))
				name := shortcutKeyName(keyCode)
				if name == "" {
					name = shortcutCharacter(goString(send[objc.ID](event, sel("charactersIgnoringModifiers"))))
				}
				if recorder.draft.holdsKey(name) {
					if value := recorder.draft.completeFor(shortcut.ScopeGlobal); value != "" {
						recorder.submitRecording(value)
					}
				}
				recorder.draft.release(name)
				flags := uint64(send[uint](event, sel("modifierFlags")))
				recorder.draft.updateModifiers(shortcutModifiersFromFlags(flags))
				recorder.refresh()
			}},
			{Cmd: sel("flagsChanged:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				recorder := itemShortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return
				}
				flags := uint64(send[uint](event, sel("modifierFlags")))
				next := shortcutModifiersFromFlags(flags)
				if shortcut.ModifiersReduced(recorder.draft.Modifiers(), next) {
					if value := recorder.draft.completeFor(shortcut.ScopeGlobal); value != "" {
						recorder.submitRecording(value)
					}
				} else if len(next) > len(recorder.draft.Modifiers()) {
					recorder.attempted = false
				}
				recorder.draft.updateModifiers(next)
				recorder.refresh()
			}},
			{Cmd: sel("performKeyEquivalent:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) bool {
				recorder := itemShortcutRecorders[self]
				if recorder == nil || !recorder.recording {
					return false
				}
				recorder.capture(event)
				return true
			}},
			{Cmd: sel("cancelOperation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := itemShortcutRecorders[self]; recorder != nil && recorder.panel != nil {
					recorder.panel.dismissItemShortcutPopover(true)
				}
			}},
			{Cmd: sel("updateTrackingAreas"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, itemShortcutRecorderClass, sel("updateTrackingAreas"))
				ensureHoverTracking(self)
			}},
			{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := itemShortcutRecorders[self]; recorder != nil {
					recorder.setHoverTarget(1)
				}
			}},
			{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
				if recorder := itemShortcutRecorders[self]; recorder != nil {
					recorder.setHoverTarget(0)
				}
			}},
			{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
				sendSuper[objc.ID](self, itemShortcutRecorderClass, sel("viewDidChangeEffectiveAppearance"))
				self.Send(sel("setNeedsDisplay:"), true)
			}},
		})
	return err
}

func itemShortcutActivePanel() *Panel {
	for _, p := range panelsByItemShortcutPopover {
		if p.itemShortcutPopoverActive() {
			return p
		}
	}
	return nil
}

func (p *Panel) itemShortcutRecorder() *itemShortcutRecorder {
	if p.itemShortcutField == 0 {
		return nil
	}
	return itemShortcutRecorders[p.itemShortcutField]
}

func (p *Panel) buildItemShortcutPopover() {
	registerItemShortcutRecorderOnce.Do(func() {
		if err := registerItemShortcutRecorderClass(); err != nil {
			panic(err)
		}
	})
	width := itemShortcutPopoverWidth
	height := itemShortcutPopoverHeight()
	view := newPopoverContentView(width, height)
	p.itemShortcutView = view

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.ItemShortcutTitle)))
	title.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), 13.0))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	view.Send(sel("addSubview:"), title)
	p.itemShortcutTitle = title

	hint := objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(i18n.T(i18n.ItemShortcutDescription)))
	hint.Send(sel("setFont:"), systemFont(11))
	hint.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	view.Send(sel("addSubview:"), hint)
	p.itemShortcutHint = hint

	control := objc.ID(itemShortcutRecorderClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	control.Send(sel("setAccessibilityElement:"), true)
	control.Send(sel("setAccessibilityRole:"), nsString("AXTextField"))
	recorder := &itemShortcutRecorder{panel: p, control: control}
	recorder.chrome = newInputChrome(control, 0)
	itemShortcutRecorders[control] = recorder
	view.Send(sel("addSubview:"), control)
	p.itemShortcutField = control

	errLabel := objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(""))
	errLabel.Send(sel("setFont:"), systemFont(11))
	errLabel.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("systemRedColor")))
	view.Send(sel("addSubview:"), errLabel)
	p.itemShortcutErrorLabel = errLabel

	closeButton := itemShortcutButton(i18n.T(i18n.ItemShortcutClose), "itemShortcutClosePressed:")
	view.Send(sel("addSubview:"), closeButton)
	p.itemShortcutClose = closeButton
	closeButton.Send(sel("release"))

	layoutItemShortcutPopover(p, width, height)

	controller := objc.ID(itemShortcutControllerClass).Send(sel("new"))
	controller.Send(sel("setView:"), view)
	panelsByItemShortcutController[controller] = p
	p.itemShortcutController = controller

	popover := objc.ID(class("NSPopover")).Send(sel("new"))
	popover.Send(sel("setBehavior:"), int64(1))
	popover.Send(sel("setAnimates:"), true)
	popover.Send(sel("setContentViewController:"), controller)
	setPopoverContentSize(popover, view, width, height)
	popover.Send(sel("setDelegate:"), itemShortcutPopoverTarget)
	p.itemShortcutPopover = popover
	panelsByItemShortcutPopover[popover] = p
}

func itemShortcutButton(title, action string) objc.ID {
	button := objc.ID(class("NSButton")).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	button.Send(sel("setTitle:"), nsString(title))
	button.Send(sel("setBezelStyle:"), int64(1))
	button.Send(sel("setControlSize:"), int64(0))
	button.Send(sel("setFont:"), systemFont(13))
	button.Send(sel("setBezelColor:"), objc.ID(classNSColor).Send(sel("controlAccentColor")))
	button.Send(sel("setTarget:"), itemShortcutPopoverTarget)
	button.Send(sel("setAction:"), sel(action))
	return button
}

func layoutItemShortcutPopover(p *Panel, width, height float64) {
	inner := width - 2*itemShortcutPopoverPadding
	buttonY := itemShortcutPopoverPadding
	errorY := buttonY + itemShortcutButtonHeight + itemShortcutErrorGap
	fieldY := errorY + itemShortcutErrorHeight + itemShortcutFieldGap
	hintY := fieldY + itemShortcutFieldHeight + itemShortcutHintGap
	titleY := hintY + itemShortcutHintHeight + itemShortcutTitleGap

	setFrame(p.itemShortcutTitle, itemShortcutPopoverPadding, titleY, inner, itemShortcutTitleHeight)
	setFrame(p.itemShortcutHint, itemShortcutPopoverPadding, hintY, inner, itemShortcutHintHeight)
	setFrame(p.itemShortcutField, itemShortcutPopoverPadding, fieldY, itemShortcutFieldWidth, itemShortcutFieldHeight)
	setFrame(p.itemShortcutErrorLabel, itemShortcutPopoverPadding, errorY, inner, itemShortcutErrorHeight)
	buttonX := width - itemShortcutPopoverPadding - itemShortcutButtonWidth
	setFrame(p.itemShortcutClose, buttonX, buttonY, itemShortcutButtonWidth, itemShortcutButtonHeight)
}

func (p *Panel) refreshItemShortcutPopoverText() {
	if p.itemShortcutTitle == 0 || p.itemShortcutField == 0 {
		return
	}
	p.itemShortcutTitle.Send(sel("setStringValue:"), nsString(i18n.T(i18n.ItemShortcutTitle)))
	p.itemShortcutHint.Send(sel("setStringValue:"), nsString(i18n.T(i18n.ItemShortcutDescription)))
	p.itemShortcutClose.Send(sel("setTitle:"), nsString(i18n.T(i18n.ItemShortcutClose)))
	p.itemShortcutErrorLabel.Send(sel("setStringValue:"), nsString(p.itemShortcutErrorText))
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.refresh()
	}
}

func (p *Panel) itemShortcutPopoverActive() bool {
	return p.itemShortcutPopover != 0 && send[bool](p.itemShortcutPopover, sel("isShown"))
}

func (p *Panel) showItemShortcutPopover(rowID string) {
	if p.itemShortcutPopover == 0 || p.itemShortcutField == 0 {
		return
	}
	if p.itemShortcutPopoverActive() {
		p.dismissItemShortcutPopover(true)
		return
	}
	if rowID == "" {
		rowID = p.selection
	}
	if rowID == "" {
		return
	}
	value := ""
	for _, row := range p.rows {
		if row.ID == rowID {
			value = row.Shortcut
			break
		}
	}
	p.itemShortcutTargetID = rowID
	p.itemShortcutValue = value
	p.itemShortcutErrorText = ""
	p.itemShortcutSubmitting = false
	p.itemShortcutClosing = false
	p.itemShortcutFocusDone = false
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.prepareForShow()
	}
	p.refreshItemShortcutPopoverText()
	rect, edge := p.itemShortcutPopoverAnchor(rowID)
	showPopover(p.itemShortcutPopover, p.view, rect, edge)
}

func (p *Panel) focusItemShortcutRecorder() {
	if p.itemShortcutField == 0 || p.itemShortcutFocusDone || !p.itemShortcutPopoverActive() {
		return
	}
	window := send[objc.ID](p.itemShortcutField, sel("window"))
	if window == 0 {
		return
	}
	window.Send(sel("makeKeyWindow"))
	if !send[bool](window, sel("isKeyWindow")) {
		return
	}
	if send[objc.ID](window, sel("firstResponder")) == p.itemShortcutField {
		window.Send(sel("makeFirstResponder:"), objc.ID(0))
	}
	window.Send(sel("makeFirstResponder:"), p.itemShortcutField)
	p.itemShortcutFocusDone = true
}

func (p *Panel) itemShortcutPopoverAnchor(rowID string) (CGRect, uint64) {
	frame := bounds(p.view)
	centerY := frame.Size.Height / 2
	if index := p.rowIndex(rowID); index >= 0 {
		rowRect := send[CGRect](p.table, sel("rectOfRow:"), int64(index))
		inView := send[CGRect](p.table, sel("convertRect:toView:"), rowRect, p.view)
		centerY = inView.Origin.Y + inView.Size.Height/2
	}
	centerY = min(max(centerY, 0), frame.Size.Height)
	rect := CGRect{Origin: CGPoint{X: frame.Size.Width - 1, Y: centerY - 1}, Size: CGSize{Width: 1, Height: 2}}
	edge := uint64(2)
	if window := p.view.Send(sel("window")); window != 0 {
		win := send[CGRect](window, sel("frame"))
		rightRoom, leftRoom := 0.0, 0.0
		if screen, ok := presentation.ScreenForRect(panelRect(win), screensBounds()); ok {
			rightRoom = screen.Frame.Right() - (win.Origin.X + win.Size.Width)
			leftRoom = win.Origin.X - screen.Frame.X
		}
		if rightRoom < itemShortcutPopoverWidth+presentation.PanelScreenMargin && rightRoom < leftRoom {
			rect.Origin.X = 0
			edge = 0
		}
	}
	return rect, edge
}

func (p *Panel) dismissItemShortcutPopover(programmatic bool) {
	if !p.itemShortcutPopoverActive() {
		return
	}
	p.itemShortcutClosing = programmatic
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.cancelRecording()
	}
	p.itemShortcutPopover.Send(sel("close"))
}

func panelItemShortcutPopoverDidClose(_ objc.ID, _ objc.SEL, note objc.ID) {
	popover := send[objc.ID](note, sel("object"))
	p := panelsByItemShortcutPopover[popover]
	if p == nil {
		return
	}
	programmatic := p.itemShortcutClosing
	p.itemShortcutClosing = false
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.cancelRecording()
		recorder.resetForShow()
	}
	p.itemShortcutTargetID = ""
	p.itemShortcutValue = ""
	p.itemShortcutErrorText = ""
	p.itemShortcutSubmitting = false
	p.itemShortcutFocusDone = false
	window := p.view.Send(sel("window"))
	if programmatic {
		if window != 0 && send[bool](window, sel("isVisible")) {
			window.Send(sel("makeKeyWindow"))
			window.Send(sel("makeFirstResponder:"), p.search)
		}
		return
	}
	if window != 0 && !send[bool](window, sel("isKeyWindow")) &&
		!p.pinned && send[bool](window, sel("isVisible")) {
		p.cx.Emit("blurHide", nil)
	}
}

func (p *Panel) acceptItemShortcut(args any) {
	result, ok := args.(presentation.ItemShortcutResult)
	if !ok || p.itemShortcutTargetID == "" || result.ID != p.itemShortcutTargetID || result.Error != "" {
		return
	}
	p.itemShortcutValue = result.Value
	p.itemShortcutErrorText = ""
	p.itemShortcutSubmitting = false
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.acceptRecording(result.Value)
	}
	p.dismissItemShortcutPopover(true)
}

func (p *Panel) rejectItemShortcut(args any) {
	result, ok := args.(presentation.ItemShortcutResult)
	if !ok || p.itemShortcutTargetID == "" || result.ID != p.itemShortcutTargetID {
		return
	}
	p.itemShortcutSubmitting = false
	p.itemShortcutErrorText = result.Error
	if recorder := p.itemShortcutRecorder(); recorder != nil {
		recorder.rejectRecording()
	}
	p.refreshItemShortcutPopoverText()
}

func (r *itemShortcutRecorder) prepareForShow() {
	r.stopMonitor()
	r.resetForShow()
}

func (r *itemShortcutRecorder) resetForShow() {
	r.recording = false
	r.submitting = false
	r.attempted = false
	r.draft = shortcutRecording{}
	if r.chrome != nil {
		r.chrome.resetFocus()
	}
	window := send[objc.ID](r.control, sel("window"))
	if window != 0 && send[objc.ID](window, sel("firstResponder")) == r.control {
		window.Send(sel("makeFirstResponder:"), objc.ID(0))
	}
}

func (r *itemShortcutRecorder) presentation() (string, objc.ID, float64) {
	secondary := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	if r.recording {
		if text := r.draft.display(); text != "" {
			return text, objc.ID(classNSColor).Send(sel("controlAccentColor")), 13
		}
		return i18n.T(i18n.SettingsRecording), secondary, 11.5
	}
	if r.panel.itemShortcutValue != "" {
		return formatShortcutGlyphs(r.panel.itemShortcutValue), objc.ID(classNSColor).Send(sel("controlAccentColor")), 13
	}
	return i18n.T(i18n.SettingsShortcutIdle), secondary, 11.5
}

func (r *itemShortcutRecorder) weight() float64 {
	if r.recording && r.draft.display() != "" {
		return 0.23
	}
	if !r.recording && r.panel.itemShortcutValue != "" {
		return 0.23
	}
	return 0.0
}

func (r *itemShortcutRecorder) refresh() {
	text, _, _ := r.presentation()
	r.control.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.ItemShortcutTitle)))
	r.control.Send(sel("setAccessibilityValue:"), nsString(text))
	r.control.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.ItemShortcutDescription)))
	r.control.Send(sel("setToolTip:"), nsString(i18n.T(i18n.ItemShortcutDescription)))
	r.control.Send(sel("setNeedsDisplay:"), true)
}

func (r *itemShortcutRecorder) beginRecording() {
	if r.recording || r.panel.itemShortcutSubmitting {
		return
	}
	r.recording = true
	r.draft = shortcutRecording{}
	r.submitting = false
	r.attempted = false
	r.installBlurMonitor()
	r.panel.cx.Emit("shortcutRecording", true)
	r.setFocusTarget(1)
	r.refresh()
}

func (r *itemShortcutRecorder) cancelRecording() {
	if !r.recording {
		return
	}
	r.recording = false
	r.draft = shortcutRecording{}
	r.submitting = false
	r.attempted = false
	r.stopMonitor()
	r.refresh()
	r.panel.cx.Emit("shortcutRecording", false)
}

func (r *itemShortcutRecorder) submitRecording(value string) {
	if !r.recording || r.submitting || r.attempted || r.panel.itemShortcutTargetID == "" {
		return
	}
	r.submitting = true
	r.attempted = true
	r.panel.itemShortcutSubmitting = true
	r.refresh()
	r.panel.cx.Emit("setItemShortcut", presentation.ItemShortcutChange{
		ID:    r.panel.itemShortcutTargetID,
		Value: value,
	})
}

func (r *itemShortcutRecorder) acceptRecording(value string) {
	r.submitting = false
	r.attempted = false
	r.panel.itemShortcutValue = value
	if !r.recording {
		r.refresh()
		return
	}
	r.recording = false
	r.draft = shortcutRecording{}
	r.stopMonitor()
	r.refresh()
	r.setFocusTarget(0)
	r.panel.cx.Emit("shortcutRecording", false)
	if window := send[objc.ID](r.control, sel("window")); window != 0 {
		window.Send(sel("makeFirstResponder:"), objc.ID(0))
	}
}

func (r *itemShortcutRecorder) rejectRecording() {
	if !r.recording {
		return
	}
	r.submitting = false
	r.refresh()
}

func (r *itemShortcutRecorder) capture(event objc.ID) {
	if !r.recording {
		return
	}
	keyCode := send[uint16](event, sel("keyCode"))
	flags := uint64(send[uint](event, sel("modifierFlags")))
	r.draft.updateModifiers(shortcutModifiersFromFlags(flags))
	if keyCode == keyEscape {
		r.panel.dismissItemShortcutPopover(true)
		return
	}
	if (keyCode == keyDelete || keyCode == keyForwardDelete) && flags&shortcutModifierMask() == 0 {
		r.attempted = false
		r.draft = shortcutRecording{}
		r.submitRecording("")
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

func (r *itemShortcutRecorder) installBlurMonitor() {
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

func (r *itemShortcutRecorder) pointInside(event objc.ID) bool {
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

func (r *itemShortcutRecorder) stopMonitor() {
	if r.monitor == 0 {
		return
	}
	objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), r.monitor)
	r.monitor = 0
}

func (r *itemShortcutRecorder) setFocusTarget(target float64) {
	if r.chrome != nil {
		r.chrome.syncFocus(target > 0)
	}
}

func (r *itemShortcutRecorder) setHoverTarget(target float64) {
	if r.chrome != nil {
		r.chrome.setHoverTarget(target)
	}
}

func (r *itemShortcutRecorder) close() {
	r.cancelRecording()
	r.stopMonitor()
	if r.chrome != nil {
		r.chrome.close()
	}
}

func drawItemShortcutRecorder(self objc.ID, _ objc.SEL, _ CGRect) {
	recorder := itemShortcutRecorders[self]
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
	font := objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), size, recorder.weight())
	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	attributes.Send(sel("setObject:forKey:"), font, nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), color, nsString("NSColor"))
	measured := send[CGSize](nsString(text), sel("sizeWithAttributes:"), attributes)
	point := CGPoint{X: left + (available-measured.Width)/2, Y: (rect.Size.Height - measured.Height) / 2}
	nsString(text).Send(sel("drawAtPoint:withAttributes:"), point, attributes)
}
