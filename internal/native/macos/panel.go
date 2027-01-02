//go:build darwin

package macos

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
	"github.com/nsgo-dev/nsgo/core"
)

// PanelComponent is the native AppKit view that fills the clipboard
// panel.
const PanelComponent = "ecopaste.panel"

type panelEmitter interface {
	Emit(string, any)
}

// Panel is the AppKit content view of the clipboard panel: search, the
// native history list and a compact footer.
type Panel struct {
	panelBatch
	cx                 panelEmitter
	behavior           presentation.PanelBehavior
	shortcuts          presentation.PanelShortcuts
	view               objc.ID
	search             objc.ID
	pin                objc.ID
	filterButton       objc.ID
	settingsButton     objc.ID
	clearButton        objc.ID
	shortcutButton     objc.ID
	shortcutPopover    objc.ID
	shortcutView       objc.ID
	shortcutController objc.ID
	shortcutTitle      objc.ID
	shortcutLabels     []objc.ID
	shortcutKeys       []objc.ID
	groupPopover       objc.ID
	groupPopoverView   objc.ID
	groupController    objc.ID
	groupTitle         objc.ID
	groupInput         *textInput
	groupMode          groupPopoverMode
	groupTargetID      string
	groupClosing       bool
	groupSubmitted     bool
	groupFocusDone     bool
	moveGroupMenu      *groupMoveMenu
	notePopover        objc.ID
	notePopoverView    objc.ID
	noteController     objc.ID
	noteTitle          objc.ID
	noteHint           objc.ID
	noteArea           *textArea
	noteSave           objc.ID
	noteCancel         objc.ID
	noteClosing        bool
	noteTargetID       string
	noteFocusDone      bool
	editPopover        objc.ID
	editPopoverView    objc.ID
	editController     objc.ID
	editTitle          objc.ID
	editHint           objc.ID
	editArea           *textArea
	editSave           objc.ID
	editCancel         objc.ID
	editClosing        bool
	editTargetID       string
	editOriginalText   string
	editRich           bool
	editFocusDone      bool
	scroll             objc.ID
	table              objc.ID
	empty              objc.ID
	emptyIcons         map[emptyStateKind]emptyIconView
	emptyDetail        objc.ID
	footer             objc.ID
	notices            *noticeHost
	preview            objc.ID
	previewPopover     objc.ID
	previewController  objc.ID
	previewDelegate    objc.ID
	observer           objc.ID
	hoverMonitor       objc.ID
	outsideMonitor     objc.ID
	viewTracking       objc.ID
	monitor            objc.ID
	previewTitle       objc.ID
	previewMeta        objc.ID
	previewText        objc.ID
	previewScroll      objc.ID
	previewImage       objc.ID
	previewImageSize   CGSize
	previewFileList    objc.ID
	previewFileNote    objc.ID
	previewFileRows    []previewFileRow
	previewAnchorHide  bool
	previewClosing     bool
	previewPending     presentation.PreviewContent
	drag               func(string) (presentation.DragPayload, bool)
	hoverRow           int
	hoveredRow         int
	originalRow        int
	query              string
	rows               []presentation.HistoryRow
	rowHeights         []float64
	rowMetrics         []rowMeasurement
	rowHeightsWidth    float64
	rowHeightCache     map[rowHeightKey]rowMeasurement
	rowReveals         map[string]*transition
	rowRevealLayout    bool
	total              int64
	loading            bool
	selection          string
	selectionIntent    selectionIntent
	pendingClick       string
	previewing         bool
	filterValue        string
	favoriteOnly       bool
	groupID            string
	groups             []presentation.GroupOption
	display            presentation.PanelDisplay
	pinned             bool
	dragging           bool
	dragMonitor        objc.ID
	nav                *panelNav
	background         objc.ID
	language           string
}

var (
	suppressPanelBlur atomic.Bool

	registerPanelOnce sync.Once
	searchTarget      objc.ID
	searchFieldClass  objc.Class
	observerClass     objc.Class
	panelViewClass    objc.Class

	panelsBySearch   = map[objc.ID]*Panel{}
	panelsByControl  = map[objc.ID]*Panel{}
	panelsByObserver = map[objc.ID]*Panel{}
	panelsByView     = map[objc.ID]*Panel{}
)

// NewPanel makes the panel's AppKit view.
func NewPanel(cx *core.NativeContext) core.NativeComponent {
	registerPanelOnce.Do(registerPanelTargets)
	observeNativeInteractions()

	p := &Panel{
		cx:          cx,
		view:        objc.ID(panelViewClass).Send(sel("new")),
		shortcuts:   presentation.DefaultPanelShortcuts(),
		display:     presentation.PanelDisplay{TextMaxLines: 1, ImageMaxHeight: 32, FileMaxCount: 3},
		originalRow: -1,
		hoverRow:    -1,
		hoveredRow:  -1,
		language:    string(i18n.Current()),
	}
	p.view.Send(sel("setAutoresizesSubviews:"), false)

	p.background = objc.ID(panelBackdropClass).Send(sel("new"))
	p.background.Send(sel("setAutoresizingMask:"), uint64(2|16))
	p.view.Send(sel("addSubview:"), p.background)

	p.search = objc.ID(searchFieldClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	// A concrete content type opts the field out of the system AutoFill
	// heuristics; otherwise the first focus of an untyped text field can
	// summon the shared AutoFill completion window over the panel.
	if send[bool](p.search, sel("respondsToSelector:"), sel("setContentType:")) {
		p.search.Send(sel("setContentType:"), nsString("URL"))
	}
	p.search.Send(sel("setPlaceholderString:"), nsString(i18n.T(i18n.PanelSearchPlaceholder)))
	p.search.Send(sel("setFont:"), systemFont(14))
	p.search.Send(sel("setEditable:"), true)
	p.search.Send(sel("setSelectable:"), true)
	p.search.Send(sel("setBezeled:"), false)
	p.search.Send(sel("setBordered:"), false)
	p.search.Send(sel("setDrawsBackground:"), false)
	// The borderless search field keeps first responder while the panel is
	// open, so AppKit's default focus ring would box the header text in blue.
	// Suppress it like every other input; the field still keeps keyboard focus.
	suppressNativeFocusRing(p.search)
	p.search.Send(sel("setLineBreakMode:"), int64(4))
	p.search.Send(sel("setUsesSingleLineMode:"), true)
	p.search.Send(sel("setTarget:"), searchTarget)
	p.search.Send(sel("setAction:"), sel("searchChanged:"))

	p.pin = newToolbarButton(clipboardIconPin, "pinPressed:", i18n.PanelPinWindow, false)
	p.filterButton = newToolbarButton(clipboardIconFilter, "filterPressed:", i18n.PanelFilter, true)
	p.settingsButton = newToolbarButton(clipboardIconSettings, "settingsPressed:", i18n.SettingsWindowTitle, true)
	p.clearButton = newToolbarButton(clipboardIconTrash, "clearPressed:", i18n.PanelClearHistory, true)
	p.shortcutButton = newToolbarButton(clipboardIconKeyboard, "shortcutHelpPressed:", i18n.PanelShortcutsAction, true)

	p.empty = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(i18n.T(i18n.PanelEmpty)))
	p.empty.Send(sel("setFont:"), systemFont(13))
	p.empty.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	p.empty.Send(sel("setAlignment:"), textAlignmentCenter)
	p.empty.Send(sel("setLineBreakMode:"), int64(4))
	p.empty.Send(sel("setMaximumNumberOfLines:"), int64(1))

	p.emptyDetail = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	p.emptyDetail.Send(sel("setFont:"), systemFont(11))
	p.emptyDetail.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("tertiaryLabelColor")))
	p.emptyDetail.Send(sel("setAlignment:"), textAlignmentCenter)
	p.emptyDetail.Send(sel("setLineBreakMode:"), int64(4))
	p.emptyDetail.Send(sel("setMaximumNumberOfLines:"), int64(1))

	p.footer = objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString(""))
	p.footer.Send(sel("setFont:"), systemFont(11))
	p.footer.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("tertiaryLabelColor")))

	p.scroll = newHistoryTable(p)
	p.buildPreview()

	for _, v := range []objc.ID{p.search, p.pin, p.filterButton, p.settingsButton,
		p.clearButton, p.shortcutButton, p.scroll, p.empty, p.emptyDetail, p.footer} {
		p.view.Send(sel("addSubview:"), v)
	}
	p.buildSelectionTools()
	p.buildEmptyIcons()
	p.buildShortcutHelp()
	p.buildGroupPopover()
	p.buildNotePopover()
	p.buildEditPopover()

	panelsBySearch[p.search] = p
	panelsByControl[p.pin] = p
	panelsByControl[p.filterButton] = p
	panelsByControl[p.settingsButton] = p
	panelsByControl[p.clearButton] = p
	panelsByControl[p.shortcutButton] = p
	panelsByView[p.view] = p
	layoutPanel(p, 420, 560)

	p.observer = objc.ID(observerClass).Send(sel("new"))
	panelsByObserver[p.observer] = p
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("windowBecameKey:"),
		nsString(windowDidBecomeKey), objc.ID(0))
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("windowResignedKey:"),
		nsString(windowDidResignKey), objc.ID(0))
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("windowDidOrderOffScreen:"),
		nsString(windowDidOrderOffScreen), objc.ID(0))
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("windowDidOrderOnScreen:"),
		nsString(windowDidOrderOnScreen), objc.ID(0))
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("searchTextChanged:"),
		nsString("NSControlTextDidChangeNotification"), p.search)
	clip := p.scroll.Send(sel("contentView"))
	clip.Send(sel("setPostsBoundsChangedNotifications:"), true)
	center.Send(sel("addObserver:selector:name:object:"), p.observer, sel("scrollBoundsChanged:"),
		nsString("NSViewBoundsDidChangeNotification"), clip)
	monitorBlock := apple.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if p.handlePanelKeyEvent(event) {
			return 0
		}
		return event
	})
	p.monitor = objc.ID(class("NSEvent")).Send(sel("addLocalMonitorForEventsMatchingMask:handler:"),
		uint64(1<<10), objc.ID(monitorBlock))
	monitorBlock.Release()

	// Hover is driven by mouse-moved events, not a timer, so the highlighted
	// row follows the pointer without polling.
	hoverBlock := apple.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if send[objc.ID](event, sel("window")) == p.view.Send(sel("window")) {
			p.updateHoverAtWindowPoint(send[CGPoint](event, sel("locationInWindow")))
		}
		return event
	})
	p.hoverMonitor = objc.ID(class("NSEvent")).Send(sel("addLocalMonitorForEventsMatchingMask:handler:"),
		uint64(1<<5), objc.ID(hoverBlock))
	hoverBlock.Release()

	p.notices = newNoticeHostWithIcons(p.view, panelFooterHeight+noticeGap, true)
	return p
}

// View implements core.NativeComponent.
func (p *Panel) View() any { return p.view }

// SetProp implements core.NativeComponent.
func (p *Panel) SetProp(name string, value any) {
	if set, ok := panelPropertySetters[name]; ok {
		set(p, value)
	}
}

// Command implements core.NativeComponent.
func (p *Panel) Command(name string, args any) {
	switch name {
	case "selectionResult":
		if result, ok := args.(presentation.SelectionResult); ok && p.multi.Active() && p.selectionToken == result.Token {
			p.multi.All(result.Items, p.selection)
			p.refreshSelection()
		}
		return
	case "selectionDone":
		if token, ok := args.(uint64); ok && token == p.selectionToken {
			p.endSelection()
		}
		return
	}
	if name == "notice" {
		if notice, ok := args.(Notice); ok {
			p.notices.show(notice, time.Now())
		}
		return
	}
	if run, ok := panelCommands[name]; ok {
		run(p)
	}
}

func (p *Panel) focusSearch() {
	p.view.Send(sel("window")).Send(sel("makeFirstResponder:"), p.search)
}

// newToolbarButton builds one icon-only toolbar action. Toolbar actions other
// than the pin use the secondary label tint so they recede behind the list.
func newToolbarButton(icon clipboardIcon, action string, label i18n.Key, tinted bool) objc.ID {
	button := newIconButton()
	button.Send(sel("setBordered:"), false)
	button.Send(sel("setImage:"), clipboardIconImage(icon, panelToolbarIconSize))
	if tinted {
		button.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	}
	button.Send(sel("setTarget:"), searchTarget)
	button.Send(sel("setAction:"), sel(action))
	text := nsString(i18n.T(label))
	button.Send(sel("setAccessibilityLabel:"), text)
	button.Send(sel("setToolTip:"), text)
	return button
}

func (p *Panel) clearSearch() {
	p.search.Send(sel("setStringValue:"), nsString(""))
	if p.query != "" {
		p.query = ""
		p.markSelectionFirst()
	}
}

// Close implements core.NativeComponent.
func (p *Panel) Close() {
	p.cancelMoveGroupMenu()
	p.notices.close(true)
	center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
	center.Send(sel("removeObserver:"), p.observer)
	cancelPendingClick(p.table)
	if p.viewTracking != 0 {
		p.view.Send(sel("removeTrackingArea:"), p.viewTracking)
		p.viewTracking = 0
	}
	endPanelDrag(p)
	p.stopOutsideClickMonitor()
	if p.monitor != 0 {
		objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), p.monitor)
	}
	if p.hoverMonitor != 0 {
		objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), p.hoverMonitor)
		p.hoverMonitor = 0
	}
	delete(panelsByObserver, p.observer)
	delete(panelsBySearch, p.search)
	delete(panelsByControl, p.pin)
	delete(panelsByControl, p.filterButton)
	delete(panelsByControl, p.settingsButton)
	delete(panelsByControl, p.multiToggle)
	discardIconButton(p.multiToggle)
	p.multiToggle.Send(sel("release"))
	delete(panelsByControl, p.clearButton)
	delete(panelsByControl, p.shortcutButton)
	for _, button := range []objc.ID{p.pin, p.filterButton, p.settingsButton, p.clearButton, p.shortcutButton} {
		discardIconButton(button)
	}
	p.stopRowReveals()
	clearRowHoverStates()
	delete(panelsByView, p.view)
	delete(panelsByTable, p.table)
	delete(panelsByPreviewView, p.preview)
	delete(panelsByPopover, p.previewDelegate)
	p.closePreview()
	p.closeEmptyIcons()
	if p.shortcutPopover != 0 {
		p.shortcutPopover.Send(sel("close"))
		p.shortcutPopover.Send(sel("release"))
	}
	if p.shortcutController != 0 {
		p.shortcutController.Send(sel("release"))
	}
	if p.shortcutView != 0 {
		p.shortcutView.Send(sel("release"))
	}
	if p.groupPopover != 0 {
		delete(panelsByGroupPopover, p.groupPopover)
		p.groupPopover.Send(sel("close"))
		p.groupPopover.Send(sel("release"))
	}
	if p.groupController != 0 {
		delete(panelsByGroupController, p.groupController)
		p.groupController.Send(sel("release"))
	}
	if p.groupInput != nil {
		p.groupInput.close()
		p.groupInput = nil
	}
	if p.groupPopoverView != 0 {
		p.groupPopoverView.Send(sel("release"))
	}
	if p.notePopover != 0 {
		delete(panelsByNotePopover, p.notePopover)
		if noteActivePanel == p {
			noteActivePanel = nil
		}
		p.notePopover.Send(sel("close"))
		p.notePopover.Send(sel("release"))
	}
	if p.noteController != 0 {
		delete(panelsByNoteController, p.noteController)
		p.noteController.Send(sel("release"))
	}
	if p.noteArea != nil {
		p.noteArea.close()
		p.noteArea = nil
	}
	if p.notePopoverView != 0 {
		p.notePopoverView.Send(sel("release"))
	}
	if p.editPopover != 0 {
		delete(panelsByEditPopover, p.editPopover)
		if editActivePanel == p {
			editActivePanel = nil
		}
		p.editClosing = true
		p.editPopover.Send(sel("close"))
		p.editPopover.Send(sel("release"))
	}
	if p.editController != 0 {
		delete(panelsByEditController, p.editController)
		p.editController.Send(sel("release"))
	}
	if p.editArea != nil {
		p.editArea.close()
		p.editArea = nil
	}
	if p.editPopoverView != 0 {
		p.editPopoverView.Send(sel("release"))
	}
	if p.previewPopover != 0 {
		p.previewPopover.Send(sel("release"))
	}
	if p.previewController != 0 {
		p.previewController.Send(sel("release"))
	}
	if p.previewDelegate != 0 {
		p.previewDelegate.Send(sel("release"))
	}
	p.observer.Send(sel("release"))
	if p.preview != 0 {
		p.preview.Send(sel("release"))
	}
	p.scroll.Send(sel("release"))
	p.search.Send(sel("release"))
	p.pin.Send(sel("release"))
	p.filterButton.Send(sel("release"))
	p.settingsButton.Send(sel("release"))
	p.clearButton.Send(sel("release"))
	p.shortcutButton.Send(sel("release"))
	if p.nav != nil {
		p.nav.close()
		p.nav = nil
	}
	p.background.Send(sel("release"))
	forgetInteractionPopoversForWindow(send[objc.ID](p.view, sel("window")))
	p.view.Send(sel("release"))
}

func (p *Panel) togglePinned() {
	p.pinned = !p.pinned
	icon := clipboardIconPin
	label := i18n.T(i18n.PanelPinWindow)
	tint := objc.ID(0)
	if p.pinned {
		icon = clipboardIconPinFilled
		label = i18n.T(i18n.PanelUnpinWindow)
		tint = objc.ID(classNSColor).Send(sel("controlAccentColor"))
	}
	p.pin.Send(sel("setImage:"), clipboardIconImage(icon, panelToolbarIconSize))
	p.pin.Send(sel("setContentTintColor:"), tint)
	text := nsString(label)
	p.pin.Send(sel("setAccessibilityLabel:"), text)
	p.pin.Send(sel("setToolTip:"), text)
	p.cx.Emit("pinChanged", p.pinned)
}

func (p *Panel) setGroupSelection(id string) {
	p.groupID = id
	if id != "" {
		p.favoriteOnly = false
	}
	if p.nav != nil {
		p.nav.applySelection(p.groupID, p.favoriteOnly)
	}
	p.updateEmptyState()
}

func (p *Panel) setFavoriteSelection(favorite bool) {
	p.favoriteOnly = favorite
	if favorite {
		p.groupID = ""
	}
	if p.nav != nil {
		p.nav.applySelection(p.groupID, p.favoriteOnly)
	}
	p.updateEmptyState()
}

func (p *Panel) setFilterSelection(filter string) {
	p.filterValue = filter
	if p.nav != nil {
		p.nav.applySelection(p.groupID, p.favoriteOnly)
	}
	p.updateFilterIndicator()
	p.updateEmptyState()
}

func (p *Panel) updateEmptyState() {
	state := emptyState{}
	if !p.previewing {
		state = emptyStateFor(len(p.rows), p.query, p.filterValue, p.favoriteOnly, p.groupID)
	}
	p.setEmptyState(state)
	scroll := send[CGRect](p.scroll, sel("frame"))
	layoutEmptyState(p, scroll.Size.Width, scroll.Origin.Y, scroll.Size.Height)
}

func (p *Panel) updateFooter() {
	if p.multi.Active() {
		p.footer.Send(sel("setStringValue:"), nsString(i18n.Tf(i18n.SelectedCount, p.multi.Len())))
		p.footer.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("labelColor")))
		return
	}
	if p.loading {
		p.footer.Send(sel("setStringValue:"), nsString(i18n.T(i18n.PanelLoading)))
		p.footer.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("tertiaryLabelColor")))
	} else {
		p.footer.Send(sel("setStringValue:"), nsString(i18n.Tf(i18n.PanelCount, p.total)))
		p.footer.Send(sel("setTextColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	}
}

// checkLoadMore asks for the next page when the last visible row nears the
// end of the loaded rows. It runs when the list's clip view reports a bounds
// change (scroll, resize or programmatic scroll), so paging follows the user
// instead of a timer.
func (p *Panel) checkLoadMore() {
	if p.loading || len(p.rows) == 0 {
		return
	}
	window := p.view.Send(sel("window"))
	if window == 0 || !send[bool](window, sel("isVisible")) {
		return
	}
	visible := send[CGRect](p.table, sel("visibleRect"))
	if visible.Size.Height <= 0 {
		return
	}
	point := CGPoint{
		X: visible.Origin.X + 1,
		Y: visible.Origin.Y + visible.Size.Height - 1,
	}
	row := int(send[int64](p.table, sel("rowAtPoint:"), point))
	if needsMoreRows(row, len(p.rows)) {
		p.cx.Emit("loadMore", nil)
	}
}

func needsMoreRows(row, count int) bool {
	return row >= 0 && count > 0 && row >= count-8
}

func int64Value(value any) (int64, bool) {
	switch n := value.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	}
	return 0, false
}
