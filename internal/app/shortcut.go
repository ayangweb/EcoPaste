package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// normalizeShortcut validates one recorded shortcut and returns it in the
// stored form. An empty value disables the binding.
func normalizeShortcut(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	parts := strings.Split(trimmed, "+")
	key := parts[len(parts)-1]
	if key == "" {
		return "", errors.New(i18n.T(i18n.ShortcutMissingKey))
	}
	primary := strings.ToLower(key)
	if len(parts) == 1 {
		if shortcut.IsSupportedKey(primary) && shortcut.IsStandaloneKey(primary) {
			return trimmed, nil
		}
		return "", errors.New(i18n.T(i18n.ShortcutMissingModifier))
	}
	if !shortcut.IsSupportedKey(primary) {
		return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedKey), key)
	}
	hasPrimaryModifier := false
	for _, modifier := range parts[:len(parts)-1] {
		name := strings.ToLower(strings.TrimSpace(modifier))
		if !shortcut.IsModifier(name) {
			return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedMod), modifier)
		}
		if name != "shift" {
			hasPrimaryModifier = true
		}
	}
	if !hasPrimaryModifier && !shortcut.IsStandaloneKey(primary) {
		return "", errors.New(i18n.T(i18n.ShortcutNeedsPrimaryMod))
	}
	return trimmed, nil
}

// applyShortcut persists one global shortcut and asks the app to rebind.
func (m *settingsModel) applyShortcut(path string, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	text, _ := value.(string)
	combo, err := normalizeShortcut(text)
	if err != nil {
		return err
	}
	key := "openClipboard"
	if path == "shortcuts.openPreference" {
		key = "openPreference"
	}
	snapshot := m.store.Snapshot().Shortcuts
	other := snapshot.OpenPreference
	previous := snapshot.OpenClipboard
	if key == "openPreference" {
		other = snapshot.OpenClipboard
		previous = snapshot.OpenPreference
	}
	if combo != "" && shortcut.Same(combo, other) {
		return errors.New(i18n.T(i18n.ShortcutInUse))
	}
	if _, err := m.store.Update(map[string]any{
		"shortcuts": map[string]any{key: combo},
	}); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if m.onShortcutsChanged != nil {
		if err := m.onShortcutsChanged(key); err != nil {
			latest := m.store.Snapshot().Shortcuts
			current := latest.OpenClipboard
			if key == "openPreference" {
				current = latest.OpenPreference
			}
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if current != combo {
				return err
			}
			restore := map[string]any{"shortcuts": map[string]any{key: previous}}
			if _, rollbackErr := m.store.Update(restore); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			if rollbackErr := m.onShortcutsChanged(key); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
			}
			return err
		}
	}
	return nil
}
