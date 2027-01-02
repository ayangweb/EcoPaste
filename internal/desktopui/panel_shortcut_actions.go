package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
)

func (s *panelState) bindWindowShortcuts() {
	cfg := s.shortcuts.Get()
	// The arrow keys are the default navigation bindings but can be moved to
	// other actions. Consume them while the list is focused so the widget's
	// built-in arrow selection does not leak through after a rebind; later
	// action bindings on the same key take precedence.
	for _, key := range []string{"up", "down", "left", "right"} {
		s.registerPanelKey(key, core.KeyOptions{When: core.KeyNotEditing, FocusWithin: s.listCommandsRef}, func() {})
	}
	bind := s.bindPanelAction
	bind(shortcut.ShortcutHelp, cfg.ShortcutHelpEnabled, cfg.ShortcutHelp, s.toggleShortcutHelp)
	bind(shortcut.Search, cfg.SearchEnabled, cfg.Search, func() {
		s.dismissPreview()
		s.searchRef.Focus()
	})
	bind(shortcut.PinWindow, cfg.PinWindowEnabled && !s.model.ReadOnly, cfg.PinWindow, func() {
		s.dismissPreview()
		s.toggleWindowPinned()
	})
	bind(shortcut.Copy, cfg.CopyEnabled, cfg.Copy, func() {
		s.dismissPreview()
		s.copyItem(false)
	})
	bind(shortcut.CopyPlain, cfg.CopyPlainEnabled, cfg.CopyPlain, func() {
		s.dismissPreview()
		row, ok := s.selectedRow()
		s.copyItem(ok && row.Kind == "text")
	})
	bind(shortcut.Paste, cfg.PasteEnabled && !s.model.ReadOnly, cfg.Paste, func() {
		s.dismissPreview()
		s.pasteItem()
	})
	bind(shortcut.Delete, cfg.DeleteEnabled && !s.model.ReadOnly, cfg.Delete, s.deleteSelectedItem)
	bind(shortcut.Favorite, cfg.FavoriteEnabled && !s.model.ReadOnly, cfg.Favorite, func() {
		s.dismissPreview()
		s.toggle(true)
	})
	bind(shortcut.Pin, cfg.PinEnabled && !s.model.ReadOnly, cfg.Pin, func() {
		s.dismissPreview()
		s.toggle(false)
	})
	bind(shortcut.Note, cfg.NoteEnabled && !s.model.ReadOnly, cfg.Note, func() {
		s.dismissPreview()
		s.openNoteEditor()
	})
	bind(shortcut.MoveToGroup, cfg.MoveToGroupEnabled && !s.model.ReadOnly && s.model.History != nil, cfg.MoveToGroup, s.openMoveGroupPicker)
	bind(shortcut.Edit, cfg.EditEnabled && !s.model.ReadOnly && s.model.History != nil, cfg.Edit, func() {
		row, ok := s.selectedRow()
		if !ok || row.Kind != "text" || s.multi.Active() {
			return
		}
		s.dismissPreview()
		s.openEditEditor()
	})
	bind(shortcut.Open, cfg.OpenEnabled && !s.model.ReadOnly && s.model.History != nil, cfg.Open, func() {
		row, ok := s.selectedRow()
		if !ok || s.multi.Active() {
			return
		}
		switch {
		case row.Kind == "files" || row.SubKind == "path":
			s.dismissPreview()
			s.revealItem(row.ID)
		case row.Kind == "text" && (row.SubKind == "url" || row.SubKind == "email"):
			s.dismissPreview()
			s.openItem(row.ID)
		}
	})
	bind(shortcut.NewGroup, cfg.NewGroupEnabled && !s.model.ReadOnly && s.model.History != nil, cfg.NewGroup, func() {
		s.dismissPreview()
		s.openCreateGroup()
	})
	if cfg.PreviewEnabled {
		s.bindPanelKey(shortcut.Preview, "space", false, s.togglePreview)
	}
	if cfg.PasteNthEnabled && !s.model.ReadOnly {
		for index, key := range reservedShortcutKeys(s.keyScope, shortcut.PasteNth) {
			s.bindPanelKey(shortcut.PasteNth, key, false, func() {
				s.dismissPreview()
				s.pasteNth(index)
			})
		}
	}
	if cfg.CloseEnabled || s.previewOpen.Get() || s.multi.Active() {
		s.bindPanelKey(shortcut.Close, "escape", false, s.escapePanel)
	}
	s.bindPanelKey("", "mod+a", false, s.selectResults)
	s.bindNavigationShortcut(shortcut.MoveUp, cfg.MoveUpEnabled, cfg.MoveUp, func() { s.moveSelection(-1) })
	s.bindNavigationShortcut(shortcut.MoveDown, cfg.MoveDownEnabled, cfg.MoveDown, func() { s.moveSelection(1) })
	s.bindNavigationShortcut(shortcut.PreviousCollection, cfg.PreviousCollectionEnabled, cfg.PreviousCollection, func() { s.moveCollection(-1) })
	s.bindNavigationShortcut(shortcut.NextCollection, cfg.NextCollectionEnabled, cfg.NextCollection, func() { s.moveCollection(1) })
	for _, item := range []struct {
		action  shortcut.Action
		enabled bool
		keys    []string
		run     func()
	}{
		{shortcut.MoveUp, cfg.MoveUpEnabled, []string{"shift+up"}, func() { s.extendSelection(-1) }},
		{shortcut.MoveDown, cfg.MoveDownEnabled, []string{"shift+down"}, func() { s.extendSelection(1) }},
		{shortcut.JumpFirst, cfg.JumpFirstEnabled, []string{"home", "mod+up"}, func() { s.jumpSelection(false) }},
		{shortcut.JumpLast, cfg.JumpLastEnabled, []string{"end", "mod+down"}, func() { s.jumpSelection(true) }},
		{shortcut.PageUp, cfg.PageUpEnabled, []string{"pageup"}, func() { s.pageSelection(-1) }},
		{shortcut.PageDown, cfg.PageDownEnabled, []string{"pagedown"}, func() { s.pageSelection(1) }},
	} {
		if !item.enabled {
			for _, key := range item.keys {
				s.registerPanelKey(key, core.KeyOptions{When: core.KeyNotEditing, FocusWithin: s.listCommandsRef}, func() {})
			}
			continue
		}
		for _, key := range item.keys {
			s.bindPanelKey(item.action, key, true, item.run)
		}
	}
	// A single-line input submits Shift+Enter as well as Enter. Search owns
	// Shift+Enter, so do not let its submit callback invoke the plain Enter
	// paste binding after a custom Shift shortcut has yielded to the editor.
	if !s.searchComposing {
		s.registerPanelKey("shift+enter", core.KeyOptions{When: core.KeyAlways, FocusWithin: s.searchRef}, func() {})
	}
	// Native selection copying stays available even when the whole-entry Copy
	// action is disabled or rebound in settings.
	if s.livePreviewSelection() && s.previewRef.HoldsFocus() {
		s.bindPanelKey("", "mod+c", false, func() {})
	}
}

// bindNavigationShortcut binds one customizable navigation action. Its stored
// key is independent of the fixed multi-select Shift+Up/Down extension; when
// disabled, the configured key is consumed instead of leaking to the list.
func (s *panelState) bindNavigationShortcut(action shortcut.Action, enabled bool, value string, run func()) {
	var keys []string
	if value != "" || enabled {
		if value == "" {
			value = shortcut.DefaultKeys(action)
		}
		for _, key := range shortcut.ReservedKeysFor(action, value, shortcutPrimaryModifier(s.keyScope)) {
			if normalized := shortcut.NSGoKey(key); normalized != "" {
				keys = append(keys, normalized)
			}
		}
	}
	if !enabled {
		for _, key := range keys {
			s.registerPanelKey(key, core.KeyOptions{When: core.KeyNotEditing, FocusWithin: s.listCommandsRef}, func() {})
		}
		return
	}
	for _, key := range keys {
		s.bindPanelKey(action, key, true, run)
	}
}
