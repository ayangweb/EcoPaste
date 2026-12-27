package app

import (
	"context"
	"fmt"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// applyShortcut persists one global or window shortcut edit. Global edits ask
// the app to rebind hotkeys and roll back if registration fails; window edits
// refresh the panel, which reads and rebinds the stored shortcuts.
func (m *settingsModel) applyShortcut(path string, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	snapshot := m.store.Snapshot()
	change, err := settings.BuildShortcutChange(snapshot, path, value)
	if err != nil {
		return shortcut.LocalizeError(err)
	}
	if change.Target.Scope == shortcut.ScopeGlobal && !change.Target.Enabled && m.itemShortcuts != nil {
		candidate := change.Next.Binding(change.Target.Action).Keys
		if candidate != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			items, err := m.itemShortcuts(ctx)
			cancel()
			if err != nil {
				return err
			}
			if itemshortcut.ConflictsAnyItem(items, candidate) {
				return shortcut.LocalizeError(shortcut.ErrConflict)
			}
		}
	}
	if _, err := m.store.Update(change.Patch); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if change.Target.Scope == shortcut.ScopeGlobal {
		if m.onShortcutsChanged == nil {
			return nil
		}
		action := string(change.Target.Action)
		if err := m.onShortcutsChanged(action); err != nil {
			latest := m.store.Snapshot().Shortcuts
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if latest.Binding(change.Target.Action) != change.Next.Binding(change.Target.Action) {
				return err
			}
			restored := snapshot.Shortcuts.Binding(change.Target.Action)
			restore := map[string]any{"shortcuts": map[string]any{
				action: map[string]any{"enabled": restored.Enabled, "keys": restored.Keys},
			}}
			if _, rollbackErr := m.store.Update(restore); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			if rollbackErr := m.onShortcutsChanged(action); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
			}
			return err
		}
		return nil
	}
	m.notifyChanged()
	return nil
}
