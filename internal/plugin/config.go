package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

const (
	maxStringValueBytes = 4 << 10
	maxTextValueBytes   = 64 << 10
	configFileVersion   = 1
	stateFileVersion    = 1
)

func hasRawValue(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

// normalizeFieldValue converts a raw JSON value into the Go type for field and
// checks its type and constraints. Returned values are string, bool or float64.
func normalizeFieldValue(field ConfigField, raw json.RawMessage) (any, error) {
	if !hasRawValue(raw) {
		return nil, errors.New("value is required")
	}
	switch field.Type {
	case pluginapi.ConfigTypeString, pluginapi.ConfigTypePassword, pluginapi.ConfigTypeText:
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, errors.New("must be a string")
		}
		limit := maxStringValueBytes
		if field.Type == pluginapi.ConfigTypeText {
			limit = maxTextValueBytes
		}
		if len(value) > limit {
			return nil, fmt.Errorf("value exceeds %d bytes", limit)
		}
		return value, nil
	case pluginapi.ConfigTypeBoolean:
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, errors.New("must be a boolean")
		}
		return value, nil
	case pluginapi.ConfigTypeNumber:
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, errors.New("must be a number")
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, errors.New("must be a finite number")
		}
		if field.Min != nil && value < *field.Min {
			return nil, fmt.Errorf("must be >= %v", *field.Min)
		}
		if field.Max != nil && value > *field.Max {
			return nil, fmt.Errorf("must be <= %v", *field.Max)
		}
		return value, nil
	case pluginapi.ConfigTypeSelect:
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, errors.New("must be a string")
		}
		for _, option := range field.Options {
			if option.Value == value {
				return value, nil
			}
		}
		return nil, fmt.Errorf("must be one of the declared options")
	default:
		return nil, fmt.Errorf("unsupported field type %q", field.Type)
	}
}

func normalizeAnyValue(field ConfigField, value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode value: %w", err)
	}
	return normalizeFieldValue(field, raw)
}

func defaultFieldValue(field ConfigField) (any, bool, error) {
	if !hasRawValue(field.Default) {
		return nil, false, nil
	}
	value, err := normalizeFieldValue(field, field.Default)
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

// zeroFieldValue is the value used when an optional field has no default.
func zeroFieldValue(field ConfigField) any {
	switch field.Type {
	case pluginapi.ConfigTypeBoolean:
		return false
	case pluginapi.ConfigTypeNumber:
		if field.Min != nil {
			return *field.Min
		}
		if field.Max != nil && *field.Max < 0 {
			return *field.Max
		}
		return float64(0)
	case pluginapi.ConfigTypeSelect:
		return field.Options[0].Value
	default:
		return ""
	}
}

func isBlankString(value any) bool {
	text, ok := value.(string)
	return ok && strings.TrimSpace(text) == ""
}

// resolveConfig builds the complete configuration for fields from stored
// values: defaults fill absent keys, unknown keys are ignored, required text
// fields must be non-empty. The returned map always contains every field key.
func resolveConfig(fields []ConfigField, stored map[string]any) (map[string]any, error) {
	resolved := make(map[string]any, len(fields))
	for _, field := range fields {
		if storedValue, ok := stored[field.Key]; ok && storedValue != nil {
			value, err := normalizeAnyValue(field, storedValue)
			if err != nil {
				return nil, fmt.Errorf("config %q: %w", field.Key, err)
			}
			if field.Required && isBlankString(value) {
				return nil, fmt.Errorf("config %q is required", field.Key)
			}
			resolved[field.Key] = value
			continue
		}
		if value, ok, err := defaultFieldValue(field); err != nil {
			return nil, fmt.Errorf("config %q: invalid default: %w", field.Key, err)
		} else if ok {
			if field.Required && isBlankString(value) {
				return nil, fmt.Errorf("config %q is required", field.Key)
			}
			resolved[field.Key] = value
			continue
		}
		if field.Required {
			return nil, fmt.Errorf("config %q is required", field.Key)
		}
		resolved[field.Key] = zeroFieldValue(field)
	}
	return resolved, nil
}

// applyConfigPatch validates a partial update and returns the new complete
// configuration. Unknown keys are rejected.
func applyConfigPatch(fields []ConfigField, current, patch map[string]any) (map[string]any, error) {
	fieldIndex := make(map[string]ConfigField, len(fields))
	for _, field := range fields {
		fieldIndex[field.Key] = field
	}
	merged := make(map[string]any, len(current)+len(patch))
	for key, value := range current {
		merged[key] = value
	}
	keys := make([]string, 0, len(patch))
	for key := range patch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field, ok := fieldIndex[key]
		if !ok {
			return nil, fmt.Errorf("unknown config key %q", key)
		}
		value, err := normalizeAnyValue(field, patch[key])
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", key, err)
		}
		merged[key] = value
	}
	return resolveConfig(fields, merged)
}

// resolveCommandInput validates and normalizes command inputs against the
// declared fields. Unknown keys are rejected and defaults fill absent keys.
func resolveCommandInput(fields []ConfigField, input map[string]any) (map[string]any, error) {
	fieldIndex := make(map[string]ConfigField, len(fields))
	for _, field := range fields {
		fieldIndex[field.Key] = field
	}
	for key := range input {
		if _, ok := fieldIndex[key]; !ok {
			return nil, fmt.Errorf("unknown input %q", key)
		}
	}
	return resolveConfig(fields, input)
}

// configDocument is the persisted configuration file for one plugin.
type configDocument struct {
	Version   int            `json:"version"`
	PluginID  string         `json:"pluginId"`
	Values    map[string]any `json:"values"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// pluginStateEntry persists enablement and granted permissions for one plugin.
type pluginStateEntry struct {
	Enabled            bool     `json:"enabled"`
	GrantedPermissions []string `json:"grantedPermissions,omitempty"`
}

// stateDocument persists plugin enablement and permission grants.
type stateDocument struct {
	Version int                         `json:"version"`
	Plugins map[string]pluginStateEntry `json:"plugins"`
}

// configStore handles atomic persistence of plugin config and state.
type configStore struct {
	configDir string
	stateDir  string
}

func newConfigStore(configDir, stateDir string) *configStore {
	return &configStore{configDir: configDir, stateDir: stateDir}
}

func (s *configStore) ensureConfigDir() error {
	if s.configDir == "" {
		return nil
	}
	return os.MkdirAll(s.configDir, 0o700)
}

func (s *configStore) configPath(id string) string {
	return filepath.Join(s.configDir, id+".json")
}

func (s *configStore) statePath() string {
	return filepath.Join(s.configDir, "state.json")
}

// loadConfig reads stored values for a plugin. A missing or unreadable file
// yields an empty map and a non-nil error only for malformed data.
func (s *configStore) loadConfig(id string) (map[string]any, error) {
	if s.configDir == "" {
		return map[string]any{}, nil
	}
	data, err := os.ReadFile(s.configPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{}, nil
		}
		return map[string]any{}, fmt.Errorf("read config: %w", err)
	}
	var document configDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return map[string]any{}, fmt.Errorf("decode config: %w", err)
	}
	if document.PluginID != "" && document.PluginID != id {
		return map[string]any{}, fmt.Errorf("config file belongs to plugin %q", document.PluginID)
	}
	if document.Values == nil {
		document.Values = map[string]any{}
	}
	return document.Values, nil
}

func (s *configStore) saveConfig(id string, values map[string]any) error {
	if s.configDir == "" {
		return nil
	}
	if err := s.ensureConfigDir(); err != nil {
		return err
	}
	document := configDocument{
		Version:   configFileVersion,
		PluginID:  id,
		Values:    values,
		UpdatedAt: time.Now().UTC(),
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.WriteFile(s.configPath(id), data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func (s *configStore) loadState() (stateDocument, error) {
	document := stateDocument{Version: stateFileVersion, Plugins: map[string]pluginStateEntry{}}
	if s.configDir == "" {
		return document, nil
	}
	data, err := os.ReadFile(s.statePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return document, nil
		}
		return document, fmt.Errorf("read plugin state: %w", err)
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return stateDocument{Version: stateFileVersion, Plugins: map[string]pluginStateEntry{}}, fmt.Errorf("decode plugin state: %w", err)
	}
	if document.Plugins == nil {
		document.Plugins = map[string]pluginStateEntry{}
	}
	return document, nil
}

func (s *configStore) saveState(document stateDocument) error {
	if s.configDir == "" {
		return nil
	}
	if err := s.ensureConfigDir(); err != nil {
		return err
	}
	document.Version = stateFileVersion
	if document.Plugins == nil {
		document.Plugins = map[string]pluginStateEntry{}
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("encode plugin state: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.WriteFile(s.statePath(), data, 0o600); err != nil {
		return fmt.Errorf("write plugin state: %w", err)
	}
	return nil
}

func (s *configStore) removeConfig(id string) error {
	if s.configDir == "" {
		return nil
	}
	if err := os.Remove(s.configPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove config: %w", err)
	}
	return nil
}

func (s *configStore) removeData(id string) error {
	if s.stateDir == "" {
		return nil
	}
	if err := os.RemoveAll(filepath.Join(s.stateDir, id)); err != nil {
		return fmt.Errorf("remove plugin data: %w", err)
	}
	return nil
}

// storagePath returns the host-managed key-value store file for a plugin.
func (s *configStore) storagePath(id string) string {
	return filepath.Join(s.stateDir, id, "storage.json")
}

func (s *configStore) loadStorage(id string) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	if s.stateDir == "" {
		return values, nil
	}
	data, err := os.ReadFile(s.storagePath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return values, nil
		}
		return values, fmt.Errorf("read plugin storage: %w", err)
	}
	if err := json.Unmarshal(data, &values); err != nil {
		return map[string]json.RawMessage{}, fmt.Errorf("decode plugin storage: %w", err)
	}
	if values == nil {
		values = map[string]json.RawMessage{}
	}
	return values, nil
}

func (s *configStore) saveStorage(id string, values map[string]json.RawMessage) error {
	if s.stateDir == "" {
		return nil
	}
	dir := filepath.Join(s.stateDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("encode plugin storage: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.WriteFile(s.storagePath(id), data, 0o600); err != nil {
		return fmt.Errorf("write plugin storage: %w", err)
	}
	return nil
}
