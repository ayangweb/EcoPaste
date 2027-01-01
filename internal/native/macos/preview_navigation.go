//go:build darwin

package macos

import "github.com/ayangweb/EcoPaste/internal/presentation"

// previewKeyAction maps a key press to an action while the preview popover
// is open using the default window shortcut configuration.
func previewKeyAction(key uint16, flags uint64, row presentation.HistoryRow) (string, bool) {
	return previewKeyActionWith(presentation.DefaultPanelShortcuts(), key, flags, row)
}

// selectedRow returns the row marked as selected, or an empty row when the
// list has no selection.
func (p *Panel) selectedRow() presentation.HistoryRow {
	if index := p.selectedIndex(); index >= 0 {
		return p.rows[index]
	}
	return presentation.HistoryRow{}
}

// runPreviewAction applies an action after the shared ownership policy gave
// the key to the preview. Text editing never reaches this path.
func (p *Panel) runPreviewAction(action string, key uint16, repeat bool, row presentation.HistoryRow) bool {
	switch action {
	case "suppress":
		return true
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
	case "delete":
		if repeat {
			return true
		}
		if p.deleteRow(row) {
			p.cx.Emit("hidePreview", nil)
		}
	default:
		if repeat {
			return true
		}
		p.cx.Emit("hidePreview", nil)
		return p.runPanelAction(action, row, false)
	}
	return true
}
