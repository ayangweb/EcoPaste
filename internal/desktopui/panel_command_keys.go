package desktopui

import (
	"slices"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
)

func (s *panelState) trackPanelCommandKey(key string, options core.KeyOptions) {
	if s.model.OnPanelCommandKeys == nil {
		return
	}
	normalized := core.NormalizeShortcut(key, s.keyScope.Env().AppleKeys())
	name, shifted := strings.CutPrefix(normalized, "shift+")
	printable := len(name) == 1 && name[0] >= 0x21 && name[0] <= 0x7e
	if !shifted || (!printable && !shortcut.IsNumpadKey(name)) {
		return
	}
	if options.FocusWithin != nil && !options.FocusWithin.HoldsFocus() {
		return
	}
	if options.When != core.KeyAlways && s.searchRef.HoldsFocus() {
		return
	}
	if !slices.Contains(s.commandKeys, normalized) {
		s.commandKeys = append(s.commandKeys, normalized)
	}
}

func (s *panelState) publishPanelCommandKeys() {
	if s.model.OnPanelCommandKeys == nil {
		return
	}
	keys := s.commandKeys
	if s.keyScope == nil || !s.panelKeysActive() || s.searchComposing ||
		s.noteOpen.Get() || s.editOpen.Get() || s.clearOpen.Get() ||
		s.deleteOpen.Get() || s.groupDeleteOpen.Get() || s.groupPromptOpen.Get() {
		keys = nil
	}
	if slices.Equal(keys, s.publishedCommandKeys) {
		return
	}
	s.publishedCommandKeys = slices.Clone(keys)
	s.model.OnPanelCommandKeys(slices.Clone(keys))
}
