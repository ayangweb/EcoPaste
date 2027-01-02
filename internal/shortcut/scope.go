package shortcut

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// Scope separates application-wide shortcuts from shortcuts that only work
// while the clipboard panel is focused.
type Scope string

const (
	ScopeGlobal Scope = "global"
	ScopeWindow Scope = "window"
)

// Action identifies one configurable shortcut independently of its key value.
type Action string

const (
	OpenClipboard  Action = "openClipboard"
	OpenPreference Action = "openPreference"

	Paste              Action = "paste"
	PasteNth           Action = "pasteNth"
	Preview            Action = "preview"
	Copy               Action = "copy"
	CopyPlain          Action = "copyPlain"
	Edit               Action = "edit"
	Open               Action = "open"
	Favorite           Action = "favorite"
	Pin                Action = "pin"
	Note               Action = "note"
	MoveToGroup        Action = "moveToGroup"
	Delete             Action = "delete"
	MoveUp             Action = "moveUp"
	MoveDown           Action = "moveDown"
	PreviousCollection Action = "previousCollection"
	NextCollection     Action = "nextCollection"
	JumpFirst          Action = "jumpFirst"
	JumpLast           Action = "jumpLast"
	PageUp             Action = "pageUp"
	PageDown           Action = "pageDown"
	Search             Action = "search"
	PinWindow          Action = "pinWindow"
	NewGroup           Action = "newGroup"
	ShortcutHelp       Action = "shortcutHelp"
	Close              Action = "close"
)

// Definition describes one shortcut exposed in settings.
type Definition struct {
	Action       Action
	Scope        Scope
	Customizable bool
	DefaultKeys  string
}

// PrimaryModifier returns the platform's main shortcut modifier in stored form.
func PrimaryModifier() string {
	if runtime.GOOS == "darwin" {
		return "Command"
	}
	return "Control"
}

// Primary returns key combined with the platform's main modifier.
func Primary(key string) string {
	return PrimaryModifier() + "+" + key
}

// Composite returns key combined with extra modifiers and the platform's main
// modifier, e.g. Composite("Alt+C") = "Command+Alt+C" on macOS.
func Composite(key string) string {
	return PrimaryModifier() + "+" + key
}

// Definitions lists every configurable shortcut in display order.
func Definitions() []Definition {
	return []Definition{
		{Action: OpenClipboard, Scope: ScopeGlobal, Customizable: true, DefaultKeys: "Alt+C"},
		{Action: OpenPreference, Scope: ScopeGlobal, Customizable: true, DefaultKeys: "Alt+X"},

		{Action: Paste, Scope: ScopeWindow, Customizable: true, DefaultKeys: "Enter"},
		{Action: PasteNth, Scope: ScopeWindow, Customizable: false, DefaultKeys: Primary("1..0")},
		{Action: Preview, Scope: ScopeWindow, Customizable: false, DefaultKeys: "Space"},
		{Action: Copy, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("C")},
		{Action: CopyPlain, Scope: ScopeWindow, Customizable: true, DefaultKeys: Composite("Alt+C")},
		{Action: Edit, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("E")},
		{Action: Open, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("O")},
		{Action: Favorite, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("D")},
		{Action: Pin, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("T")},
		{Action: Note, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("M")},
		{Action: MoveToGroup, Scope: ScopeWindow, Customizable: true},
		{Action: Delete, Scope: ScopeWindow, Customizable: true, DefaultKeys: "Backspace"},
		{Action: MoveUp, Scope: ScopeWindow, Customizable: true, DefaultKeys: "ArrowUp"},
		{Action: MoveDown, Scope: ScopeWindow, Customizable: true, DefaultKeys: "ArrowDown"},
		{Action: PreviousCollection, Scope: ScopeWindow, Customizable: true, DefaultKeys: "ArrowLeft"},
		{Action: NextCollection, Scope: ScopeWindow, Customizable: true, DefaultKeys: "ArrowRight"},
		{Action: JumpFirst, Scope: ScopeWindow, Customizable: false, DefaultKeys: "Home"},
		{Action: JumpLast, Scope: ScopeWindow, Customizable: false, DefaultKeys: "End"},
		{Action: PageUp, Scope: ScopeWindow, Customizable: false, DefaultKeys: "PageUp"},
		{Action: PageDown, Scope: ScopeWindow, Customizable: false, DefaultKeys: "PageDown"},
		{Action: Search, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("F")},
		{Action: PinWindow, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("P")},
		{Action: NewGroup, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("N")},
		{Action: ShortcutHelp, Scope: ScopeWindow, Customizable: true, DefaultKeys: Primary("K")},
		{Action: Close, Scope: ScopeWindow, Customizable: false, DefaultKeys: "Esc"},
	}
}

// DefinitionFor returns the definition for action.
func DefinitionFor(action Action) (Definition, bool) {
	for _, definition := range Definitions() {
		if definition.Action == action {
			return definition, true
		}
	}
	return Definition{}, false
}

// DefaultKeys returns the default key value for action.
func DefaultKeys(action Action) string {
	definition, _ := DefinitionFor(action)
	return definition.DefaultKeys
}

// ReservedKeys expands a stored value into every key combination reserved by
// that binding. Default paste, delete, numbered paste and first/last item
// navigation keep a second built-in key as a familiar alias. MoveUp/MoveDown
// always reserve the fixed Shift+ArrowUp/Down range-selection gestures, even
// when their navigation keys are customized.
func ReservedKeys(action Action, keys string) []string {
	return ReservedKeysFor(action, keys, PrimaryModifier())
}

// ReservedKeysFor is ReservedKeys with an explicit primary modifier for the
// keyboard platform being matched, which can differ from the host runtime in
// shared desktop tests that simulate another OS.
func ReservedKeysFor(action Action, keys, primary string) []string {
	keys = strings.TrimSpace(keys)
	if keys == "" {
		return nil
	}
	if primary == "" {
		primary = PrimaryModifier()
	}
	if action == PasteNth && strings.HasSuffix(keys, "1..0") {
		reserved := make([]string, 0, 10)
		for _, digit := range "1234567890" {
			reserved = append(reserved, primary+"+"+string(digit))
		}
		return reserved
	}
	reserved := []string{keys}
	if action == Paste && Same(keys, DefaultKeys(Paste)) {
		reserved = append(reserved, primary+"+V")
	}
	if action == Delete && Same(keys, DefaultKeys(Delete)) {
		reserved = append(reserved, "Delete")
	}
	if action == JumpFirst && Same(keys, DefaultKeys(JumpFirst)) {
		reserved = append(reserved, primary+"+ArrowUp")
	}
	if action == JumpLast && Same(keys, DefaultKeys(JumpLast)) {
		reserved = append(reserved, primary+"+ArrowDown")
	}
	switch action {
	case MoveUp:
		reserved = append(reserved, "Shift+ArrowUp")
	case MoveDown:
		reserved = append(reserved, "Shift+ArrowDown")
	}
	return reserved
}

// IsRangeSelectionKey reports whether value is one of the fixed panel range
// selection gestures that cannot be assigned to a window shortcut.
func IsRangeSelectionKey(value string) bool {
	return Same(value, "Shift+ArrowUp") || Same(value, "Shift+ArrowDown")
}

var (
	ErrMissingKey      = errors.New("shortcut key is empty")
	ErrUnsupportedKey  = errors.New("unsupported shortcut key")
	ErrUnsupportedMod  = errors.New("unsupported shortcut modifier")
	ErrMissingModifier = errors.New("shortcut requires a modifier")
	ErrConflict        = errors.New("shortcut is already in use")
	ErrNotCustomizable = errors.New("shortcut cannot be customized")
)

// ValueError identifies the offending key or modifier for localized messages.
type ValueError struct {
	Key  string
	Err  error
	Kind error
}

func (e *ValueError) Error() string {
	if e.Key != "" {
		return fmt.Sprintf("%v: %q", e.Err, e.Key)
	}
	return e.Err.Error()
}

func (e *ValueError) Unwrap() error { return e.Err }

// Is lets errors.Is inspect either the general category or the concrete kind.
func (e *ValueError) Is(target error) bool {
	return target == e.Err || target == e.Kind
}

func valueError(key string, err, kind error) error {
	return &ValueError{Key: key, Err: err, Kind: kind}
}

// LocalizeError converts validation errors into user-facing localized text.
func LocalizeError(err error) error {
	if err == nil {
		return nil
	}
	var valueErr *ValueError
	if errors.As(err, &valueErr) {
		switch {
		case errors.Is(err, ErrUnsupportedKey):
			return fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedKey), valueErr.Key)
		case errors.Is(err, ErrUnsupportedMod):
			return fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedMod), valueErr.Key)
		}
	}
	switch {
	case errors.Is(err, ErrMissingKey):
		return errors.New(i18n.T(i18n.ShortcutMissingKey))
	case errors.Is(err, ErrUnsupportedKey):
		return fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedKey), "")
	case errors.Is(err, ErrUnsupportedMod):
		return fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedMod), "")
	case errors.Is(err, ErrMissingModifier):
		return errors.New(i18n.T(i18n.ShortcutMissingModifier))
	case errors.Is(err, ErrConflict):
		return errors.New(i18n.T(i18n.ShortcutInUse))
	case errors.Is(err, ErrNotCustomizable):
		return errors.New(i18n.T(i18n.ShortcutFixed))
	}
	return err
}

// IsWindowStandaloneKey reports whether key can be bound without a modifier
// inside the clipboard panel. Single letters stay available there so Vim-style
// or WASD navigation can be configured, while the search field keeps text
// input priority whenever it is focused.
func IsWindowStandaloneKey(key string) bool {
	key = strings.ToLower(key)
	if len(key) == 1 && key[0] >= 'a' && key[0] <= 'z' {
		return true
	}
	switch key {
	case "space", "tab", "enter", "backspace", "delete", "esc", "escape",
		"home", "end", "pageup", "pagedown", "arrowup", "arrowdown", "arrowleft", "arrowright":
		return true
	}
	return false
}

// Validate checks value against the key rules for scope.
func Validate(value string, scope Scope) error {
	_, err := Canonical(value, scope)
	return err
}

// Canonical validates value and returns its canonical stored form.
func Canonical(value string, scope Scope) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", valueError("", ErrMissingKey, ErrMissingKey)
	}
	parts := strings.Split(trimmed, "+")
	rawKey := strings.TrimSpace(parts[len(parts)-1])
	if rawKey == "" {
		return "", valueError("", ErrMissingKey, ErrMissingKey)
	}
	key := strings.ToLower(rawKey)
	if !IsSupportedKey(key) {
		return "", valueError(rawKey, ErrUnsupportedKey, ErrUnsupportedKey)
	}
	if len(parts) == 1 {
		if IsStandaloneKey(key) || (scope == ScopeWindow && IsWindowStandaloneKey(key)) {
			return storageKey(key), nil
		}
		return "", valueError(rawKey, ErrMissingModifier, ErrMissingModifier)
	}
	var command, control, alt, shift bool
	for _, part := range parts[:len(parts)-1] {
		modifier := strings.ToLower(strings.TrimSpace(part))
		if !IsModifier(modifier) {
			return "", valueError(strings.TrimSpace(part), ErrUnsupportedMod, ErrUnsupportedMod)
		}
		switch modifier {
		case "command":
			command = true
		case "control":
			control = true
		case "alt":
			alt = true
		case "shift":
			shift = true
		}
	}
	modifiers := make([]string, 0, 5)
	if command {
		modifiers = append(modifiers, "Command")
	}
	if control {
		modifiers = append(modifiers, "Control")
	}
	if alt {
		modifiers = append(modifiers, "Alt")
	}
	if shift {
		modifiers = append(modifiers, "Shift")
	}
	modifiers = append(modifiers, storageKey(key))
	return strings.Join(modifiers, "+"), nil
}
