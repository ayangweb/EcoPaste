package presentation

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// SettingsShortcut is one shortcut row rendered by the settings window.
type SettingsShortcut struct {
	Path         string
	Action       string
	Window       bool
	Customizable bool
	Enabled      bool
	Keys         string
}

// BuildSettingsShortcuts flattens the persisted shortcuts into settings rows.
func BuildSettingsShortcuts(shortcuts settings.Shortcuts) []SettingsShortcut {
	definitions := shortcut.Definitions()
	rows := make([]SettingsShortcut, 0, len(definitions))
	for _, definition := range definitions {
		binding := shortcuts.Binding(definition.Action)
		rows = append(rows, SettingsShortcut{
			Path:         settings.ShortcutPath(definition.Scope, definition.Action, false),
			Action:       string(definition.Action),
			Window:       definition.Scope == shortcut.ScopeWindow,
			Customizable: definition.Customizable,
			Enabled:      binding.Enabled,
			Keys:         binding.Keys,
		})
	}
	return rows
}

// SettingsShortcutByPath finds one shortcut row by its settings path.
func SettingsShortcutByPath(items []SettingsShortcut, path string) (SettingsShortcut, bool) {
	for _, item := range items {
		if item.Path == path {
			return item, true
		}
	}
	return SettingsShortcut{}, false
}

// ShortcutInUse reports whether value collides with another binding in the
// same scope, including fixed navigation actions and reserved default aliases.
func ShortcutInUse(items []SettingsShortcut, path, value string) bool {
	normalized := shortcut.NSGoKey(value)
	if normalized == "" {
		return false
	}
	window := strings.HasPrefix(path, "shortcuts.window.")
	for _, item := range items {
		if item.Path == path || item.Keys == "" || item.Window != window {
			continue
		}
		for _, key := range shortcut.ReservedKeys(shortcut.Action(item.Action), item.Keys) {
			if shortcut.NSGoKey(key) == normalized {
				return true
			}
		}
	}
	return false
}

// PanelShortcuts is the clipboard panel's effective shortcut configuration.
// Explicit fields keep the struct comparable for reactive signal equality.
type PanelShortcuts struct {
	PasteEnabled              bool
	Paste                     string
	PasteNthEnabled           bool
	PreviewEnabled            bool
	CopyEnabled               bool
	Copy                      string
	CopyPlainEnabled          bool
	CopyPlain                 string
	EditEnabled               bool
	Edit                      string
	OpenEnabled               bool
	Open                      string
	FavoriteEnabled           bool
	Favorite                  string
	PinEnabled                bool
	Pin                       string
	NoteEnabled               bool
	Note                      string
	MoveToGroupEnabled        bool
	MoveToGroup               string
	DeleteEnabled             bool
	Delete                    string
	MoveUpEnabled             bool
	MoveUp                    string
	MoveDownEnabled           bool
	MoveDown                  string
	PreviousCollectionEnabled bool
	PreviousCollection        string
	NextCollectionEnabled     bool
	NextCollection            string
	JumpFirstEnabled          bool
	JumpLastEnabled           bool
	PageUpEnabled             bool
	PageDownEnabled           bool
	SearchEnabled             bool
	Search                    string
	PinWindowEnabled          bool
	PinWindow                 string
	NewGroupEnabled           bool
	NewGroup                  string
	ShortcutHelpEnabled       bool
	ShortcutHelp              string
	CloseEnabled              bool
}

// IsZero reports whether the value is unset and consumers should fall back to
// defaults.
func (p PanelShortcuts) IsZero() bool {
	return p == PanelShortcuts{}
}

// DefaultPanelShortcuts returns the built-in panel shortcut configuration.
func DefaultPanelShortcuts() PanelShortcuts {
	return PanelShortcutsFromSettings(settings.Default().Shortcuts)
}

// PanelShortcutsFromSettings converts persisted settings to panel state.
func PanelShortcutsFromSettings(s settings.Shortcuts) PanelShortcuts {
	paste := s.Binding(shortcut.Paste)
	pasteNth := s.Binding(shortcut.PasteNth)
	preview := s.Binding(shortcut.Preview)
	copyBinding := s.Binding(shortcut.Copy)
	copyPlain := s.Binding(shortcut.CopyPlain)
	edit := s.Binding(shortcut.Edit)
	open := s.Binding(shortcut.Open)
	favorite := s.Binding(shortcut.Favorite)
	pin := s.Binding(shortcut.Pin)
	note := s.Binding(shortcut.Note)
	moveToGroup := s.Binding(shortcut.MoveToGroup)
	deleteBinding := s.Binding(shortcut.Delete)
	moveUp := s.Binding(shortcut.MoveUp)
	moveDown := s.Binding(shortcut.MoveDown)
	previousCollection := s.Binding(shortcut.PreviousCollection)
	nextCollection := s.Binding(shortcut.NextCollection)
	jumpFirst := s.Binding(shortcut.JumpFirst)
	jumpLast := s.Binding(shortcut.JumpLast)
	pageUp := s.Binding(shortcut.PageUp)
	pageDown := s.Binding(shortcut.PageDown)
	search := s.Binding(shortcut.Search)
	pinWindow := s.Binding(shortcut.PinWindow)
	newGroup := s.Binding(shortcut.NewGroup)
	shortcutHelp := s.Binding(shortcut.ShortcutHelp)
	closeBinding := s.Binding(shortcut.Close)
	return PanelShortcuts{
		PasteEnabled:              paste.Enabled,
		Paste:                     paste.Keys,
		PasteNthEnabled:           pasteNth.Enabled,
		PreviewEnabled:            preview.Enabled,
		CopyEnabled:               copyBinding.Enabled,
		Copy:                      copyBinding.Keys,
		CopyPlainEnabled:          copyPlain.Enabled,
		CopyPlain:                 copyPlain.Keys,
		EditEnabled:               edit.Enabled,
		Edit:                      edit.Keys,
		OpenEnabled:               open.Enabled,
		Open:                      open.Keys,
		FavoriteEnabled:           favorite.Enabled,
		Favorite:                  favorite.Keys,
		PinEnabled:                pin.Enabled,
		Pin:                       pin.Keys,
		NoteEnabled:               note.Enabled,
		Note:                      note.Keys,
		MoveToGroupEnabled:        moveToGroup.Enabled,
		MoveToGroup:               moveToGroup.Keys,
		DeleteEnabled:             deleteBinding.Enabled,
		Delete:                    deleteBinding.Keys,
		MoveUpEnabled:             moveUp.Enabled,
		MoveUp:                    moveUp.Keys,
		MoveDownEnabled:           moveDown.Enabled,
		MoveDown:                  moveDown.Keys,
		PreviousCollectionEnabled: previousCollection.Enabled,
		PreviousCollection:        previousCollection.Keys,
		NextCollectionEnabled:     nextCollection.Enabled,
		NextCollection:            nextCollection.Keys,
		JumpFirstEnabled:          jumpFirst.Enabled,
		JumpLastEnabled:           jumpLast.Enabled,
		PageUpEnabled:             pageUp.Enabled,
		PageDownEnabled:           pageDown.Enabled,
		SearchEnabled:             search.Enabled,
		Search:                    search.Keys,
		PinWindowEnabled:          pinWindow.Enabled,
		PinWindow:                 pinWindow.Keys,
		NewGroupEnabled:           newGroup.Enabled,
		NewGroup:                  newGroup.Keys,
		ShortcutHelpEnabled:       shortcutHelp.Enabled,
		ShortcutHelp:              shortcutHelp.Keys,
		CloseEnabled:              closeBinding.Enabled,
	}
}
