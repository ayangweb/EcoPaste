//go:build linux

package desktopapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// linuxSourceApps merges persisted source-app permissions with the source
// applications recorded in clipboard history and applies changes to the live
// capture policy. Linux has no desktop-wide API to list running applications
// (GNOME Wayland exposes neither the foreground app nor a toplevel list), so
// history keeps an entry available after an app quits, and an app that has
// copied once can be configured from Settings on every session type.
type linuxSourceApps struct {
	mu       sync.Mutex
	db       *database.DB
	policy   *sourceapp.Policy
	appIcons *storage.AppIconStore
	icons    *linuxAppIconCache
	desktops *linuxDesktopIndex
	excluded map[string]struct{}
}

func newLinuxSourceApps(
	db *database.DB,
	policy *sourceapp.Policy,
	appIcons *storage.AppIconStore,
	icons *linuxAppIconCache,
	resolver *linuxIconResolver,
) *linuxSourceApps {
	apps := &linuxSourceApps{
		db: db, policy: policy, appIcons: appIcons, icons: icons,
		excluded: map[string]struct{}{},
	}
	if resolver != nil {
		apps.desktops = resolver.desktops
	}
	add := func(id string) {
		id = strings.ToLower(strings.TrimSpace(id))
		if id != "" {
			apps.excluded[id] = struct{}{}
		}
	}
	add(core.App().ID)
	add(core.App().Name)
	add("ecopaste")
	add("com.ayangweb.eco-paste")
	add("com.ayangweb.eco-paste.dev")
	if executable, err := os.Executable(); err == nil {
		add(strings.TrimSuffix(filepath.Base(executable), filepath.Ext(executable)))
	}
	return apps
}

func (s *linuxSourceApps) Excluded(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return true
	}
	_, excluded := s.excluded[id]
	return excluded
}

func (s *linuxSourceApps) List(ctx context.Context) ([]presentation.SettingsApp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	known, err := s.db.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*database.App, len(known))
	for i := range known {
		byID[known[i].ID] = &known[i]
	}
	entries := make(map[string]presentation.SettingsApp)
	for _, permission := range s.policy.Permissions() {
		if s.Excluded(permission.AppID) {
			continue
		}
		entries[permission.AppID] = s.entry(permission.AppID, byID[permission.AppID], permission.Mode)
	}
	for i := range known {
		id := known[i].ID
		if s.Excluded(id) {
			continue
		}
		if _, exists := entries[id]; exists {
			continue
		}
		entries[id] = s.entry(id, byID[id], sourceapp.ModeAllowed)
	}
	type keyedApp struct {
		app     presentation.SettingsApp
		nameKey string
		idKey   string
	}
	keyed := make([]keyedApp, 0, len(entries))
	for _, entry := range entries {
		keyed = append(keyed, keyedApp{app: entry, nameKey: strings.ToLower(entry.Name), idKey: strings.ToLower(entry.ID)})
	}
	slices.SortFunc(keyed, func(a, b keyedApp) int {
		if order := strings.Compare(a.nameKey, b.nameKey); order != 0 {
			return order
		}
		return strings.Compare(a.idKey, b.idKey)
	})
	out := make([]presentation.SettingsApp, len(keyed))
	for i := range keyed {
		out[i] = keyed[i].app
	}
	return out, nil
}

func (s *linuxSourceApps) entry(id string, app *database.App, mode sourceapp.Mode) presentation.SettingsApp {
	entry := presentation.SettingsApp{ID: id, Mode: mode}
	var stored *string
	if app != nil {
		entry.Name = app.Name
		stored = app.IconFile
	}
	entry.Name = s.appName(id, entry.Name)
	entry.IconPath = s.iconPath(id, entry.Name, stored)
	return entry
}

// appName prefers the desktop entry's display name because capture records
// the raw WM_CLASS or application id (for example "Org.xfce.mousepad"), then
// the name recorded with the app, then the id.
func (s *linuxSourceApps) appName(id, fallback string) string {
	if s.desktops != nil {
		if entry, ok := s.desktops.find(id, id, 0); ok {
			if name := strings.TrimSpace(entry.name); name != "" {
				return name
			}
		}
	}
	name := strings.TrimSpace(fallback)
	if name == "" {
		name = id
	}
	return name
}

func (s *linuxSourceApps) iconPath(id, name string, stored *string) string {
	if stored != nil && *stored != "" && s.appIcons != nil {
		if path := s.appIcons.ExistingPath(*stored); path != "" {
			return path
		}
	}
	if s.icons == nil || s.appIcons == nil {
		return ""
	}
	file := s.icons.File(id, name, 0)
	if file == nil {
		return ""
	}
	return s.appIcons.Path(*file)
}

func (s *linuxSourceApps) SetMode(ctx context.Context, id, name string, mode sourceapp.Mode) error {
	if !sourceapp.IsMode(mode) || s.Excluded(id) {
		return i18n.Error(i18n.ErrorInvalidSourceApp)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.policy.PermissionFor(id); !exists && mode == sourceapp.ModeAllowed {
		return nil
	}
	name = s.appName(id, name)
	var icon *string
	if s.icons != nil {
		icon = s.icons.File(id, name, 0)
	}
	if err := s.db.EnsureApp(ctx, id, name, icon); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	if err := s.db.SaveSourceAppPermission(ctx, id, mode, sourceapp.OriginUser); err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorSaveApp), err)
	}
	s.policy.Apply(sourceapp.Permission{AppID: id, Mode: mode, Origin: sourceapp.OriginUser})
	return nil
}
