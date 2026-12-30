//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type panelBatch struct {
	multi           presentation.MultiSelection
	selectionToken  uint64
	dragStarted     bool
	multiFocusShown bool
	batchButtons    [6]objc.ID
}

const (
	selectionToggle = iota
	selectionDelete
	selectionMore
	selectionCopy
	selectionPaste
	selectionAll
)

func (p *Panel) buildSelectionTools() {
	for index, spec := range []struct {
		icon  clipboardIcon
		label i18n.Key
	}{
		{clipboardIconMultiSelect, i18n.MultiSelect}, {clipboardIconTrash, i18n.CommonDelete}, {clipboardIconDots, i18n.SelectionActions}, {clipboardIconCopy, i18n.BatchCopyText}, {clipboardIconClipboard, i18n.BatchPasteText}, {clipboardIconSelectAll, i18n.SelectResults},
	} {
		button := newToolbarButton(spec.icon, "selectionPressed:", spec.label, true)
		p.batchButtons[index] = button
		panelsByControl[button] = p
		button.Send(sel("setTag:"), int64(index))
		p.view.Send(sel("addSubview:"), button)
	}
	p.updateSelectionTools()
}
func (p *Panel) updateSelectionTools() {
	active := p.multi.Active()
	opts := p.multi.Options()
	copyLabel, pasteLabel := opts.TransferLabels()
	label, icon, tooltip := i18n.MultiSelect, clipboardIconMultiSelect, i18n.MultiSelectTooltip
	if active {
		label, icon, tooltip = i18n.ExitSelection, clipboardIconX, i18n.ExitSelectionTooltip
	}
	toggle := p.batchButtons[selectionToggle]
	toggle.Send(sel("setImage:"), clipboardIconImage(icon, panelToolbarIconSize))
	if active {
		toggle.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("controlAccentColor")))
	} else {
		toggle.Send(sel("setContentTintColor:"), objc.ID(classNSColor).Send(sel("secondaryLabelColor")))
	}
	labels := []i18n.Key{label, i18n.CommonDelete, i18n.SelectionActions, copyLabel, pasteLabel, i18n.SelectResults}
	tooltips := []i18n.Key{tooltip, i18n.BatchDeleteTooltip, i18n.SelectionActionsTooltip, copyTooltipKey(copyLabel), pasteTooltipKey(pasteLabel), i18n.SelectResultsTooltip}
	for i, button := range p.batchButtons {
		visible := i == selectionToggle || active && (i == selectionAll || i == selectionMore && p.multi.Len() > 0 || i == selectionDelete && opts.Deletable > 0 || (i == selectionPaste || i == selectionCopy) && (opts.Text || opts.Files))
		button.Send(sel("setHidden:"), !visible)
		button.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(labels[i])))
		button.Send(sel("setToolTip:"), nsString(i18n.T(tooltips[i])))
	}
	p.clearButton.Send(sel("setHidden:"), active)
	layoutFooter(p, bounds(p.view).Size.Width)
	p.updateFooter()
}

func copyTooltipKey(label i18n.Key) i18n.Key {
	if label == i18n.BatchCopyFiles {
		return i18n.BatchCopyFilesTooltip
	}
	return i18n.BatchCopyTextTooltip
}

func pasteTooltipKey(label i18n.Key) i18n.Key {
	if label == i18n.BatchPasteFiles {
		return i18n.BatchPasteFilesTooltip
	}
	return i18n.BatchPasteTextTooltip
}
func panelSelectionPressed(_ objc.ID, _ objc.SEL, sender objc.ID) {
	p := panelsByControl[sender]
	if p == nil {
		return
	}
	switch send[int64](sender, sel("tag")) {
	case selectionToggle:
		if p.multi.Active() {
			p.endSelection()
		} else {
			p.startSelection()
			p.refreshSelection()
		}
	case selectionAll:
		p.selectResults()
	case selectionDelete:
		p.requestBatch(presentation.BatchDelete, "")
	case selectionCopy:
		p.requestBatch(presentation.BatchCopy, "")
	case selectionPaste:
		p.requestBatch(presentation.BatchPaste, "")
	case selectionMore:
		menu := objc.ID(class("NSMenu")).Send(sel("new"))
		defer menu.Send(sel("release"))
		p.populateBatchMenu(menu)
		menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0), CGPoint{Y: bounds(sender).Size.Height}, sender)
	}
}
func (p *Panel) prepareSelection() {
	cancelPendingClick(p.table)
	p.pendingClick = ""
	if p.previewing {
		p.closePreview()
		p.cx.Emit("hidePreview", nil)
	}
	p.view.Send(sel("window")).Send(sel("makeFirstResponder:"), p.table)
}
func (p *Panel) startSelection() {
	p.prepareSelection()
	p.multiFocusShown = false
	p.multi.Start(p.selection)
}
func (p *Panel) endSelection() {
	if !p.multi.Active() {
		return
	}
	p.selectionToken++
	p.multiFocusShown = false
	p.multi.Reset()
	p.table.Send(sel("setAllowsEmptySelection:"), false)
	p.updateSelectionTools()
	if index := p.selectedIndex(); index >= 0 {
		p.selectRowIndex(index, false)
	}
	p.refreshVisibleSelection()
}
func (p *Panel) selectMultiple(index int, extend, additive bool) {
	p.selectMultipleFocus(index, extend, additive, false)
}

func (p *Panel) selectMultipleFocus(index int, extend, additive, focusShown bool) {
	if index < 0 || index >= len(p.rows) || p.selectionIntent == selectionFirst {
		return
	}
	p.prepareSelection()
	p.multi.Click(p.rows, p.selection, index, extend, additive)
	p.selection = p.rows[index].ID
	p.multiFocusShown = focusShown
	p.cx.Emit("select", p.selection)
	p.refreshSelection()
	p.table.Send(sel("scrollRowToVisible:"), int64(index))
}
func (p *Panel) selectResults() {
	if p.selectionIntent == selectionFirst {
		return
	}
	p.startSelection()
	if int64(len(p.rows)) == p.total && !p.loading {
		items := make([]presentation.SelectionItem, 0, len(p.rows))
		for _, row := range p.rows {
			items = append(items, row.SelectionItem())
		}
		p.multi.All(items, p.selection)
		p.refreshSelection()
		return
	}
	p.refreshSelection()
	p.cx.Emit("selectResults", p.selectionToken)
}
func (p *Panel) refreshSelection() {
	p.selectionToken++
	p.updateSelectionTools()
	p.syncCheckedRows()
}
func (p *Panel) syncCheckedRows() {
	p.table.Send(sel("setAllowsEmptySelection:"), true)
	indexes := objc.ID(class("NSMutableIndexSet")).Send(sel("new"))
	defer indexes.Send(sel("release"))
	for index, row := range p.rows {
		if p.multi.Position(row.ID) > 0 {
			indexes.Send(sel("addIndex:"), int64(index))
		}
	}
	p.table.Send(sel("selectRowIndexes:byExtendingSelection:"), indexes, false)
	p.refreshVisibleSelection()
}
func (p *Panel) updateOrderLabel(cell objc.ID, index int) {
	normalizeHistoryRowBackground(cell)
	active := p.multi.Active()
	badge := viewWithTag(cell, rowOrderTag)
	viewWithTag(cell, rowIconTag).Send(sel("setHidden:"), active)
	badge.Send(sel("setHidden:"), !active)
	if !active {
		setHistoryRowFocused(cell, false)
		setSelectionBadgePosition(badge, 0)
		return
	}
	id := p.rows[index].ID
	setHistoryRowFocused(cell, p.multiFocusShown && id == p.selection)
	setSelectionBadgePosition(badge, p.multi.Position(id))
}
func (p *Panel) selectionKey(key uint16, flags uint64, repeat bool) bool {
	if p.previewing || !send[bool](p.view.Send(sel("window")), sel("isKeyWindow")) {
		return false
	}
	if p.searchFieldFocused() && (p.searchHasMarkedText() || p.searchText() != "") {
		return false
	}
	if commandShortcut(flags) && shortcutKeyName(key) == "A" {
		if !repeat {
			p.selectResults()
		}
		return true
	}
	if userModifiers(flags) == shiftModifier && (key == keyUpArrow || key == keyDownArrow) {
		if key == keyUpArrow && p.shortcuts.MoveUpEnabled {
			p.selectMultipleFocus(nextRowIndex(p.selectedIndex(), -1, len(p.rows)), true, false, true)
		}
		if key == keyDownArrow && p.shortcuts.MoveDownEnabled {
			p.selectMultipleFocus(nextRowIndex(p.selectedIndex(), 1, len(p.rows)), true, false, true)
		}
		return true
	}
	if p.multi.Active() && key == keyEscape {
		p.endSelection()
		return true
	}
	return false
}
func (p *Panel) batchAction(action string, repeat bool) bool {
	if !p.multi.Active() {
		return false
	}
	if repeat {
		return true
	}
	switch action {
	case "copy", "copyPlain":
		p.requestBatch(presentation.BatchCopy, "")
	case "copyReverse":
		p.requestBatchOrder(presentation.BatchCopy, "", true)
	case "activate":
		p.requestBatch(presentation.BatchPaste, "")
	case "activateReverse":
		p.requestBatchOrder(presentation.BatchPaste, "", true)
	case "delete":
		p.requestBatch(presentation.BatchDelete, "")
	case "toggleFavorite":
		p.requestBatch(p.multi.Options().Favorite, "")
	case "togglePinned":
		p.requestBatch(p.multi.Options().Pin, "")
	case "preview":
		p.selectMultipleFocus(p.selectedIndex(), false, false, true)
	case "hide":
		p.endSelection()
	case "editNote", "open", "reveal", "saveImage":
	default:
		return false
	}
	return true
}

// addSelectionRow keeps selection mode active and checks an unchecked row
// before a context menu opens, so batch actions never act on an unseen target.
func (p *Panel) addSelectionRow(index int) {
	if index < 0 || index >= len(p.rows) || p.multi.Position(p.rows[index].ID) > 0 {
		return
	}
	p.selectMultipleFocus(index, false, false, false)
}

// pruneSelection drops checked rows that disappeared from a result set whose
// pages are all loaded. Partial result sets keep their off-page selection.
func (p *Panel) pruneSelection() {
	if !p.multi.Active() || p.loading || int64(len(p.rows)) != p.total {
		return
	}
	keep := make(map[string]struct{}, len(p.rows))
	for _, row := range p.rows {
		keep[row.ID] = struct{}{}
	}
	if p.multi.Retain(keep) {
		p.refreshSelection()
	}
}

func (p *Panel) requestBatch(action presentation.BatchAction, groupID string) {
	p.requestBatchOrder(action, groupID, false)
}

func (p *Panel) requestBatchOrder(action presentation.BatchAction, groupID string, reverse bool) {
	if !p.multi.Active() || p.multi.Len() == 0 {
		return
	}
	req := p.multi.Request(action, groupID)
	if reverse {
		req = p.multi.RequestReverse(action, groupID)
	}
	req.Token = p.selectionToken
	if action == presentation.BatchDelete {
		if len(req.IDs) == 0 {
			p.Command("notice", Notice{Kind: NoticeError, Title: i18n.T(i18n.BatchAllProtected)})
			return
		}
		title, detail := req.DeletePrompt()
		alert := newAlert(title, detail, i18n.T(i18n.CommonDelete), i18n.T(i18n.CommonCancel))
		defer alert.Send(sel("release"))
		if runPanelAlert(alert) != 1000 || req.Token != p.selectionToken {
			return
		}
	}
	p.cx.Emit("batch", req)
}
