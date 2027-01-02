package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// ShortcutBinding stores one shortcut's independent switch and key value.
type ShortcutBinding struct {
	Enabled bool   `json:"enabled"`
	Keys    string `json:"keys"`
}

// ActiveKey returns the key to bind, or an empty string when the shortcut is
// disabled or has no recorded key.
func (b ShortcutBinding) ActiveKey() string {
	if !b.Enabled {
		return ""
	}
	return b.Keys
}

// UnmarshalJSON also accepts the legacy plain string form used before
// shortcuts became independently switchable.
func (b *ShortcutBinding) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return err
		}
		if strings.TrimSpace(value) == "" {
			*b = ShortcutBinding{}
		} else {
			*b = ShortcutBinding{Enabled: true, Keys: value}
		}
		return nil
	}
	if string(trimmed) == "null" {
		return nil
	}
	type plain ShortcutBinding
	next := plain(*b)
	if err := json.Unmarshal(trimmed, &next); err != nil {
		return err
	}
	*b = ShortcutBinding(next)
	return nil
}

// Shortcuts holds application-wide and clipboard-window shortcuts.
type Shortcuts struct {
	OpenClipboard  ShortcutBinding `json:"openClipboard"`
	OpenPreference ShortcutBinding `json:"openPreference"`
	// WinV overrides the Windows clipboard history shortcut on Windows.
	WinV   bool            `json:"winV"`
	Window WindowShortcuts `json:"window"`
}

// WindowShortcuts holds shortcuts that only apply while the clipboard panel is
// focused. Explicit fields keep Settings comparable for Store.Update.
type WindowShortcuts struct {
	Paste              ShortcutBinding `json:"paste"`
	PasteNth           ShortcutBinding `json:"pasteNth"`
	Preview            ShortcutBinding `json:"preview"`
	Copy               ShortcutBinding `json:"copy"`
	CopyPlain          ShortcutBinding `json:"copyPlain"`
	Edit               ShortcutBinding `json:"edit"`
	Open               ShortcutBinding `json:"open"`
	Favorite           ShortcutBinding `json:"favorite"`
	Pin                ShortcutBinding `json:"pin"`
	Note               ShortcutBinding `json:"note"`
	MoveToGroup        ShortcutBinding `json:"moveToGroup"`
	Delete             ShortcutBinding `json:"delete"`
	MoveUp             ShortcutBinding `json:"moveUp"`
	MoveDown           ShortcutBinding `json:"moveDown"`
	PreviousCollection ShortcutBinding `json:"previousCollection"`
	NextCollection     ShortcutBinding `json:"nextCollection"`
	JumpFirst          ShortcutBinding `json:"jumpFirst"`
	JumpLast           ShortcutBinding `json:"jumpLast"`
	PageUp             ShortcutBinding `json:"pageUp"`
	PageDown           ShortcutBinding `json:"pageDown"`
	Search             ShortcutBinding `json:"search"`
	PinWindow          ShortcutBinding `json:"pinWindow"`
	NewGroup           ShortcutBinding `json:"newGroup"`
	ShortcutHelp       ShortcutBinding `json:"shortcutHelp"`
	Close              ShortcutBinding `json:"close"`
}

func defaultBinding(action shortcut.Action) ShortcutBinding {
	keys := shortcut.DefaultKeys(action)
	return ShortcutBinding{Enabled: keys != "", Keys: keys}
}

func defaultShortcuts() Shortcuts {
	return Shortcuts{
		OpenClipboard:  defaultBinding(shortcut.OpenClipboard),
		OpenPreference: defaultBinding(shortcut.OpenPreference),
		WinV:           true,
		Window: WindowShortcuts{
			Paste:              defaultBinding(shortcut.Paste),
			PasteNth:           defaultBinding(shortcut.PasteNth),
			Preview:            defaultBinding(shortcut.Preview),
			Copy:               defaultBinding(shortcut.Copy),
			CopyPlain:          defaultBinding(shortcut.CopyPlain),
			Edit:               defaultBinding(shortcut.Edit),
			Open:               defaultBinding(shortcut.Open),
			Favorite:           defaultBinding(shortcut.Favorite),
			Pin:                defaultBinding(shortcut.Pin),
			Note:               defaultBinding(shortcut.Note),
			MoveToGroup:        defaultBinding(shortcut.MoveToGroup),
			Delete:             defaultBinding(shortcut.Delete),
			MoveUp:             defaultBinding(shortcut.MoveUp),
			MoveDown:           defaultBinding(shortcut.MoveDown),
			PreviousCollection: defaultBinding(shortcut.PreviousCollection),
			NextCollection:     defaultBinding(shortcut.NextCollection),
			JumpFirst:          defaultBinding(shortcut.JumpFirst),
			JumpLast:           defaultBinding(shortcut.JumpLast),
			PageUp:             defaultBinding(shortcut.PageUp),
			PageDown:           defaultBinding(shortcut.PageDown),
			Search:             defaultBinding(shortcut.Search),
			PinWindow:          defaultBinding(shortcut.PinWindow),
			NewGroup:           defaultBinding(shortcut.NewGroup),
			ShortcutHelp:       defaultBinding(shortcut.ShortcutHelp),
			Close:              defaultBinding(shortcut.Close),
		},
	}
}

// Binding returns the binding for action.
func (s Shortcuts) Binding(action shortcut.Action) ShortcutBinding {
	switch action {
	case shortcut.OpenClipboard:
		return s.OpenClipboard
	case shortcut.OpenPreference:
		return s.OpenPreference
	default:
		return s.Window.Binding(action)
	}
}

// SetBinding replaces one binding in place.
func (s *Shortcuts) SetBinding(action shortcut.Action, binding ShortcutBinding) {
	switch action {
	case shortcut.OpenClipboard:
		s.OpenClipboard = binding
	case shortcut.OpenPreference:
		s.OpenPreference = binding
	default:
		s.Window.SetBinding(action, binding)
	}
}

// Binding returns the window binding for action.
func (w WindowShortcuts) Binding(action shortcut.Action) ShortcutBinding {
	switch action {
	case shortcut.Paste:
		return w.Paste
	case shortcut.PasteNth:
		return w.PasteNth
	case shortcut.Preview:
		return w.Preview
	case shortcut.Copy:
		return w.Copy
	case shortcut.CopyPlain:
		return w.CopyPlain
	case shortcut.Edit:
		return w.Edit
	case shortcut.Open:
		return w.Open
	case shortcut.Favorite:
		return w.Favorite
	case shortcut.Pin:
		return w.Pin
	case shortcut.Note:
		return w.Note
	case shortcut.MoveToGroup:
		return w.MoveToGroup
	case shortcut.Delete:
		return w.Delete
	case shortcut.MoveUp:
		return w.MoveUp
	case shortcut.MoveDown:
		return w.MoveDown
	case shortcut.PreviousCollection:
		return w.PreviousCollection
	case shortcut.NextCollection:
		return w.NextCollection
	case shortcut.JumpFirst:
		return w.JumpFirst
	case shortcut.JumpLast:
		return w.JumpLast
	case shortcut.PageUp:
		return w.PageUp
	case shortcut.PageDown:
		return w.PageDown
	case shortcut.Search:
		return w.Search
	case shortcut.PinWindow:
		return w.PinWindow
	case shortcut.NewGroup:
		return w.NewGroup
	case shortcut.ShortcutHelp:
		return w.ShortcutHelp
	case shortcut.Close:
		return w.Close
	default:
		return ShortcutBinding{}
	}
}

// SetBinding replaces one window binding in place.
func (w *WindowShortcuts) SetBinding(action shortcut.Action, binding ShortcutBinding) {
	switch action {
	case shortcut.Paste:
		w.Paste = binding
	case shortcut.PasteNth:
		w.PasteNth = binding
	case shortcut.Preview:
		w.Preview = binding
	case shortcut.Copy:
		w.Copy = binding
	case shortcut.CopyPlain:
		w.CopyPlain = binding
	case shortcut.Edit:
		w.Edit = binding
	case shortcut.Open:
		w.Open = binding
	case shortcut.Favorite:
		w.Favorite = binding
	case shortcut.Pin:
		w.Pin = binding
	case shortcut.Note:
		w.Note = binding
	case shortcut.MoveToGroup:
		w.MoveToGroup = binding
	case shortcut.Delete:
		w.Delete = binding
	case shortcut.MoveUp:
		w.MoveUp = binding
	case shortcut.MoveDown:
		w.MoveDown = binding
	case shortcut.PreviousCollection:
		w.PreviousCollection = binding
	case shortcut.NextCollection:
		w.NextCollection = binding
	case shortcut.JumpFirst:
		w.JumpFirst = binding
	case shortcut.JumpLast:
		w.JumpLast = binding
	case shortcut.PageUp:
		w.PageUp = binding
	case shortcut.PageDown:
		w.PageDown = binding
	case shortcut.Search:
		w.Search = binding
	case shortcut.PinWindow:
		w.PinWindow = binding
	case shortcut.NewGroup:
		w.NewGroup = binding
	case shortcut.ShortcutHelp:
		w.ShortcutHelp = binding
	case shortcut.Close:
		w.Close = binding
	}
}

// ShortcutTarget identifies the setting path segment addressed by a shortcut
// path: its scope, action and whether the path controls the enabled switch.
type ShortcutTarget struct {
	Scope   shortcut.Scope
	Action  shortcut.Action
	Enabled bool
}

// ShortcutPath builds the settings path for one shortcut field.
func ShortcutPath(scope shortcut.Scope, action shortcut.Action, enabled bool) string {
	path := "shortcuts." + string(action)
	if scope == shortcut.ScopeWindow {
		path = "shortcuts.window." + string(action)
	}
	if enabled {
		path += ".enabled"
	}
	return path
}

// ParseShortcutPath resolves a settings path to one shortcut field.
func ParseShortcutPath(path string) (ShortcutTarget, bool) {
	rest, ok := strings.CutPrefix(path, "shortcuts.")
	if !ok {
		return ShortcutTarget{}, false
	}
	scope := shortcut.ScopeGlobal
	field := rest
	if after, ok := strings.CutPrefix(rest, "window."); ok {
		scope = shortcut.ScopeWindow
		field = after
	}
	enabled := false
	actionText := field
	if after, ok := strings.CutSuffix(field, ".enabled"); ok {
		enabled = true
		actionText = after
	}
	if strings.Contains(actionText, ".") {
		return ShortcutTarget{}, false
	}
	definition, exists := shortcut.DefinitionFor(shortcut.Action(actionText))
	if !exists || definition.Scope != scope {
		return ShortcutTarget{}, false
	}
	return ShortcutTarget{Scope: scope, Action: definition.Action, Enabled: enabled}, true
}

// IsShortcutPath reports whether path addresses a shortcut binding or switch.
func IsShortcutPath(path string) bool {
	_, ok := ParseShortcutPath(path)
	return ok
}

// ShortcutChange describes one validated shortcut edit.
type ShortcutChange struct {
	Target ShortcutTarget
	Patch  map[string]any
	Next   Shortcuts
}

// BuildShortcutChange validates a shortcut edit and returns the patch to store
// plus the resulting shortcut configuration for conflict checks and rollback.
func BuildShortcutChange(current Settings, path string, value any) (ShortcutChange, error) {
	target, ok := ParseShortcutPath(path)
	if !ok {
		return ShortcutChange{}, fmt.Errorf("unknown shortcut setting %q", path)
	}
	definition, _ := shortcut.DefinitionFor(target.Action)
	binding := current.Shortcuts.Binding(target.Action)
	nextBinding := binding
	fields := map[string]any{}

	if target.Enabled {
		enabled, ok := value.(bool)
		if !ok {
			return ShortcutChange{}, fmt.Errorf("%s must be a bool", path)
		}
		if enabled && strings.TrimSpace(binding.Keys) == "" {
			return ShortcutChange{}, shortcut.ErrMissingKey
		}
		nextBinding.Enabled = enabled
		fields["enabled"] = enabled
	} else {
		if !definition.Customizable {
			return ShortcutChange{}, shortcut.ErrNotCustomizable
		}
		text, ok := value.(string)
		if !ok {
			return ShortcutChange{}, fmt.Errorf("%s must be a string", path)
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			nextBinding.Keys = ""
			nextBinding.Enabled = false
			fields["keys"] = ""
			fields["enabled"] = false
		} else {
			canonical, err := shortcut.Canonical(trimmed, definition.Scope)
			if err != nil {
				return ShortcutChange{}, err
			}
			nextBinding.Keys = canonical
			fields["keys"] = canonical
		}
	}

	var shortcutPatch map[string]any
	if definition.Scope == shortcut.ScopeWindow {
		shortcutPatch = map[string]any{"window": map[string]any{string(target.Action): fields}}
	} else {
		shortcutPatch = map[string]any{string(target.Action): fields}
	}
	patch := map[string]any{"shortcuts": shortcutPatch}

	next := current
	next.Shortcuts.SetBinding(target.Action, nextBinding)
	if err := validate(next); err != nil {
		return ShortcutChange{}, err
	}
	return ShortcutChange{Target: target, Patch: patch, Next: next.Shortcuts}, nil
}

func validateShortcuts(s Settings) error {
	seen := map[shortcut.Scope]map[string]shortcut.Action{}
	for _, definition := range shortcut.Definitions() {
		binding := s.Shortcuts.Binding(definition.Action)
		keys := strings.TrimSpace(binding.Keys)
		if keys == "" {
			if !definition.Customizable {
				return fmt.Errorf("shortcut %s requires a key", definition.Action)
			}
			continue
		}
		if !definition.Customizable {
			if !shortcut.Same(keys, definition.DefaultKeys) {
				return fmt.Errorf("shortcut %s: %w", definition.Action, shortcut.ErrNotCustomizable)
			}
		} else if err := shortcut.Validate(keys, definition.Scope); err != nil {
			return fmt.Errorf("shortcut %s: %w", definition.Action, err)
		}
		if definition.Scope == shortcut.ScopeWindow && shortcut.IsRangeSelectionKey(keys) {
			return fmt.Errorf("shortcut %s: %w: conflicts with range selection", definition.Action, shortcut.ErrConflict)
		}
		if seen[definition.Scope] == nil {
			seen[definition.Scope] = map[string]shortcut.Action{}
		}
		for _, key := range shortcut.ReservedKeys(definition.Action, keys) {
			normalized := shortcut.NSGoKey(key)
			if other, exists := seen[definition.Scope][normalized]; exists {
				return fmt.Errorf("%w: %s conflicts with %s", shortcut.ErrConflict, definition.Action, other)
			}
			seen[definition.Scope][normalized] = definition.Action
		}
	}
	return nil
}
