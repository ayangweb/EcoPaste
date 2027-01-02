package desktopui

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
)

func shortcutPrimaryModifier(cx *core.Scope) string {
	if cx != nil && cx.Env().AppleKeys() {
		return "Command"
	}
	return "Control"
}

func reservedShortcutKeys(cx *core.Scope, action shortcut.Action, values ...string) []string {
	value := ""
	if len(values) > 0 {
		value = values[0]
	}
	if value == "" {
		value = shortcut.DefaultKeys(action)
	}
	reserved := shortcut.ReservedKeysFor(action, value, shortcutPrimaryModifier(cx))
	keys := make([]string, 0, len(reserved))
	for _, key := range reserved {
		if normalized := shortcut.NSGoKey(key); normalized != "" {
			keys = append(keys, normalized)
		}
	}
	return keys
}

func bindPanelShortcuts(cx *core.Scope, state *panelState) {
	state.keyScope = cx
	cx.Cleanup(func() {
		state.keyScope = nil
		state.commandKeys = nil
		state.publishPanelCommandKeys()
	})
	cx.Effect(func() {
		state.shortcuts.Get()
		state.query.Get()
		state.previewOpen.Get()
		state.selectedID.Get()
		state.panelKeysActive()
		state.rebindShortcuts()
	})
}

// Replacing eligible bindings leaves component-owned keys to the native editor
// or control. Returning from an already matched shortcut would swallow them.
func (s *panelState) rebindShortcuts() {
	s.commandKeys = nil
	defer s.publishPanelCommandKeys()
	if s.keyScope == nil || s.keyScope.Disposed() {
		return
	}
	if s.shortcutOwner != nil {
		s.shortcutOwner.Dispose()
	}
	s.keyScope.Run(func() { s.shortcutOwner = s.keyScope.Child() })
	if s.shortcutOwner.Disposed() {
		return
	}
	if !s.panelKeysActive() {
		return
	}
	if top := s.topKeyInteraction(); top != nil {
		if top.toggle == shortcut.ShortcutHelp {
			cfg := s.shortcuts.Get()
			if cfg.ShortcutHelpEnabled {
				for _, key := range reservedShortcutKeys(s.keyScope, shortcut.ShortcutHelp, cfg.ShortcutHelp) {
					s.registerPanelKey(key, core.KeyOptions{When: core.KeyAlways}, s.toggleShortcutHelp)
				}
			}
		}
		return
	}
	s.bindWindowShortcuts()
}

func (s *panelState) registerPanelKey(key string, options core.KeyOptions, run func()) {
	s.shortcutOwner.Run(func() {
		s.shortcutOwner.OnKeyWith(key, options, run)
	})
	s.trackPanelCommandKey(key, options)
}

func (s *panelState) keyRoute(target shortcut.InteractionTarget, action shortcut.Action, key string) shortcut.Route {
	normalized := core.NormalizeShortcut(key, s.keyScope.Env().AppleKeys())
	primary := "ctrl"
	if s.keyScope.Env().AppleKeys() {
		primary = "meta"
	}
	interaction := shortcut.Interaction{Target: target, EditingKey: core.EditsText(normalized)}
	switch target {
	case shortcut.TargetSearch:
		interaction.SearchEmpty = s.query.Get() == ""
		interaction.TextSelected = s.searchSelection.Start != s.searchSelection.End
		interaction.Composing = s.searchComposing
	case shortcut.TargetPreview:
		interaction.TextSelected = s.livePreviewSelection()
	}
	return shortcut.ResolveInteraction(interaction, action, normalized, primary)
}

// A panel command never takes a focused text input's keys by default. For
// ordinary controls, KeyAuto also preserves their activation and navigation.
func panelKeyOptions(key string) core.KeyOptions {
	when := core.KeyNotEditing
	if !strings.Contains(key, "+") {
		when = core.KeyAuto
	}
	return core.KeyOptions{When: when}
}

func (s *panelState) bindPanelKey(action shortcut.Action, key string, repeat bool, run func()) {
	// Preview text keeps Left/Right for caret movement and selection, but
	// customized non-arrow collection shortcuts stay regular panel commands.
	if s.previewOpen.Get() && (action == shortcut.PreviousCollection || action == shortcut.NextCollection) &&
		shortcut.IsHorizontalArrowKey(key) {
		return
	}
	target := shortcut.TargetList
	if s.previewOpen.Get() && s.previewRef.HoldsFocus() {
		target = shortcut.TargetPreview
	}
	route := s.keyRoute(target, action, key)
	if route != shortcut.RouteComponent {
		options := panelKeyOptions(key)
		options.Repeat = repeat
		if target == shortcut.TargetPreview {
			options.When = core.KeyAlways
			options.FocusWithin = s.previewRef
		}
		execute := run
		if route == shortcut.RouteSelection {
			options.When = core.KeyAlways
			execute = func() { s.copyText(s.previewSelection) }
		}
		s.registerPanelKey(key, options, execute)
	}
	if s.keyRoute(shortcut.TargetSearch, action, key) == shortcut.RoutePanel {
		s.registerPanelKey(key, core.KeyOptions{When: core.KeyAlways, FocusWithin: s.searchRef, Repeat: repeat}, run)
	}
	// The history list opts into panel commands; other focused controls keep
	// their own activation and navigation through KeyAuto above.
	s.registerPanelKey(key, core.KeyOptions{When: core.KeyNotEditing, FocusWithin: s.listCommandsRef, Repeat: repeat}, run)
}

func (s *panelState) bindPanelAction(action shortcut.Action, enabled bool, value string, run func()) {
	if !enabled {
		return
	}
	for _, key := range reservedShortcutKeys(s.keyScope, action, value) {
		s.bindPanelKey(action, key, false, run)
	}
}

func (s *panelState) escapePanel() {
	switch {
	case s.previewOpen.Get():
		s.closePreview()
	case s.multi.Active():
		s.endSelection()
	case s.shortcuts.Get().CloseEnabled && s.model.OnHide != nil:
		s.model.OnHide()
	}
}

const historyPageRowHeight = 64.0

func (s *panelState) pageSelection(direction int) {
	if len(s.rows.Get()) == 0 {
		return
	}
	page := 1
	if s.listAreaRef != nil {
		if bounds, ok := s.listAreaRef.Bounds(); ok && bounds.Size.Height > 0 {
			page = max(int(float64(bounds.Size.Height)/historyPageRowHeight), 1)
		}
	}
	s.moveSelection(direction * page)
}

func (s *panelState) dismissPreview() {
	if s.previewOpen.Get() {
		s.clearPreviewSelection()
		s.previewAnchorOff.Set(false)
		s.previewOpen.Set(false)
	}
}

// Input submission is also used by assistive technology, outside the keymap.
func submitSearch(state *panelState) func(string) {
	return func(string) {
		cfg := state.shortcuts.Get()
		if state.panelKeysActive() && state.topKeyInteraction() == nil && !state.searchComposing && cfg.PasteEnabled && shortcut.Same(cfg.Paste, shortcut.DefaultKeys(shortcut.Paste)) {
			state.activateSelection()
		}
	}
}

func (s *panelState) toggleWindowPinned() {
	if !s.model.ReadOnly {
		s.pinned.Set(!s.pinned.Get())
	}
}
