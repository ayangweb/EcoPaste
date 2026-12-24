package settings

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// GlobalStored returns the raw stored binding for a global shortcut. An empty
// value is the legacy disabled form.
func (s Shortcuts) GlobalStored(id string) string {
	switch id {
	case shortcut.GlobalOpenClipboard:
		return s.OpenClipboard
	case shortcut.GlobalOpenPreference:
		return s.OpenPreference
	}
	return ""
}

// GlobalBinding resolves the configured binding and enabled state for a
// global shortcut. Legacy empty values show the default while staying off, so
// turning the shortcut on needs no retyping.
func (s Shortcuts) GlobalBinding(id string) (binding string, enabled bool) {
	action, ok := shortcut.GlobalActionByID(id)
	if !ok {
		return "", false
	}
	stored := strings.TrimSpace(s.GlobalStored(id))
	if stored == "" {
		return shortcut.DefaultBinding(action, false), false
	}
	return stored, !s.GlobalDisabled[id]
}

// EffectiveGlobal returns the active global binding, or an empty string when
// the shortcut is disabled or its stored value is empty.
func (s Shortcuts) EffectiveGlobal(id string) string {
	binding, enabled := s.GlobalBinding(id)
	if !enabled {
		return ""
	}
	return binding
}

// ActiveGlobals returns the active global bindings in registry order.
func (s Shortcuts) ActiveGlobals() []string {
	active := make([]string, 0, 2)
	for _, action := range shortcut.GlobalActions() {
		if binding := s.EffectiveGlobal(action.ID); binding != "" {
			active = append(active, binding)
		}
	}
	return active
}

// OtherActiveGlobals returns the active global bindings except exclude.
func (s Shortcuts) OtherActiveGlobals(exclude string) []string {
	active := make([]string, 0, 2)
	for _, action := range shortcut.GlobalActions() {
		if action.ID == exclude {
			continue
		}
		if binding := s.EffectiveGlobal(action.ID); binding != "" {
			active = append(active, binding)
		}
	}
	return active
}

// ShortcutValues returns the presentation state for every registered
// shortcut, global and in-app.
func (s Shortcuts) ShortcutValues(mac bool) map[string]shortcut.Value {
	values := shortcut.AppValues(s.App, mac)
	for _, action := range shortcut.GlobalActions() {
		binding, enabled := s.GlobalBinding(action.ID)
		def := shortcut.DefaultBinding(action, mac)
		values[action.ID] = shortcut.Value{
			Binding: binding,
			Default: def,
			Enabled: enabled,
			Custom:  !shortcut.Equal(binding, def),
		}
	}
	return values
}
