package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func (m *Manager) discoverLocked() {
	for _, root := range m.opts.Roots {
		items, err := os.ReadDir(root.Dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				m.logf("plugins: read root %s: %v", root.Dir, err)
			}
			continue
		}
		for _, item := range items {
			// Skip hidden directories such as .staging-* and .backup-* leftovers.
			if strings.HasPrefix(item.Name(), ".") {
				continue
			}
			dir := filepath.Join(root.Dir, item.Name())
			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				continue
			}
			manifestPath := filepath.Join(dir, ManifestFileName)
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					m.logf("plugins: read manifest %s: %v", manifestPath, err)
				}
				continue
			}
			manifest, parseErr := ParseManifest(data)
			if parseErr != nil {
				key := m.uniqueInvalidKeyLocked(item.Name())
				m.entries[key] = &entry{
					id:          key,
					manifestErr: parseErr,
					dir:         dir,
					source:      root.Source,
					state:       StateInvalid,
					stateErr:    parseErr.Error(),
					granted:     map[string]bool{},
					kv:          map[string]json.RawMessage{},
				}
				m.logf("plugins: %s: %v", manifestPath, parseErr)
				continue
			}
			if existing, ok := m.entries[manifest.ID]; ok {
				m.logf("plugins: skipping %s: duplicate plugin id %q already provided by %s", dir, manifest.ID, existing.dir)
				continue
			}
			e := &entry{
				id:       manifest.ID,
				manifest: manifest,
				dir:      dir,
				source:   root.Source,
				granted:  map[string]bool{},
				kv:       map[string]json.RawMessage{},
			}
			m.entries[manifest.ID] = e
			if err := m.finishEntryLocked(e); err != nil {
				e.valid = false
				e.manifestErr = err
				e.state = StateInvalid
				e.stateErr = err.Error()
				m.logf("plugins: %s: %v", dir, err)
				continue
			}
			e.valid = true
		}
	}
}

func (m *Manager) uniqueInvalidKeyLocked(base string) string {
	key := base
	for i := 2; ; i++ {
		if _, exists := m.entries[key]; !exists {
			return key
		}
		key = fmt.Sprintf("%s#%d", base, i)
	}
}

// finishEntryLocked resolves the executable, config, persisted state and
// key-value store for a valid manifest.
func (m *Manager) finishEntryLocked(e *entry) error {
	manifest := e.manifest
	rel, ok := manifest.Entry.Resolve(m.opts.OS, m.opts.Arch)
	if !ok {
		return fmt.Errorf("no executable declared for %s/%s", m.opts.OS, m.opts.Arch)
	}
	entryPath := filepath.Join(e.dir, filepath.FromSlash(rel))
	stat, err := os.Stat(entryPath)
	if err != nil {
		return fmt.Errorf("executable %q: %w", rel, err)
	}
	if stat.IsDir() {
		return fmt.Errorf("executable %q is a directory", rel)
	}
	e.entryPath = entryPath

	rawConfig, err := m.store.loadConfig(manifest.ID)
	if err != nil {
		m.logf("plugins: %s: %v", manifest.ID, err)
		rawConfig = map[string]any{}
	}
	cleaned, warnings := sanitizeStoredConfig(manifest.Config, rawConfig)
	for _, warning := range warnings {
		m.logf("plugins: %s: %s", manifest.ID, warning)
	}
	values, err := resolveConfig(manifest.Config, cleaned)
	if err != nil {
		e.configErr = err
		e.configValues = map[string]any{}
	} else {
		e.configValues = values
	}
	e.storedConfig = cloneMap(cleaned)

	if persisted, ok := m.state.Plugins[manifest.ID]; ok {
		e.enabled = persisted.Enabled
		for _, permission := range persisted.GrantedPermissions {
			e.granted[permission] = true
		}
	}
	if kv, err := m.store.loadStorage(manifest.ID); err != nil {
		m.logf("plugins: %s: %v", manifest.ID, err)
	} else {
		e.kv = kv
	}
	if e.enabled {
		e.state = StateStarting
	} else {
		e.state = StateDisabled
	}
	return nil
}

func sanitizeStoredConfig(fields []ConfigField, stored map[string]any) (map[string]any, []string) {
	cleaned := map[string]any{}
	var warnings []string
	for _, field := range fields {
		value, ok := stored[field.Key]
		if !ok || value == nil {
			continue
		}
		normalized, err := normalizeAnyValue(field, value)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid saved config %q: %v", field.Key, err))
			continue
		}
		cleaned[field.Key] = normalized
	}
	return cleaned, warnings
}

func permissionsGranted(e *entry) bool {
	for _, permission := range e.manifest.Permissions {
		if !e.granted[permission] {
			return false
		}
	}
	return true
}

// restoreEnabledLocked validates persisted enabled plugins in dependency
// order and starts supervisors for those that can run.
func (m *Manager) restoreEnabledLocked() {
	ids := m.sortedIDsLocked()
	for changed := true; changed; {
		changed = false
		for _, id := range ids {
			e := m.entries[id]
			if !e.valid || !e.enabled || e.state == StateFailed {
				continue
			}
			if err := m.checkStartableLocked(e); err != nil {
				e.state = StateFailed
				e.stateErr = err.Error()
				changed = true
			}
		}
	}
	for _, id := range ids {
		e := m.entries[id]
		if e.valid && e.enabled && e.state != StateFailed {
			m.startSupervisorLocked(e)
		}
	}
}

func (m *Manager) sortedIDsLocked() []string {
	ids := make([]string, 0, len(m.entries))
	for id := range m.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (m *Manager) persistStateLocked() error {
	document := stateDocument{Version: stateFileVersion, Plugins: map[string]pluginStateEntry{}}
	for id, e := range m.entries {
		if !e.valid || (!e.enabled && len(e.granted) == 0) {
			continue
		}
		permissions := make([]string, 0, len(e.granted))
		for _, permission := range pluginapi.KnownPermissions() {
			if e.granted[permission] {
				permissions = append(permissions, permission)
			}
		}
		document.Plugins[id] = pluginStateEntry{Enabled: e.enabled, GrantedPermissions: permissions}
	}
	if err := m.store.saveState(document); err != nil {
		return err
	}
	m.state = document
	return nil
}
