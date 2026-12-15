package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// A running application without stored rules has an empty Origin. An explicit
// user choice can also allow everything, but keeps its row after the app quits.
type sourceApp struct {
	ID       string
	Name     string
	IconFile *string
	Mode     sourceapp.Mode
	Origin   sourceapp.Origin
}

// appRegistry merges stored source-app permissions with the applications that
// are running now, and owns icon extraction for apps added from disk.
type appRegistry struct {
	// Keep each database change and its policy update in the same order.
	permissionMu sync.Mutex
	changed      chan struct{}
	db           *database.DB
	icons        *appIconCache
	iconStore    *storage.AppIconStore
	permissions  *sourceapp.Policy
	excluded     map[string]struct{}
	running      func() []sourceapp.AppInfo
	resolve      func(string) (sourceapp.AppInfo, error)
	pathForID    func(string) string
	iconFromPath func(string) []byte
}

func newAppRegistry(db *database.DB, store *storage.AppIconStore, icons *appIconCache,
	permissions *sourceapp.Policy, selfID string) *appRegistry {
	excluded := map[string]struct{}{
		storage.DevelopmentBundleID: {},
		storage.ReleaseBundleID:     {},
	}
	if selfID != "" {
		excluded[selfID] = struct{}{}
	}
	return &appRegistry{
		db: db, icons: icons, iconStore: store, permissions: permissions, excluded: excluded,
		changed: make(chan struct{}, 1),
		running: macos.RunningApps, resolve: macos.ResolveApp,
		pathForID: macos.AppPathForBundleID, iconFromPath: macos.AppIconForPath,
	}
}

func (r *appRegistry) signalChanged() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// List returns only applications that have a stored permission or are running
// now. Applications that merely appear in history stay out of the list, so an
// app that quits without a retained permission disappears on the next load.
func (r *appRegistry) List(ctx context.Context) ([]sourceApp, error) {
	known, err := r.db.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]database.App, len(known))
	for i := range known {
		byID[known[i].ID] = known[i]
	}
	entries := make(map[string]sourceApp)
	for _, permission := range r.permissions.Permissions() {
		if r.isExcluded(permission.AppID) {
			continue
		}
		entry := sourceApp{
			ID: permission.AppID, Name: permission.AppID,
			Mode: permission.Mode, Origin: permission.Origin,
		}
		if app, ok := byID[permission.AppID]; ok {
			entry.Name = app.Name
			entry.IconFile = app.IconFile
		}
		r.fillEntryMetadata(&entry)
		entries[entry.ID] = entry
	}
	for _, running := range r.running() {
		if running.BundleID == "" || r.isExcluded(running.BundleID) {
			continue
		}
		entry, exists := entries[running.BundleID]
		if !exists {
			entry = sourceApp{
				ID: running.BundleID, Name: running.Name, Mode: sourceapp.ModeAllowed,
			}
			if entry.Name == "" {
				entry.Name = running.BundleID
			}
			if app, ok := byID[running.BundleID]; ok {
				entry.Name = app.Name
				entry.IconFile = app.IconFile
			}
		}
		if entry.IconFile == nil {
			if running.Path != "" {
				entry.IconFile = r.icons.FileAtPath(running.BundleID, running.Path)
			} else {
				entry.IconFile = r.icons.File(running.BundleID)
			}
		}
		entries[entry.ID] = entry
	}
	out := make([]sourceApp, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		left := strings.ToLower(out[i].Name)
		right := strings.ToLower(out[j].Name)
		if left == right {
			return out[i].ID < out[j].ID
		}
		return left < right
	})
	return out, nil
}

// fillEntryMetadata resolves an application's icon and localized name when it
// is configured but has never been copied from.
func (r *appRegistry) fillEntryMetadata(entry *sourceApp) {
	if entry.IconFile != nil && entry.Name != entry.ID {
		return
	}
	path := ""
	if r.pathForID != nil {
		path = r.pathForID(entry.ID)
	}
	if entry.IconFile == nil {
		if path != "" {
			entry.IconFile = r.icons.FileAtPath(entry.ID, path)
		} else {
			entry.IconFile = r.icons.File(entry.ID)
		}
	}
	if entry.Name == entry.ID && path != "" && r.resolve != nil {
		if meta, err := r.resolve(path); err == nil && meta.Name != "" {
			entry.Name = meta.Name
		}
	}
}

func (r *appRegistry) isExcluded(id string) bool {
	_, excluded := r.excluded[id]
	return id == "" || excluded
}

// SetPermission stores a user-selected mode and keeps the record. Selecting
// "allowed" never deletes an existing row: the origin changes to user so a
// deliberate allowance stays distinguishable from a seeded default.
func (r *appRegistry) SetPermission(ctx context.Context, id, name string, mode sourceapp.Mode) error {
	if !sourceapp.IsMode(mode) || r.isExcluded(id) {
		return i18n.Error(i18n.ErrorInvalidSourceApp)
	}
	r.permissionMu.Lock()
	defer r.permissionMu.Unlock()
	if _, exists := r.permissions.PermissionFor(id); !exists && mode == sourceapp.ModeAllowed {
		return nil
	}
	if err := r.Ensure(ctx, id, name); err != nil {
		return err
	}
	if err := r.db.SaveSourceAppPermission(ctx, id, mode, sourceapp.OriginUser); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	r.permissions.Apply(sourceapp.Permission{AppID: id, Mode: mode, Origin: sourceapp.OriginUser})
	return nil
}

// ResetPermissions restores the seeded defaults and drops every user choice.
// Metadata that only existed for a removed permission is cleaned up when no
// history row references it.
func (r *appRegistry) ResetPermissions(ctx context.Context) error {
	r.permissionMu.Lock()
	defer r.permissionMu.Unlock()
	defaults := sourceapp.Defaults()
	removed, err := r.db.ResetSourceAppPermissions(ctx, defaults)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	r.permissions.Replace(defaults)
	if len(removed) > 0 {
		if _, err := r.DeleteUnreferenced(ctx, removed); err != nil {
			return err
		}
	}
	return nil
}

// ReloadPermissions refreshes the policy after an out-of-band database change,
// such as merging a backup.
func (r *appRegistry) ReloadPermissions(ctx context.Context) error {
	r.permissionMu.Lock()
	defer r.permissionMu.Unlock()
	permissions, err := r.db.ListSourceAppPermissions(ctx)
	if err != nil {
		return err
	}
	r.permissions.Replace(permissions)
	return nil
}

// Ensure stores an application discovered from the running list without
// requiring its bundle path, so a configured rule keeps a row after it quits.
func (r *appRegistry) Ensure(ctx context.Context, id, name string) error {
	if id == "" {
		return nil
	}
	if name == "" {
		name = id
	}
	icon := r.icons.File(id)
	if icon == nil && r.pathForID != nil {
		if path := r.pathForID(id); path != "" {
			icon = r.icons.FileAtPath(id, path)
		}
	}
	if err := r.db.EnsureApp(ctx, id, name, icon); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	return nil
}

// Add registers an app bundle and returns the stored row. Re-adding the
// same bundle refreshes its name and icon without duplicating the id.
func (r *appRegistry) Add(ctx context.Context, path string) (database.App, error) {
	meta, err := r.resolve(path)
	if err != nil {
		return database.App{}, err
	}
	iconFile := r.storeIcon(path)
	if err := r.db.EnsureApp(ctx, meta.BundleID, meta.Name, iconFile); err != nil {
		return database.App{}, fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	app, err := r.db.FindApp(ctx, meta.BundleID)
	if err != nil {
		return database.App{}, fmt.Errorf(i18n.T(i18n.ErrorReadApp), err)
	}
	return *app, nil
}

func (r *appRegistry) storeIcon(path string) *string {
	if r.iconFromPath == nil || r.iconStore == nil {
		return nil
	}
	return storeIconPNG(r.iconStore, r.iconFromPath(path), storage.AppIconMaxEdge)
}

// DeleteUnreferenced removes ignored apps that no history row uses and
// cleans up icons that became unused.
func (r *appRegistry) DeleteUnreferenced(ctx context.Context, ids []string) ([]string, error) {
	deleted, err := r.db.DeleteUnreferencedApps(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range deleted {
		r.icons.Forget(id)
	}
	if len(deleted) > 0 {
		if err := r.pruneIcons(ctx); err != nil {
			return deleted, err
		}
	}
	return deleted, nil
}

func (r *appRegistry) pruneIcons(ctx context.Context) error {
	if r.iconStore == nil {
		return nil
	}
	referenced, err := r.db.AppIconFiles(ctx)
	if err != nil {
		return err
	}
	_, _, err = r.iconStore.RemoveUnreferenced(ctx, referenced)
	return err
}
