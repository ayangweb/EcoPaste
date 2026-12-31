package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
)

// searchEditingKey reports whether a key belongs to the search field editor
// while the query is being typed, matching the macOS panel's search-mode
// reserve: the unmodified editing keys and the default copy chord. Enter does
// not edit text in a single-line field, so it stays with the window shortcuts
// that may be bound to it. Other window shortcuts still run from the search
// field, as they do from the list.
func searchEditingKey(key string) bool {
	parts := strings.Split(strings.ToLower(key), "+")
	name := parts[len(parts)-1]
	if len(parts) > 1 {
		if name != "c" {
			return false
		}
		for _, modifier := range parts[:len(parts)-1] {
			switch modifier {
			case "control", "ctrl", "command", "mod":
				return true
			}
		}
		return false
	}
	switch name {
	case "space", "tab", "backspace", "delete", "escape", "left", "right", "home", "end":
		return true
	}
	return false
}

// syncSearchDeleteShortcuts mirrors the macOS search-mode delete rule: while
// the search field is focused, Delete removes the selected row when the query
// is empty or when the configured key is not the unmodified Backspace/Delete
// pair that edits text. Modified custom keys such as Alt+Backspace still
// delete, as they do in the macOS window key handler. A KeyAlways binding
// would consume the editing keys before the field sees them.
func (s *panelState) syncSearchDeleteShortcuts() {
	scope := s.keyScope
	if scope == nil {
		return
	}
	s.clearSearchDeleteShortcuts()
	s.searchDeleteScope = scope
	shortcuts := s.shortcuts.Get()

	empty := s.query.Get() == ""
	options := core.KeyOptions{When: core.KeyAlways, FocusWithin: s.searchRef}
	if empty {
		bind := func(key string, run func()) {
			s.searchDelete = append(s.searchDelete, scope.OnKeySequenceWith([]string{key}, options, run))
		}
		bind("mod+a", s.selectResults)
		if shortcuts.MoveUpEnabled {
			bind("shift+up", func() { s.extendSelection(-1) })
		}
		if shortcuts.MoveDownEnabled {
			bind("shift+down", func() { s.extendSelection(1) })
		}
	}
	if !shortcuts.DeleteEnabled {
		return
	}
	for _, key := range reservedShortcutKeys(scope, shortcut.Delete, shortcuts.Delete) {
		if !empty && isUnmodifiedDeletionKey(key) {
			continue
		}
		s.searchDelete = append(s.searchDelete, scope.OnKeySequenceWith([]string{key}, options, s.deleteSelectedItem))
	}
}

// isUnmodifiedDeletionKey reports whether key is one of the unmodified keys
// the search field editor deletes characters with.
func isUnmodifiedDeletionKey(key string) bool {
	return key == "backspace" || key == "delete"
}

func (s *panelState) clearSearchDeleteShortcuts() {
	for _, remove := range s.searchDelete {
		remove()
	}
	s.searchDelete = nil
	s.searchDeleteScope = nil
}
