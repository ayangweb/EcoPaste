package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

// ManifestFileName is the manifest file expected at the root of every plugin
// package directory.
const ManifestFileName = "plugin.json"

var (
	pluginIDPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)
	commandIDPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	configKeyPattern  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)
	capabilityPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// LocalizedText is a manifest string that may be written either as a plain
// string (stored under "default") or as a map of locale to text.
type LocalizedText struct {
	values map[string]string
}

// UnmarshalJSON accepts a string or an object of string values.
func (t *LocalizedText) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		t.values = nil
		return nil
	}
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return err
		}
		t.values = map[string]string{"default": text}
		return nil
	}
	var values map[string]string
	if err := json.Unmarshal(trimmed, &values); err != nil {
		return fmt.Errorf("localized text must be a string or an object of strings: %w", err)
	}
	// Normalize keys so lookups can ignore case and separator style.
	normalized := make(map[string]string, len(values))
	for key, value := range values {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("localized text has an empty locale key")
		}
		normalized[normalizeLocale(key)] = value
	}
	t.values = normalized
	return nil
}

// Resolve picks the best translation for locale. The fallback order is exact
// locale, primary language, "default", "en-us", "en", then the first entry in
// sorted key order so output stays deterministic.
func (t LocalizedText) Resolve(locale string) string {
	if len(t.values) == 0 {
		return ""
	}
	if text := t.lookup(locale); text != "" {
		return text
	}
	normalized := normalizeLocale(locale)
	if i := strings.IndexByte(normalized, '-'); i > 0 {
		if text := t.lookup(normalized[:i]); text != "" {
			return text
		}
	}
	for _, fallback := range []string{"default", "en-us", "en", "zh-cn", "zh"} {
		if text := t.lookup(fallback); text != "" {
			return text
		}
	}
	keys := make([]string, 0, len(t.values))
	for key := range t.values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return t.values[keys[0]]
}

func (t LocalizedText) lookup(locale string) string {
	if locale == "" {
		return ""
	}
	return t.values[normalizeLocale(locale)]
}

// IsZero reports whether the text has no translations.
func (t LocalizedText) IsZero() bool {
	return len(t.values) == 0
}

func normalizeLocale(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	locale = strings.ReplaceAll(locale, "_", "-")
	return locale
}

// EntryPath is the plugin executable path. It is either a single path applied
// to every platform or a map keyed by "GOOS/GOARCH", "GOOS" and "default".
type EntryPath struct {
	Default string
	Paths   map[string]string
}

// UnmarshalJSON accepts a string or a platform map.
func (e *EntryPath) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return err
		}
		e.Default = value
		return nil
	}
	var paths map[string]string
	if err := json.Unmarshal(trimmed, &paths); err != nil {
		return fmt.Errorf("entry must be a string or an object of platform paths: %w", err)
	}
	e.Paths = paths
	return nil
}

// Resolve returns the executable path for goos/goarch, checking an exact
// "GOOS/GOARCH" entry, then a "GOOS" entry, then "default" or a plain string.
func (e EntryPath) Resolve(goos, goarch string) (string, bool) {
	if len(e.Paths) > 0 {
		for _, key := range []string{goos + "/" + goarch, goos, "default"} {
			if value, ok := e.Paths[key]; ok && value != "" {
				return value, true
			}
		}
	}
	if e.Default != "" {
		return e.Default, true
	}
	return "", false
}

func (e EntryPath) validate() error {
	check := func(label, value string) error {
		if err := validateRelativePath(value); err != nil {
			return fmt.Errorf("entry %s: %w", label, err)
		}
		return nil
	}
	if e.Default != "" {
		if err := check("default", e.Default); err != nil {
			return err
		}
	}
	if len(e.Paths) == 0 && e.Default == "" {
		return fmt.Errorf("entry is required")
	}
	keys := make([]string, 0, len(e.Paths))
	for key := range e.Paths {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := check(key, e.Paths[key]); err != nil {
			return err
		}
	}
	return nil
}

func validateRelativePath(value string) error {
	if value == "" {
		return fmt.Errorf("path is empty")
	}
	if strings.ContainsRune(value, '\\') || strings.ContainsRune(value, ':') {
		return fmt.Errorf("path %q must use forward slashes and stay relative", value)
	}
	if strings.HasPrefix(value, "/") {
		return fmt.Errorf("path %q must be relative", value)
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != value {
		return fmt.Errorf("path %q escapes the plugin directory or is not clean", value)
	}
	return nil
}

// ConfigOption is one selectable value of a select field.
type ConfigOption struct {
	Value string        `json:"value"`
	Label LocalizedText `json:"label"`
}

// ConfigField describes one plugin configuration or command input field.
type ConfigField struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Title       LocalizedText   `json:"title"`
	Description LocalizedText   `json:"description,omitempty"`
	Placeholder LocalizedText   `json:"placeholder,omitempty"`
	Default     json.RawMessage `json:"default,omitempty"`
	Required    bool            `json:"required,omitempty"`
	Options     []ConfigOption  `json:"options,omitempty"`
	Min         *float64        `json:"min,omitempty"`
	Max         *float64        `json:"max,omitempty"`
}

func (f ConfigField) validate(label string) error {
	if !configKeyPattern.MatchString(f.Key) {
		return fmt.Errorf("%s: invalid key %q", label, f.Key)
	}
	switch f.Type {
	case pluginapi.ConfigTypeString, pluginapi.ConfigTypePassword, pluginapi.ConfigTypeText,
		pluginapi.ConfigTypeBoolean, pluginapi.ConfigTypeNumber, pluginapi.ConfigTypeSelect:
	default:
		return fmt.Errorf("%s (%s): unsupported type %q", label, f.Key, f.Type)
	}
	if f.Title.IsZero() || strings.TrimSpace(f.Title.Resolve("")) == "" {
		return fmt.Errorf("%s (%s): title is required", label, f.Key)
	}
	if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
		return fmt.Errorf("%s (%s): min is greater than max", label, f.Key)
	}
	switch f.Type {
	case pluginapi.ConfigTypeSelect:
		if len(f.Options) == 0 {
			return fmt.Errorf("%s (%s): select field requires options", label, f.Key)
		}
		seen := map[string]bool{}
		for _, option := range f.Options {
			if option.Value == "" || seen[option.Value] {
				return fmt.Errorf("%s (%s): select option values must be unique and non-empty", label, f.Key)
			}
			seen[option.Value] = true
			if option.Label.IsZero() {
				return fmt.Errorf("%s (%s): select option %q requires a label", label, f.Key, option.Value)
			}
		}
	default:
		if len(f.Options) > 0 {
			return fmt.Errorf("%s (%s): options are only valid for select fields", label, f.Key)
		}
	}
	if hasRawValue(f.Default) {
		if _, err := normalizeFieldValue(f, f.Default); err != nil {
			return fmt.Errorf("%s (%s): invalid default: %w", label, f.Key, err)
		}
	}
	return nil
}

// Command is a user-invocable plugin action declared in the manifest.
type Command struct {
	ID          string        `json:"id"`
	Title       LocalizedText `json:"title"`
	Description LocalizedText `json:"description,omitempty"`
	Inputs      []ConfigField `json:"inputs,omitempty"`
}

// Manifest is the parsed plugin.json document.
type Manifest struct {
	ID             string            `json:"id"`
	Name           LocalizedText     `json:"name"`
	Description    LocalizedText     `json:"description,omitempty"`
	Version        string            `json:"version"`
	APIVersion     string            `json:"apiVersion"`
	MinHostVersion string            `json:"minHostVersion,omitempty"`
	Author         string            `json:"author,omitempty"`
	License        string            `json:"license,omitempty"`
	Homepage       string            `json:"homepage,omitempty"`
	Entry          EntryPath         `json:"entry"`
	Permissions    []string          `json:"permissions,omitempty"`
	Capabilities   []string          `json:"capabilities,omitempty"`
	Dependencies   map[string]string `json:"dependencies,omitempty"`
	Conflicts      map[string]string `json:"conflicts,omitempty"`
	Config         []ConfigField     `json:"config,omitempty"`
	Commands       []Command         `json:"commands,omitempty"`

	parsedVersion      Version
	parsedDependencies map[string]Constraint
	parsedConflicts    map[string]Constraint
	parsedMinHost      *Constraint
	commandIndex       map[string]Command
	configFieldIndex   map[string]ConfigField
}

// ParseManifest parses and validates a plugin.json document. Unknown fields
// are ignored so newer manifests can add optional metadata without breaking
// older hosts.
func ParseManifest(data []byte) (*Manifest, error) {
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if err := manifest.validate(); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func (m *Manifest) validate() error {
	if !pluginIDPattern.MatchString(m.ID) || strings.Contains(m.ID, "..") || strings.HasSuffix(m.ID, ".") {
		return fmt.Errorf("invalid plugin id %q", m.ID)
	}
	if m.Name.IsZero() || strings.TrimSpace(m.Name.Resolve("")) == "" {
		return fmt.Errorf("plugin name is required")
	}
	version, err := ParseVersion(m.Version)
	if err != nil {
		return fmt.Errorf("invalid version: %w", err)
	}
	m.parsedVersion = version
	if m.APIVersion == "" {
		return fmt.Errorf("apiVersion is required")
	}
	if !pluginapi.CompatibleProtocol(m.APIVersion, pluginapi.ProtocolVersion) {
		return fmt.Errorf("requires plugin API %s, host supports %s", m.APIVersion, pluginapi.ProtocolVersion)
	}
	if m.MinHostVersion != "" {
		constraint, err := ParseConstraint(m.MinHostVersion)
		if err != nil {
			return fmt.Errorf("invalid minHostVersion: %w", err)
		}
		m.parsedMinHost = &constraint
	}
	if err := m.Entry.validate(); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, permission := range pluginapi.KnownPermissions() {
		known[permission] = true
	}
	seenPermissions := map[string]bool{}
	for _, permission := range m.Permissions {
		if !known[permission] {
			return fmt.Errorf("unknown permission %q", permission)
		}
		if seenPermissions[permission] {
			return fmt.Errorf("duplicate permission %q", permission)
		}
		seenPermissions[permission] = true
	}
	seenCapabilities := map[string]bool{}
	for _, capability := range m.Capabilities {
		if !capabilityPattern.MatchString(capability) {
			return fmt.Errorf("invalid capability %q", capability)
		}
		if seenCapabilities[capability] {
			return fmt.Errorf("duplicate capability %q", capability)
		}
		seenCapabilities[capability] = true
	}
	m.parsedDependencies = map[string]Constraint{}
	for dep, expr := range m.Dependencies {
		if !validPluginID(dep) {
			return fmt.Errorf("invalid dependency id %q", dep)
		}
		if dep == m.ID {
			return fmt.Errorf("plugin cannot depend on itself")
		}
		constraint, err := ParseConstraint(expr)
		if err != nil {
			return fmt.Errorf("dependency %s: %w", dep, err)
		}
		m.parsedDependencies[dep] = constraint
	}
	m.parsedConflicts = map[string]Constraint{}
	for other, expr := range m.Conflicts {
		if !validPluginID(other) {
			return fmt.Errorf("invalid conflict id %q", other)
		}
		if other == m.ID {
			return fmt.Errorf("plugin cannot conflict with itself")
		}
		constraint, err := ParseConstraint(expr)
		if err != nil {
			return fmt.Errorf("conflict %s: %w", other, err)
		}
		m.parsedConflicts[other] = constraint
	}
	m.configFieldIndex = map[string]ConfigField{}
	for _, field := range m.Config {
		if err := field.validate("config"); err != nil {
			return err
		}
		if _, dup := m.configFieldIndex[field.Key]; dup {
			return fmt.Errorf("duplicate config key %q", field.Key)
		}
		m.configFieldIndex[field.Key] = field
	}
	m.commandIndex = map[string]Command{}
	for _, command := range m.Commands {
		if !commandIDPattern.MatchString(command.ID) {
			return fmt.Errorf("invalid command id %q", command.ID)
		}
		if command.Title.IsZero() || strings.TrimSpace(command.Title.Resolve("")) == "" {
			return fmt.Errorf("command %s: title is required", command.ID)
		}
		if _, dup := m.commandIndex[command.ID]; dup {
			return fmt.Errorf("duplicate command id %q", command.ID)
		}
		seenInputs := map[string]bool{}
		for _, input := range command.Inputs {
			if err := input.validate("command " + command.ID); err != nil {
				return err
			}
			if seenInputs[input.Key] {
				return fmt.Errorf("command %s: duplicate input %q", command.ID, input.Key)
			}
			seenInputs[input.Key] = true
		}
		m.commandIndex[command.ID] = command
	}
	return nil
}

func validPluginID(id string) bool {
	return pluginIDPattern.MatchString(id) && !strings.Contains(id, "..") && !strings.HasSuffix(id, ".")
}

// HasPermission reports whether the manifest declares permission.
func (m *Manifest) HasPermission(permission string) bool {
	for _, item := range m.Permissions {
		if item == permission {
			return true
		}
	}
	return false
}

// HasCapability reports whether the manifest declares capability.
func (m *Manifest) HasCapability(capability string) bool {
	for _, item := range m.Capabilities {
		if item == capability {
			return true
		}
	}
	return false
}

// Command looks up a declared command.
func (m *Manifest) Command(id string) (Command, bool) {
	command, ok := m.commandIndex[id]
	return command, ok
}

// VersionValue returns the parsed version.
func (m *Manifest) VersionValue() Version { return m.parsedVersion }

// MinHost returns the parsed minimum host version constraint, if any.
func (m *Manifest) MinHost() *Constraint { return m.parsedMinHost }
