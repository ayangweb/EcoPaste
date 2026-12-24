//go:build darwin

package macos

import "github.com/ayangweb/EcoPaste/internal/presentation"

// previewKeyAction maps a key press to an action while the preview popover
// is open. Space and Escape explicitly close it, Return activates the
// selected row, and every other key reuses the list keyboard contract.
// Command-C with a text selection is handled before this mapping, in
// handlePreviewKey, because the selection belongs to the text view rather
// than to the list.
func previewKeyAction(key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	return previewKeyActionWith(defaultPanelKeymap(), key, flags, row)
}

func previewKeyActionWith(km panelKeymap, key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	if key == keyEscape {
		return "hide", true
	}
	if key == keySpace && userModifiers(flags) == 0 {
		if km.enabled("preview") {
			return "hide", true
		}
		return "", false
	}
	return historyKeyActionWith(km, key, flags, row)
}

// selectedRow returns the row marked as selected, or an empty row when the
// list has no selection.
func (p *Panel) selectedRow() presentation.HistoryRow {
	if index := p.selectedIndex(); index >= 0 {
		return p.rows[index]
	}
	return presentation.HistoryRow{}
}

// handlePreviewKey keeps the list's keyboard contract while the popover
// holds focus. A text selection owns Command-C so copying a fragment never
// collapses into copying its whole entry. Navigation moves the selection and
// refreshes the preview in place instead of dismissing it; only Space, Escape,
// Return and the item actions close the popover.
func (p *Panel) handlePreviewKey(key uint16, flags uint64, repeat bool) bool {
	if !p.previewing {
		return false
	}
	if p.copyPreviewSelection(key, flags) {
		return true
	}
	row := p.selectedRow()
	action, handled := previewKeyActionWith(p.keymapValue(), key, flags, row)
	if !handled {
		return false
	}
	switch action {
	case "hide", "preview":
		// A held Space auto-repeats; only the first press toggles so the
		// popover cannot flicker open and shut.
		if repeat && key == keySpace {
			return true
		}
		p.cx.Emit("hidePreview", nil)
	case "focusSearch":
		p.cx.Emit("hidePreview", nil)
		p.focusSearch()
	case "firstRow", "lastRow", "pageUp", "pageDown", "previousRow", "nextRow":
		before := p.selection
		p.applyNavigation(action)
		if p.selection != before {
			p.cx.Emit("previewSelection", p.selection)
		}
	case "activate":
		if repeat {
			return true
		}
		p.cx.Emit("hidePreview", nil)
		p.cx.Emit("activate", p.selection)
	case "delete":
		if repeat {
			return true
		}
		if p.deleteRow(row) {
			p.cx.Emit("hidePreview", nil)
		}
	default:
		p.cx.Emit("hidePreview", nil)
		p.cx.Emit(action, p.selection)
	}
	return true
}
