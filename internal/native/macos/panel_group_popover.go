//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// The group-name popover is the single prompt shared by creating and renaming
// a group. It anchors to the nav bar (right below the + button) for a new
// group, and to the capsule of the group being renamed: the text field is
// focused on show, Return submits and Esc or a click outside cancels. Its
// input is the shared textInput component, so it uses the same chrome as the
// settings inputs.
const (
	groupPopoverWidth   = 260.0
	groupPopoverPadding = popoverContentPadding
	groupTitleHeight    = 17.0
	groupTitleGap       = 8.0
	groupFieldHeight    = settingsControlHeight
)

func groupPopoverHeight() float64 {
	return groupPopoverPadding*2 + groupTitleHeight + groupTitleGap + groupFieldHeight
}

// groupPopoverMode tells the shared prompt which event to emit on submit.
type groupPopoverMode int

const (
	groupPopoverCreate groupPopoverMode = iota
	groupPopoverRename
)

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

func (p *Panel) buildGroupPopover() {
	width := groupPopoverWidth
	height := groupPopoverHeight()

	view := newPopoverContentView(width, height)
	p.groupPopoverView = view

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.GroupNewTitle)))
	title.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), 13.0))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	view.Send(sel("addSubview:"), title)
	p.groupTitle = title

	input := newTextInput(groupFieldHeight)
	input.setPlaceholder(i18n.T(i18n.GroupNamePlaceholder))
	input.setAccessibilityLabel(i18n.T(i18n.GroupNameLabel))
	input.setReturnHandler(func() { p.submitGroupPopover() })
	input.setCancelHandler(func() { p.dismissGroupPopover(true) })
	view.Send(sel("addSubview:"), input.control)
	p.groupInput = input

	layoutGroupPopover(p, width, height)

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

func layoutGroupPopover(p *Panel, width, height float64) {
	inner := width - 2*groupPopoverPadding
	setFrame(p.groupTitle, groupPopoverPadding, height-groupPopoverPadding-groupTitleHeight,
		inner, groupTitleHeight)
	if p.groupInput != nil {
		p.groupInput.setFrame(groupPopoverPadding, groupPopoverPadding, inner, groupFieldHeight)
	}
}

// groupPopoverTitle is the heading for the prompt's current mode.
func (p *Panel) groupPopoverTitle() i18n.Key {
	if p.groupMode == groupPopoverRename {
		return i18n.GroupRenameTitle
	}
	return i18n.GroupNewTitle
}

func (p *Panel) refreshGroupPopoverText() {
	if p.groupTitle == 0 || p.groupInput == nil {
		return
	}
	p.groupTitle.Send(sel("setStringValue:"), nsString(i18n.T(p.groupPopoverTitle())))
	p.groupInput.setPlaceholder(i18n.T(i18n.GroupNamePlaceholder))
	p.groupInput.setAccessibilityLabel(i18n.T(i18n.GroupNameLabel))
}

// groupPopoverActive reports whether the group-name popover is on screen, so
// the panel does not hide when the popover's window takes key focus.
func (p *Panel) groupPopoverActive() bool {
	return p.groupPopover != 0 && send[bool](p.groupPopover, sel("isShown"))
}

// focusGroupInput focuses the group-name field once per opening, only when the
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

// showNewGroupPopover opens the shared prompt in create mode, anchored to the
// + button so it drops straight down from it.
func (p *Panel) showNewGroupPopover(anchor objc.ID) {
	p.showGroupPopover(anchor, groupPopoverCreate, "", "")
}

// showRenameGroupPopover opens the shared prompt in rename mode, prefilled
// with the group's current name so it can be edited in place.
func (p *Panel) showRenameGroupPopover(anchor objc.ID, groupID, name string) {
	p.showGroupPopover(anchor, groupPopoverRename, groupID, name)
}

// showGroupPopover presents the prompt for one mode. The field focus is
// forced when the popover finishes showing, so anchoring to a nav child
// window still receives typing.
func (p *Panel) showGroupPopover(anchor objc.ID, mode groupPopoverMode, groupID, value string) {
	if p.groupPopover == 0 || p.groupInput == nil {
		return
	}
	if p.groupPopoverActive() {
		p.dismissGroupPopover(true)
		return
	}
	if anchor == 0 {
		anchor = p.newGroupAnchor()
	}
	if anchor == 0 {
		return
	}
	p.groupMode = mode
	p.groupTargetID = groupID
	p.groupInput.resetFocus()
	p.groupInput.setStringValue(value)
	p.groupFocusDone = false
	p.refreshGroupPopoverText()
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

// renameGroup opens the prompt in rename mode for the group targeted by its
// capsule menu, anchored to that group so the prompt drops from it.
func (p *Panel) renameGroup(id string) {
	if id == "" {
		return
	}
	p.showRenameGroupPopover(p.groupCapsule(id), id, p.groupName(id))
}

// groupCapsule returns the bar capsule showing group id, so the prompt drops
// from the group itself; a missing capsule falls back to the + button.
func (p *Panel) groupCapsule(id string) objc.ID {
	if p.nav == nil {
		return 0
	}
	for _, capsule := range p.nav.capsules {
		index := int(send[int64](capsule, sel("tag")))
		if index >= 0 && index < len(p.nav.items) && p.nav.items[index].groupID == id {
			return capsule
		}
	}
	return 0
}

// groupName returns the visible name of a loaded group, used to prefill the
// rename prompt.
func (p *Panel) groupName(id string) string {
	for _, group := range p.groups {
		if group.ID == id {
			return group.Name
		}
	}
	return ""
}

func (p *Panel) submitGroupPopover() {
	if p.groupInput == nil || p.groupSubmitted {
		return
	}
	name := strings.TrimSpace(p.groupInput.stringValue())
	if name == "" {
		return
	}
	p.groupSubmitted = true
	p.dismissGroupPopover(true)
	if p.groupMode == groupPopoverRename {
		p.cx.Emit("renameGroup", presentation.GroupRename{ID: p.groupTargetID, Name: name})
		return
	}
	p.cx.Emit("createGroup", name)
}

// dismissGroupPopover closes the prompt. programmatic marks closes we
// start ourselves (submit, cancel, toggling) so the close delegate keeps
// the panel instead of treating it as a click outside.
func (p *Panel) dismissGroupPopover(programmatic bool) {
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
