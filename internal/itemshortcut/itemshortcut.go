// Package itemshortcut applies the rules for per-item global shortcuts: key
// validation, conflict checks against application shortcuts and other items,
// and a transactional update that rolls back when the platform rejects the
// registration.
package itemshortcut

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// Registrar rebinds platform global shortcuts after the stored binding
// changes. changedID identifies the item whose binding result matters; it is
// empty when every binding should be reconciled.
type Registrar func(ctx context.Context, changedID string) error

// BindingID returns the stable hotkey binding identifier for an item.
func BindingID(id string) string { return "item:" + id }

// Conflicts reports whether candidate collides with an application global
// shortcut or another item's shortcut.
func Conflicts(shortcuts settings.Shortcuts, items []database.ItemShortcut, id, candidate string) bool {
	normalized := shortcut.NSGoKey(candidate)
	if normalized == "" {
		return false
	}
	if WindowsWinVConflict(shortcuts, candidate) {
		return true
	}
	for _, definition := range shortcut.Definitions() {
		if definition.Scope != shortcut.ScopeGlobal {
			continue
		}
		keys := strings.TrimSpace(shortcuts.Binding(definition.Action).Keys)
		if keys == "" {
			continue
		}
		for _, reserved := range shortcut.ReservedKeys(definition.Action, keys) {
			if shortcut.NSGoKey(reserved) == normalized {
				return true
			}
		}
	}
	for _, item := range items {
		if item.ID == id || item.Shortcut == "" {
			continue
		}
		if shortcut.Same(item.Shortcut, candidate) {
			return true
		}
	}
	return false
}

// ConflictsAnyItem reports whether candidate collides with an item shortcut,
// used when an application shortcut is edited in settings.
func ConflictsAnyItem(items []database.ItemShortcut, candidate string) bool {
	return Conflicts(settings.Shortcuts{}, items, "", candidate)
}

// WindowsWinVConflict reports whether candidate is the Win+V combination
// intercepted by the Windows clipboard history hook while enabled.
func WindowsWinVConflict(shortcuts settings.Shortcuts, candidate string) bool {
	if runtime.GOOS != "windows" || !shortcuts.WinV {
		return false
	}
	return shortcut.Same(candidate, "Command+V")
}

// ReconcileConflicts clears item shortcuts that collide with the supplied
// application shortcuts, such as after a backup restore combined two data
// sets. It returns the IDs whose shortcuts were cleared.
func ReconcileConflicts(ctx context.Context, db *database.DB, shortcuts settings.Shortcuts) ([]string, error) {
	if db == nil {
		return nil, nil
	}
	items, err := db.ItemShortcuts(ctx)
	if err != nil {
		return nil, err
	}
	var cleared []string
	for _, candidate := range items {
		if !Conflicts(shortcuts, items, candidate.ID, candidate.Shortcut) {
			continue
		}
		if err := db.SetItemShortcut(ctx, candidate.ID, ""); err != nil {
			return cleared, err
		}
		cleared = append(cleared, candidate.ID)
	}
	return cleared, nil
}

// Set validates value, stores it on item id and rebinds the platform. When
// registration fails the previous shortcut is restored before returning the
// registration error. An empty value clears the binding.
func Set(ctx context.Context, db *database.DB, store *settings.Store, register Registrar, id, value string) (string, error) {
	if db == nil {
		return "", i18n.Error(i18n.ClipboardServiceDown)
	}
	canonical := ""
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		next, err := shortcut.Canonical(trimmed, shortcut.ScopeGlobal)
		if err != nil {
			return "", shortcut.LocalizeError(err)
		}
		canonical = next
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", i18n.Error(i18n.HistoryItemMissing)
	}
	previous := item.Shortcut
	if canonical != "" {
		shortcuts := settings.Default().Shortcuts
		if store != nil {
			shortcuts = store.Snapshot().Shortcuts
		}
		items, err := db.ItemShortcuts(ctx)
		if err != nil {
			return "", err
		}
		if Conflicts(shortcuts, items, id, canonical) {
			return "", shortcut.LocalizeError(shortcut.ErrConflict)
		}
	}
	if canonical == previous {
		return canonical, nil
	}
	if err := db.SetItemShortcut(ctx, id, canonical); err != nil {
		if database.IsItemShortcutUniqueViolation(err) {
			return "", i18n.Error(i18n.ShortcutInUse)
		}
		return "", err
	}
	if register == nil {
		return canonical, nil
	}
	if err := register(ctx, id); err != nil {
		if rollbackErr := db.SetItemShortcut(ctx, id, previous); rollbackErr != nil {
			return "", fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
		}
		if restoreErr := register(ctx, id); restoreErr != nil {
			return "", fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, restoreErr)
		}
		return "", err
	}
	return canonical, nil
}
