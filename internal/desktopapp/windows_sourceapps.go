//go:build windows

package desktopapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// windowsSourceApps merges persisted source-app permissions with running
// desktop applications and applies changes to the live capture policy.
type windowsSourceApps struct {
	mu       sync.Mutex
	db       *database.DB
	policy   *sourceapp.Policy
	appIcons *storage.AppIconStore
	icons    *windowsAppIconCache
	running  func() []windows.AppInfo
	self     string
}

func newWindowsSourceApps(
	db *database.DB,
	policy *sourceapp.Policy,
	appIcons *storage.AppIconStore,
	icons *windowsAppIconCache,
) *windowsSourceApps {
	self, _ := os.Executable()
	if self != "" {
		self = filepath.Clean(self)
	}
	return &windowsSourceApps{
		db: db, policy: policy, appIcons: appIcons, icons: icons,
		running: windows.RunningApps, self: self,
	}
}

func (s *windowsSourceApps) Excluded(id string) bool {
	if id == "" {
		return true
	}
	return s.self != "" && strings.EqualFold(filepath.Clean(id), s.self)
}

func (s *windowsSourceApps) List(ctx context.Context) ([]presentation.SettingsApp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	known, err := s.db.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]database.App, len(known))
	for _, app := range known {
		byID[app.ID] = app
	}
	entries := make(map[string]presentation.SettingsApp)
	for _, permission := range s.policy.Permissions() {
		if s.Excluded(permission.AppID) {
			continue
		}
		entry := presentation.SettingsApp{
			ID:   permission.AppID,
			Name: windowsAppName(permission.AppID),
			Mode: permission.Mode,
		}
		if app, ok := byID[permission.AppID]; ok {
			if app.Name != "" {
				entry.Name = app.Name
			}
			entry.IconPath = s.iconPath(permission.AppID, app.IconFile)
		} else {
			entry.IconPath = s.iconPath(permission.AppID, nil)
		}
		entries[entry.ID] = entry
	}
	if s.running != nil {
		for _, running := range s.running() {
			if s.Excluded(running.ID) {
				continue
			}
			entry, exists := entries[running.ID]
			if !exists {
				entry = presentation.SettingsApp{
					ID:   running.ID,
					Name: running.Name,
					Mode: sourceapp.ModeAllowed,
				}
				if app, ok := byID[running.ID]; ok {
					if app.Name != "" {
						entry.Name = app.Name
					}
					entry.IconPath = s.iconPath(running.ID, app.IconFile)
				}
			}
			if entry.Name == "" {
				entry.Name = windowsAppName(running.ID)
			}
			if entry.IconPath == "" {
				entry.IconPath = s.iconPath(running.ID, nil)
			}
			entries[entry.ID] = entry
		}
	}
	out := make([]presentation.SettingsApp, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry)
	}
	type keyedApp struct {
		app     presentation.SettingsApp
		nameKey string
		idKey   string
	}
	keyed := make([]keyedApp, len(out))
	for i, app := range out {
		keyed[i] = keyedApp{app: app, nameKey: strings.ToLower(app.Name), idKey: strings.ToLower(app.ID)}
	}
	sort.SliceStable(keyed, func(i, j int) bool {
		if keyed[i].nameKey == keyed[j].nameKey {
			return keyed[i].idKey < keyed[j].idKey
		}
		return keyed[i].nameKey < keyed[j].nameKey
	})
	for i := range keyed {
		out[i] = keyed[i].app
	}
	return out, nil
}

func (s *windowsSourceApps) iconPath(id string, stored *string) string {
	if stored != nil && *stored != "" && s.appIcons != nil {
		if path := s.appIcons.ExistingPath(*stored); path != "" {
			return path
		}
	}
	if s.icons == nil || s.appIcons == nil || !filepath.IsAbs(id) {
		return ""
	}
	file := s.icons.File(id)
	if file == nil {
		return ""
	}
	return s.appIcons.ExistingPath(*file)
}

func (s *windowsSourceApps) SetMode(ctx context.Context, id, name string, mode sourceapp.Mode) error {
	if !sourceapp.IsMode(mode) || s.Excluded(id) {
		return i18n.Error(i18n.ErrorInvalidSourceApp)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.policy.PermissionFor(id); !exists && mode == sourceapp.ModeAllowed {
		return nil
	}
	if name == "" {
		name = windowsAppName(id)
	}
	var icon *string
	if s.icons != nil && filepath.IsAbs(id) {
		icon = s.icons.File(id)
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

func windowsAppName(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if name == "" || name == "." {
		return path
	}
	return name
}
