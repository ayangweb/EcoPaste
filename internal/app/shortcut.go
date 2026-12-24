package app

import (
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// normalizeShortcut validates one recorded shortcut and returns it in the
// stored form. An empty value resets the action to its default.
func normalizeShortcut(value string) (string, error) {
	return shortcut.NormalizeBinding(value)
}

// applyGlobalShortcut persists one global shortcut change and asks the app to
// rebind. Binding edits, the enable switch and reset share the same rollback
// path so the stored value and the registered hotkeys never drift apart.
func (m *settingsModel) applyGlobalShortcut(id string, op shortcut.Operation, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	action, ok := shortcut.ActionByID(id)
	if !ok || action.Scope != shortcut.ScopeGlobal {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), shortcut.ActionPath(id))
	}
	snapshot := m.store.Snapshot().Shortcuts
	previousStored := snapshot.GlobalStored(id)
	previousOff := snapshot.GlobalDisabled[id]
	stored, off, err := shortcut.NextGlobal(action, previousStored, previousOff, op, value,
		snapshot.OtherActiveGlobals(id), snapshot.App, true)
	if err != nil {
		return err
	}
	patch := map[string]any{
		"shortcuts": map[string]any{
			id:               stored,
			"globalDisabled": map[string]any{id: off},
		},
	}
	if _, err := m.store.Update(patch); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if m.onShortcutsChanged != nil {
		if err := m.onShortcutsChanged(id); err != nil {
			latest := m.store.Snapshot().Shortcuts
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if latest.GlobalStored(id) != stored || latest.GlobalDisabled[id] != off {
				return err
			}
			restore := map[string]any{
				"shortcuts": map[string]any{
					id:               previousStored,
					"globalDisabled": map[string]any{id: previousOff},
				},
			}
			if _, rollbackErr := m.store.Update(restore); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			if rollbackErr := m.onShortcutsChanged(id); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
			}
			return err
		}
	}
	return nil
}

// applyAppShortcut persists one in-app shortcut change. Binding edits, the
// enable switch and reset all resolve through shortcut.NextOverride. The
// panel picks the result up through the history reload signal.
func (m *settingsModel) applyAppShortcut(id string, op shortcut.Operation, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	action, ok := shortcut.ActionByID(id)
	if !ok || action.Scope != shortcut.ScopeApp {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), shortcut.ActionPath(id))
	}
	snapshot := m.store.Snapshot().Shortcuts
	override, keep, err := shortcut.NextOverride(snapshot.App, snapshot.ActiveGlobals(), id, op, value, true)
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
