//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// The new-group prompt is a lightweight popover anchored to the top-right
// of the panel (right below the nav bar's + button). It replaces the old
// modal dialog: the text field is focused on show, Return submits and Esc
// or a click outside cancels. Its input is the shared textInput component,
// so it uses the same chrome as the settings inputs.
const (
	newGroupPopoverWidth   = 260.0
	newGroupPopoverPadding = popoverContentPadding
	newGroupTitleHeight    = 17.0
	newGroupTitleGap       = 8.0
	newGroupFieldHeight    = settingsControlHeight
)

func newGroupPopoverHeight() float64 {
	return newGroupPopoverPadding*2 + newGroupTitleHeight + newGroupTitleGap + newGroupFieldHeight
}

var (
	groupControllerClass objc.Class
	groupPopoverTarget   objc.ID

	panelsByGroupController = map[objc.ID]*Panel{}
	panelsByGroupPopover    = map[objc.ID]*Panel{}
)

func registerGroupPopoverClasses() error {
	var err error
	groupControllerClass, err = objc.RegisterClass("EcoPasteGroupPopoverController",
		class("NSViewController"), nil, nil, nil)
	if err != nil {
		return err
	}

	target, err := objc.RegisterClass("EcoPasteGroupPopoverTarget", class("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("popoverDidClose:"), Fn: panelGroupPopoverDidClose},
			// Focus after the popover finished showing, when its window is key.
			{Cmd: sel("popoverDidShow:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				p := panelsByGroupPopover[send[objc.ID](note, sel("object"))]
				if p != nil {
					p.focusGroupInput()
				}
			}},
		})
	if err != nil {
		return err
	}
	groupPopoverTarget = objc.ID(target).Send(sel("new"))
	return nil
}

func (p *Panel) buildNewGroupPopover() {
	width := newGroupPopoverWidth
	height := newGroupPopoverHeight()

	view := newPopoverContentView(width, height)
	p.groupPopoverView = view

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.GroupNewTitle)))
	title.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), 13.0))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	view.Send(sel("addSubview:"), title)
	p.groupTitle = title

	input := newTextInput(newGroupFieldHeight)
	input.setPlaceholder(i18n.T(i18n.GroupNamePlaceholder))
	input.setAccessibilityLabel(i18n.T(i18n.GroupNameLabel))
	input.setReturnHandler(func() { p.submitNewGroup() })
	input.setCancelHandler(func() { p.dismissNewGroupPopover(true) })
	view.Send(sel("addSubview:"), input.control)
	p.groupInput = input

	layoutNewGroupPopover(p, width, height)

	controller := objc.ID(groupControllerClass).Send(sel("new"))
	controller.Send(sel("setView:"), view)
	panelsByGroupController[controller] = p
	p.groupController = controller

	popover := objc.ID(class("NSPopover")).Send(sel("new"))
	popover.Send(sel("setBehavior:"), int64(1))
	popover.Send(sel("setAnimates:"), true)
	popover.Send(sel("setContentViewController:"), controller)
	setPopoverContentSize(popover, view, width, height)
	popover.Send(sel("setDelegate:"), groupPopoverTarget)
	p.groupPopover = popover
	panelsByGroupPopover[popover] = p
}

func layoutNewGroupPopover(p *Panel, width, height float64) {
	inner := width - 2*newGroupPopoverPadding
	setFrame(p.groupTitle, newGroupPopoverPadding, height-newGroupPopoverPadding-newGroupTitleHeight,
		inner, newGroupTitleHeight)
	if p.groupInput != nil {
		p.groupInput.setFrame(newGroupPopoverPadding, newGroupPopoverPadding, inner, newGroupFieldHeight)
	}
}

func (p *Panel) refreshNewGroupPopoverText() {
	if p.groupTitle == 0 || p.groupInput == nil {
		return
	}
	p.groupTitle.Send(sel("setStringValue:"), nsString(i18n.T(i18n.GroupNewTitle)))
	p.groupInput.setPlaceholder(i18n.T(i18n.GroupNamePlaceholder))
	p.groupInput.setAccessibilityLabel(i18n.T(i18n.GroupNameLabel))
}

// groupPopoverActive reports whether the new-group popover is on screen, so
// the panel does not hide when the popover's window takes key focus.
func (p *Panel) groupPopoverActive() bool {
	return p.groupPopover != 0 && send[bool](p.groupPopover, sel("isShown"))
}

// focusGroupInput focuses the new-group field once per opening, only when the
// popover window is already key so the caret appears; otherwise it stays
// pending for the next activation event.
func (p *Panel) focusGroupInput() {
	if p.groupInput == nil || p.groupFocusDone {
		return
	}
	if p.groupInput.focusOnShow() {
		p.groupFocusDone = true
	}
}

// showNewGroupPopover opens the inline prompt centered on the bottom edge
// of the trigger button, so it drops straight down from the button. The
// field focus is forced in viewDidAppear, so anchoring to the nav child
// window still receives typing.
func (p *Panel) showNewGroupPopover(anchor objc.ID) {
	if p.groupPopover == 0 || p.groupInput == nil {
		return
	}
	if p.groupPopoverActive() {
		p.dismissNewGroupPopover(true)
		return
	}
	if anchor == 0 {
		anchor = p.filterButton
	}
	if anchor == 0 {
		return
	}
	p.groupInput.resetFocus()
	p.groupInput.setStringValue("")
	p.groupFocusDone = false
	p.refreshNewGroupPopoverText()
	p.groupClosing = false
	p.groupSubmitted = false
	showPopover(p.groupPopover, anchor, bounds(anchor), uint64(1))
}

// newGroupAnchor is the button the prompt should drop down from: the nav
// bar's + button, or the toolbar filter button when the nav is unavailable.
func (p *Panel) newGroupAnchor() objc.ID {
	if p.nav != nil && p.nav.plus != 0 {
		return p.nav.plus
	}
	return p.filterButton
}

func (p *Panel) submitNewGroup() {
	if p.groupInput == nil || p.groupSubmitted {
		return
	}
	name := strings.TrimSpace(p.groupInput.stringValue())
	if name == "" {
		return
	}
	p.groupSubmitted = true
	p.dismissNewGroupPopover(true)
	p.cx.Emit("createGroup", name)
}

// dismissNewGroupPopover closes the prompt. programmatic marks closes we
// start ourselves (submit, cancel, toggling) so the close delegate keeps
// the panel instead of treating it as a click outside.
func (p *Panel) dismissNewGroupPopover(programmatic bool) {
	if !p.groupPopoverActive() {
		return
	}
	p.groupClosing = programmatic
	p.groupPopover.Send(sel("close"))
}

func panelGroupPopoverDidClose(_ objc.ID, _ objc.SEL, note objc.ID) {
	popover := send[objc.ID](note, sel("object"))
	p := panelsByGroupPopover[popover]
	if p == nil {
		return
	}
	programmatic := p.groupClosing
	p.groupClosing = false
	window := p.view.Send(sel("window"))
	if programmatic {
		// Return key focus to the panel so list navigation keeps working
		// after a submit or cancel.
		if window != 0 && send[bool](window, sel("isVisible")) {
			window.Send(sel("makeKeyWindow"))
			window.Send(sel("makeFirstResponder:"), p.search)
		}
		return
	}
	// Clicking outside a transient popover dismisses it; mirror the preview
	// popover by hiding the panel unless it is pinned.
	if window != 0 && !send[bool](window, sel("isKeyWindow")) &&
		!p.pinned && send[bool](window, sel("isVisible")) {
		p.cx.Emit("blurHide", nil)
	}
}
