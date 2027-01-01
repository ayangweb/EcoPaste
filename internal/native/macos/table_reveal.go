//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

func (p *Panel) rowRevealProgress(id string) float64 {
	if state := p.rowReveals[id]; state != nil {
		return state.value
	}
	return 0
}

func (p *Panel) animateRowReveal(row int, reveal bool) {
	if row < 0 || row >= len(p.rows) {
		return
	}
	id := p.rows[row].ID
	state := p.rowReveals[id]
	if state == nil {
		if !reveal {
			return
		}
		state = &transition{view: p.table}
		state.redraw = p.applyRowReveals
		if p.rowReveals == nil {
			p.rowReveals = make(map[string]*transition)
		}
		p.rowReveals[id] = state
	}
	target := 0.0
	if reveal {
		target = 1
	}
	window := p.view.Send(sel("window"))
	if window == 0 || !send[bool](window, sel("isVisible")) || reduceMotionEnabled() {
		state.snap(target)
		return
	}
	state.setTarget(target)
}

// A stable ID, rather than a retained cell or index, owns each transition.
// Reuse, reordering and appending a page can therefore keep the same progress.
func (p *Panel) applyRowReveals() {
	if len(p.rowReveals) == 0 || p.table == 0 {
		return
	}
	wasUpdating := p.rowRevealLayout
	p.rowRevealLayout = true
	defer func() { p.rowRevealLayout = wasUpdating }()
	clip := p.scroll.Send(sel("contentView"))
	origin := bounds(clip).Origin
	first := firstVisibleRow(p.table)
	anchor := send[CGRect](p.table, sel("rectOfRow:"), int64(first)).Origin.Y
	indexes := objc.ID(class("NSMutableIndexSet")).Send(sel("new"))
	defer indexes.Send(sel("release"))
	firstChanged := len(p.rows)
	for id, state := range p.rowReveals {
		row := p.rowIndex(id)
		if row < 0 || row >= len(p.rowHeights) || row >= len(p.rowMetrics) {
			continue
		}
		p.rowHeights[row] = p.rowMetrics[row].heightAt(state.value)
		indexes.Send(sel("addIndex:"), int64(row))
		firstChanged = min(firstChanged, row)
	}
	// NSTableView must lay out the shared scalar directly, without adding a
	// second implicit animation that would lag behind the content crossfade.
	p.notifyRowHeights(indexes)
	p.syncTableFrame()
	p.table.Send(sel("layoutSubtreeIfNeeded"))
	if firstChanged < first {
		origin.Y += send[CGRect](p.table, sel("rectOfRow:"), int64(first)).Origin.Y - anchor
		clip.Send(sel("scrollToPoint:"), origin)
		p.scroll.Send(sel("reflectScrolledClipView:"), clip)
	}
	for id, state := range p.rowReveals {
		row := p.rowIndex(id)
		if row < 0 {
			continue
		}
		cell := p.table.Send(sel("viewAtColumn:row:makeIfNecessary:"), int64(0), int64(row), false)
		if layout := rowLayoutFor(cell); layout != nil && layout.rowID == id {
			applyHistoryRowReveal(cell, state.value)
			layoutHistoryRow(cell, bounds(cell).Size)
		}
		if state.value == 0 && state.target == 0 {
			delete(p.rowReveals, id)
		}
	}
}

func (p *Panel) notifyRowHeights(indexes objc.ID) {
	wasUpdating := p.rowRevealLayout
	p.rowRevealLayout = true
	defer func() { p.rowRevealLayout = wasUpdating }()
	contextClass := objc.ID(class("NSAnimationContext"))
	contextClass.Send(sel("beginGrouping"))
	contextClass.Send(sel("currentContext")).Send(sel("setDuration:"), 0.0)
	p.table.Send(sel("noteHeightOfRowsWithIndexesChanged:"), indexes)
	contextClass.Send(sel("endGrouping"))
}

func (p *Panel) settleRowReveals() {
	// The batch redraw removes settled entries, so retire every frame owner
	// before applying the final state instead of snapping during iteration.
	for _, state := range p.rowReveals {
		state.stop()
		state.value, state.target = 0, 0
	}
	p.applyRowReveals()
	p.stopRowReveals()
}

func (p *Panel) stopRowReveals() {
	for _, state := range p.rowReveals {
		state.stop()
	}
	p.rowReveals = nil
	p.originalRow = -1
}
