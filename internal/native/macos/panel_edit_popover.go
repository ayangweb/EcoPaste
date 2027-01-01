//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// The text editor opens as a popover beside the clipboard panel, like the note
// editor, so it never covers the history list. It is wider and taller because
// clipboard content is often a long command or paragraph.
const (
	editPopoverWidth   = 400.0
	editPopoverPadding = popoverContentPadding
	editTitleHeight    = 17.0
	editTitleGap       = 6.0
	editHintHeight     = 32.0
	editHintGap        = 8.0
	editAreaHeight     = 240.0
	editAreaGap        = 12.0
	editButtonHeight   = 30.0
	editButtonWidth    = 96.0
	editButtonGap      = 12.0
)

func editPopoverHeight(rich bool) float64 {
	height := editPopoverPadding*2 + editTitleHeight + editTitleGap +
		editAreaHeight + editAreaGap + editButtonHeight
	if rich {
		height += editHintHeight + editHintGap
	}
	return height
}

var (
	editControllerClass objc.Class
	editPopoverTarget   objc.ID
	editActivePanel     *Panel

	panelsByEditController = map[objc.ID]*Panel{}
	panelsByEditPopover    = map[objc.ID]*Panel{}
)

func registerEditPopoverClasses() error {
	var err error
	editControllerClass, err = objc.RegisterClass("EcoPasteEditPopoverController",
		class("NSViewController"), nil, nil, nil)
	if err != nil {
		return err
	}

	target, err := objc.RegisterClass("EcoPasteEditPopoverTarget", class("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("editSavePressed:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				if editActivePanel != nil {
					editActivePanel.saveEdit()
				}
			}},
			{Cmd: sel("editCancelPressed:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
				if editActivePanel != nil {
					editActivePanel.cancelEdit()
				}
			}},
			{Cmd: sel("popoverShouldClose:"), Fn: panelEditPopoverShouldClose},
			{Cmd: sel("popoverDidClose:"), Fn: panelEditPopoverDidClose},
			// Focus after the popover has finished showing. This is the point at
			// which the popover window is key; focusing in viewDidAppear happens
			// before that on the first open, leaving a first responder with no
			// editing session and no caret.
			{Cmd: sel("popoverDidShow:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				p := panelsByEditPopover[send[objc.ID](note, sel("object"))]
				if p != nil {
					p.focusEditArea()
				}
			}},
		})
	if err != nil {
		return err
	}
	editPopoverTarget = objc.ID(target).Send(sel("new"))
	return nil
}

// focusEditArea focuses the editor once per opening, only after its popover
// window is key so the caret really appears. When a click on the panel was
// held back to protect unsaved edits, it hands key focus back to the popover.
func (p *Panel) focusEditArea() {
	if p.editArea == nil {
		return
	}
	if p.editFocusDone {
		window := send[objc.ID](p.editArea.control, sel("window"))
		if window != 0 && !send[bool](window, sel("isKeyWindow")) {
			window.Send(sel("makeKeyWindow"))
			p.editArea.focus()
		}
		return
	}
	if p.editArea.focusOnShow() {
		p.editFocusDone = true
	}
}

func (p *Panel) buildEditPopover() {
	width := editPopoverWidth
	height := editPopoverHeight(false)

	view := newPopoverContentView(width, height)
	p.editPopoverView = view

	title := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.EditTitle)))
	title.Send(sel("setFont:"), objc.ID(classNSFont).Send(sel("boldSystemFontOfSize:"), 13.0))
	title.Send(sel("setLineBreakMode:"), int64(4))
	title.Send(sel("setMaximumNumberOfLines:"), int64(1))
	view.Send(sel("addSubview:"), title)
	p.editTitle = title

	hint := objc.ID(classNSTextField).Send(sel("wrappingLabelWithString:"), nsString(i18n.T(i18n.EditRichHint)))
	hint.Send(sel("setFont:"), systemFont(11))
	hint.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	hint.Send(sel("setHidden:"), true)
	view.Send(sel("addSubview:"), hint)
	p.editHint = hint

	area := newTextArea(editAreaHeight)
	area.setAccessibilityLabel(i18n.T(i18n.EditTitle))
	area.setCancelHandler(func() { p.cancelEdit() })
	area.setSaveHandler(func() { p.saveEdit() })
	view.Send(sel("addSubview:"), area.control)
	p.editArea = area

	p.editCancel = popoverButton(editPopoverTarget, i18n.T(i18n.CommonCancel), "editCancelPressed:", false)
	p.editSave = popoverButton(editPopoverTarget, i18n.T(i18n.CommonSave), "editSavePressed:", true)
	view.Send(sel("addSubview:"), p.editCancel)
	view.Send(sel("addSubview:"), p.editSave)
	p.editCancel.Send(sel("release"))
	p.editSave.Send(sel("release"))

	layoutEditPopover(p, width, height, false)

	controller := objc.ID(editControllerClass).Send(sel("new"))
	controller.Send(sel("setView:"), view)
	panelsByEditController[controller] = p
	p.editController = controller

	popover := objc.ID(class("NSPopover")).Send(sel("new"))
	popover.Send(sel("setBehavior:"), int64(1))
	popover.Send(sel("setAnimates:"), true)
	popover.Send(sel("setContentViewController:"), controller)
	setPopoverContentSize(popover, view, width, height)
	popover.Send(sel("setDelegate:"), editPopoverTarget)
	p.editPopover = popover
	panelsByEditPopover[popover] = p
}

func layoutEditPopover(p *Panel, width, height float64, rich bool) {
	inner := width - 2*editPopoverPadding
	buttonY := editPopoverPadding
	areaY := buttonY + editButtonHeight + editAreaGap
	titleY := areaY + editAreaHeight + editTitleGap
	if rich {
		hintY := areaY + editAreaHeight + editHintGap
		setFrame(p.editHint, editPopoverPadding, hintY, inner, editHintHeight)
		titleY = hintY + editHintHeight + editTitleGap
	}
	setFrame(p.editTitle, editPopoverPadding, titleY, inner, editTitleHeight)
	if p.editArea != nil {
		p.editArea.setFrame(editPopoverPadding, areaY, inner, editAreaHeight)
	}
	saveX := width - editPopoverPadding - editButtonWidth
	cancelX := saveX - editButtonGap - editButtonWidth
	setFrame(p.editCancel, cancelX, buttonY, editButtonWidth, editButtonHeight)
	setFrame(p.editSave, saveX, buttonY, editButtonWidth, editButtonHeight)
}

func (p *Panel) refreshEditPopoverText() {
	if p.editTitle == 0 || p.editArea == nil {
		return
	}
	p.editTitle.Send(sel("setStringValue:"), nsString(i18n.T(i18n.EditTitle)))
	p.editHint.Send(sel("setStringValue:"), nsString(i18n.T(i18n.EditRichHint)))
	p.editCancel.Send(sel("setTitle:"), nsString(i18n.T(i18n.CommonCancel)))
	p.editSave.Send(sel("setTitle:"), nsString(i18n.T(i18n.CommonSave)))
	p.editArea.setAccessibilityLabel(i18n.T(i18n.EditTitle))
}

// refreshEditPopoverLayout shows the rich-text hint only when the row being
// edited carries markup, resizing the popover through the shared helper.
func (p *Panel) refreshEditPopoverLayout() {
	if p.editPopover == 0 || p.editPopoverView == 0 {
		return
	}
	p.editHint.Send(sel("setHidden:"), !p.editRich)
	layoutEditPopover(p, editPopoverWidth, editPopoverHeight(p.editRich), p.editRich)
	setPopoverContentSize(p.editPopover, p.editPopoverView, editPopoverWidth, editPopoverHeight(p.editRich))
}

func (p *Panel) editPopoverActive() bool {
	return p.editPopover != 0 && send[bool](p.editPopover, sel("isShown"))
}

func (p *Panel) editDirty() bool {
	return p.editArea != nil && p.editArea.stringValue() != p.editOriginalText
}

// showEditPopover opens the editor for one text row. When the editor is
// already open, a second request only brings it back to focus so unsaved
// text is never replaced behind the user's back.
func (p *Panel) showEditPopover(content presentation.EditContent) {
	if p.editPopover == 0 || p.editArea == nil {
		return
	}
	if p.editPopoverActive() {
		p.focusEditArea()
		return
	}
	editActivePanel = p
	p.editTargetID = content.ID
	p.editRich = content.Rich
	p.editOriginalText = content.Text
	p.editFocusDone = false
	p.editArea.resetFocus()
	p.editArea.setString(content.Text)
	p.refreshEditPopoverText()
	p.refreshEditPopoverLayout()
	p.editClosing = false
	rect, edge := p.sidePopoverAnchor(content.ID, editPopoverWidth)
	showPopover(p.editPopover, p.view, rect, edge)
}

// saveEdit emits the edited text to the store. An unchanged value closes
// without a write; the editor stays open on failure so the typed text is not
// lost.
func (p *Panel) saveEdit() {
	if p.editArea == nil {
		return
	}
	id := p.editTargetID
	text := p.editArea.stringValue()
	if id == "" {
		p.dismissEditPopover(true)
		return
	}
	if text == p.editOriginalText {
		p.dismissEditPopover(true)
		p.cx.Emit("cancelEdit", nil)
		return
	}
	p.cx.Emit("saveEdit", presentation.EditSave{ID: id, Text: text})
}

// cancelEdit closes the editor and tells the store that the edit session
// ended, so a later save response cannot reopen it.
func (p *Panel) cancelEdit() {
	if !p.editPopoverActive() {
		return
	}
	p.dismissEditPopover(true)
	p.cx.Emit("cancelEdit", nil)
}

func (p *Panel) dismissEditPopover(programmatic bool) {
	if !p.editPopoverActive() {
		return
	}
	p.editClosing = programmatic
	p.editPopover.Send(sel("close"))
}

// panelEditPopoverShouldClose keeps the editor open when a click outside
// would discard unsaved text. Cancel and Esc still end the session.
func panelEditPopoverShouldClose(_ objc.ID, _ objc.SEL, popover objc.ID) bool {
	p := panelsByEditPopover[popover]
	if p == nil {
		return true
	}
	if p.editClosing {
		return true
	}
	return !p.editDirty()
}

func panelEditPopoverDidClose(_ objc.ID, _ objc.SEL, note objc.ID) {
	popover := send[objc.ID](note, sel("object"))
	p := panelsByEditPopover[popover]
	if p == nil {
		return
	}
	programmatic := p.editClosing
	p.editClosing = false
	if editActivePanel == p {
		editActivePanel = nil
	}
	window := p.view.Send(sel("window"))
	if programmatic {
		if window != 0 && send[bool](window, sel("isVisible")) {
			window.Send(sel("makeKeyWindow"))
			window.Send(sel("makeFirstResponder:"), p.search)
		}
		return
	}
	p.cx.Emit("cancelEdit", nil)
	if window != 0 && !send[bool](window, sel("isKeyWindow")) &&
		!p.pinned && send[bool](window, sel("isVisible")) {
		p.cx.Emit("blurHide", nil)
	}
}
