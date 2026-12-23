package app

import (
	"errors"
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// normalizeShortcut validates one recorded shortcut and returns it in the
// stored form. An empty value disables the binding.
func normalizeShortcut(value string) (string, error) {
	return shortcut.NormalizeBinding(value)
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
	if combo != "" && appShortcutUses(snapshot.App, combo) {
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

// applyAppShortcut persists one in-app shortcut change. Customizable actions
// receive the recorded combo ("" clears it); fixed actions receive an enabled
// flag. The panel picks the result up through the history reload signal.
func (m *settingsModel) applyAppShortcut(path string, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	id, ok := shortcut.AppActionIDFromPath(path)
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
	}
	snapshot := m.store.Snapshot().Shortcuts
	override, keep, err := shortcut.NextAppOverride(snapshot.App,
		[]string{snapshot.OpenClipboard, snapshot.OpenPreference}, id, value, true)
	if err != nil {
		return err
	}
	entry := map[string]any{"binding": override.Binding, "disabled": override.Disabled}
	if !keep {
		entry = map[string]any{"binding": "", "disabled": false}
	}
	if _, err := m.store.Update(map[string]any{
		"shortcuts": map[string]any{"app": map[string]any{id: entry}},
	}); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	m.notifyChanged()
	return nil
}

// appShortcutTaken reports whether combo collides with another enabled
// in-app action or with a global shortcut.
func appShortcutTaken(snapshot settings.Shortcuts, next map[string]shortcut.AppOverride, combo string) bool {
	if shortcut.Equal(combo, snapshot.OpenClipboard) || shortcut.Equal(combo, snapshot.OpenPreference) {
		return true
	}
	_, conflict := shortcut.AppBindingConflict(next, true)
	return conflict
}

// appShortcutUses reports whether any enabled in-app action already uses
// combo; a global shortcut must not shadow it.
func appShortcutUses(overrides map[string]shortcut.AppOverride, combo string) bool {
	for id, binding := range shortcut.AppBindings(overrides, true) {
		if shortcut.ActionMatches(id, binding, combo) {
			return true
		}
	}
	return false
}
