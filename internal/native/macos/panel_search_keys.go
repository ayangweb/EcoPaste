//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func searchModeKeyAction(key uint16, flags uint64, searchEmpty bool) (string, bool) {
	return searchModeKeyActionWith(presentation.DefaultPanelShortcuts(), key, flags, searchEmpty)
}

func searchModeKeyActionWith(shortcuts presentation.PanelShortcuts, key uint16, flags uint64, searchEmpty bool) (string, bool) {
	unmodified := userModifiers(flags) == 0
	switch {
	case key == keyUpArrow && unmodified:
		if !shortcuts.MoveUpEnabled {
			return "suppress", true
		}
		return "previousRow", true
	case key == keyDownArrow && unmodified:
		if !shortcuts.MoveDownEnabled {
			return "suppress", true
		}
		return "nextRow", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Paste, key, flags):
		// The default paste keeps its Command-Return and Command-V aliases in
		// the list, but in the search field modified Enter and Command-V stay
		// with the field editor.
		if !unmodified && shortcut.Same(shortcuts.Paste, shortcut.DefaultKeys(shortcut.Paste)) {
			return "", false
		}
		return "activate", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Delete, key, flags) && (searchEmpty || !isDeletionKey(key)):
		return "delete", true
	case panelShortcutMatchesAction(shortcuts, shortcut.Close, key, flags):
		return "hide", true
	}
	return "", false
}

func isDeletionKey(key uint16) bool {
	return key == keyDelete || key == keyForwardDelete
}

// handleSearchKey keeps the list keyboard contract while the search field
// has focus. The panel's key monitor runs before AppKit dispatches the event,
// so claiming a key here stops the field editor from also acting on it.
func (p *Panel) handleSearchKey(key uint16, flags uint64, repeat bool) bool {
	if p.previewing || !p.searchFieldFocused() || p.searchHasMarkedText() {
		return false
	}
	empty := p.searchText() == ""
	// Space only previews from an empty search so it can never be swallowed
	// while the user is typing a query that contains spaces.
	if panelShortcutMatchesAction(p.shortcuts, shortcut.Preview, key, flags) {
		if !empty {
			return false
		}
		if !repeat {
			if p.multi.Active() {
				// Space toggles the focused row in selection mode, the same as
				// it does when the list owns the keyboard.
				p.batchAction("preview", false)
			} else if p.selection != "" {
				p.cx.Emit("preview", p.selection)
			}
		}
		return true
	}
	action, handled := searchModeKeyActionWith(p.shortcuts, key, flags, empty)
	if !handled {
		return false
	}
	if p.batchAction(action, repeat) {
		return true
	}
	switch action {
	case "previousRow", "nextRow":
		// Repeats are welcome here: holding an arrow keeps moving the
		// selection and scrolling the list, matching native list behavior.
		p.applyNavigation(action)
	case "suppress":
	case "activate":
		if !repeat {
			p.activateSelection()
		}
	case "delete":
		if !repeat {
			p.deleteCurrentRow()
		}
	case "hide":
		p.cx.Emit("hide", nil)
	}
	return true
}

// searchFieldFocused reports whether this panel window is key and its search
// field owns the current editor. When a text field is focused AppKit keeps the
// field editor (an NSTextView) as first responder, so checking the editor
// rather than the control is required.
func (p *Panel) searchFieldFocused() bool {
	if p.search == 0 {
		return false
	}
	window := p.view.Send(sel("window"))
	if window == 0 || !send[bool](window, sel("isKeyWindow")) {
		return false
	}
	responder := send[objc.ID](window, sel("firstResponder"))
	if responder == p.search {
		return true
	}
	editor := send[objc.ID](p.search, sel("currentEditor"))
	return editor != 0 && responder == editor
}

// searchHasMarkedText reports whether an input method is composing text in
// the search field. Claiming keys during composition would break candidate
// selection and IME confirmation, so the list handlers yield to the editor.
func (p *Panel) searchHasMarkedText() bool {
	editor := send[objc.ID](p.search, sel("currentEditor"))
	if editor == 0 {
		return false
	}
	return send[bool](editor, sel("hasMarkedText"))
}

func (p *Panel) searchText() string {
	if p.search == 0 {
		return ""
	}
	return goString(p.search.Send(sel("stringValue")))
}

// activateSelection runs the selected row's default action.
func (p *Panel) activateSelection() {
	if p.selection != "" {
		p.cx.Emit("activate", p.selection)
	}
}

// deleteCurrentRow removes the selected row, honoring the row's own delete
// permission and confirmation. It shares the delete path used by the table
// and preview keyboard handlers.
func (p *Panel) deleteCurrentRow() {
	index := p.selectedIndex()
	if index < 0 || index >= len(p.rows) {
		return
	}
	p.deleteRow(p.rows[index])
}
