package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

// Runtime states reported in Info.State.
const (
	StateDisabled = "disabled"
	StateStarting = "starting"
	StateRunning  = "running"
	StateStopping = "stopping"
	StateBackoff  = "backoff"
	StateFailed   = "failed"
	StateInvalid  = "invalid"
)

// Plugin package sources shown in the UI.
const (
	SourceBundled = "bundled"
	SourceUser    = "user"
)

// Errors returned by Manager methods.
var (
	ErrClosed     = errors.New("plugin manager is closed")
	ErrNotFound   = errors.New("plugin not found")
	ErrNotRunning = errors.New("plugin is not running")
	ErrNoProvider = errors.New("no running plugin provides the requested capability")
)

// Root is a directory whose immediate subdirectories are plugin packages.
type Root struct {
	Dir    string
	Source string
}

// Host is implemented by EcoPaste to handle privileged plugin requests. Both
// methods may be called from plugin RPC goroutines and must be safe for
// concurrent use; Notify must not block.
type Host interface {
	WriteClipboard(ctx context.Context, pluginID string, params pluginapi.ClipboardWriteParams) (pluginapi.ClipboardWriteResult, error)
	Notify(pluginID string, notice pluginapi.NotifyParams)
}

// Options configures a Manager. Zero values select sensible defaults.
type Options struct {
	Roots             []Root
	ConfigDir         string // plugin.json config, state.json and permission grants
	StateDir          string // per-plugin private data directories
	LogDir            string // per-plugin stderr logs
	HostVersion       string
	Host              Host
	Locale            func() string
	Logf              func(format string, args ...any)
	OS                string
	Arch              string
	InitializeTimeout time.Duration
	ShutdownTimeout   time.Duration
	CallTimeout       time.Duration
	MaxRestarts       int
	RestartBackoff    time.Duration
	MaxRestartBackoff time.Duration
	StableUptime      time.Duration
	PingInterval      time.Duration
}

// OptionInfo is a selectable option of a plugin config field.
type OptionInfo struct {
	Value string
	Label string
}

// FieldInfo is a resolved config or command-input field for the host UI.
type FieldInfo struct {
	Key         string
	Type        string
	Title       string
	Description string
	Placeholder string
	Value       any
	Required    bool
	Options     []OptionInfo
	Min         *float64
	Max         *float64
}

// CommandInfo is a resolved user-invocable plugin command.
type CommandInfo struct {
	ID          string
	Title       string
	Description string
	Inputs      []FieldInfo
}

// Info is an immutable snapshot of one discovered plugin for the host UI.
type Info struct {
	ID           string
	Name         string
	Description  string
	Version      string
	APIVersion   string
	Author       string
	License      string
	Homepage     string
	Source       string
	State        string
	Enabled      bool
	Error        string
	Restarts     int
	Permissions  []string
	Capabilities []string
	Config       []FieldInfo
	Commands     []CommandInfo
}

type entry struct {
	id          string
	manifest    *Manifest
	manifestErr error
	valid       bool
	dir         string
	entryPath   string
	source      string

	storedConfig map[string]any
	configValues map[string]any
	configErr    error
	kv           map[string]json.RawMessage
	kvMu         sync.Mutex

	enabled  bool
	granted  map[string]bool
	state    string
	stateErr string
	restarts int

	runCancel context.CancelFunc
	runDone   chan struct{}
	inst      *instance
}

func (e *entry) invalidError() error {
	if e.manifestErr != nil {
		return fmt.Errorf("invalid plugin %s: %w", e.id, e.manifestErr)
	}
	return fmt.Errorf("invalid plugin %s", e.id)
}

// Manager discovers, starts, supervises and exposes plugins. All exported
// methods are safe for concurrent use.
type Manager struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc
	host   Host
	store  *configStore

	mu      sync.Mutex
	loaded  bool
	closed  bool
	entries map[string]*entry
	state   stateDocument

	changeCh chan struct{}
}

// NewManager creates a plugin manager. Call Load to discover and start
// plugins, and Close to shut them down.
func NewManager(opts Options) *Manager {
	if opts.OS == "" {
		opts.OS = runtime.GOOS
	}
	if opts.Arch == "" {
		opts.Arch = runtime.GOARCH
	}
	if opts.InitializeTimeout <= 0 {
		opts.InitializeTimeout = 10 * time.Second
	}
	if opts.ShutdownTimeout <= 0 {
		opts.ShutdownTimeout = 2 * time.Second
	}
	if opts.CallTimeout <= 0 {
		opts.CallTimeout = 30 * time.Second
	}
	if opts.MaxRestarts <= 0 {
		opts.MaxRestarts = 5
	}
	if opts.RestartBackoff <= 0 {
		opts.RestartBackoff = time.Second
	}
	if opts.MaxRestartBackoff <= 0 {
		opts.MaxRestartBackoff = 30 * time.Second
	}
	if opts.StableUptime <= 0 {
		opts.StableUptime = 60 * time.Second
	}
	roots := make([]Root, 0, len(opts.Roots))
	for _, root := range opts.Roots {
		if strings.TrimSpace(root.Dir) == "" {
			continue
		}
		if root.Source == "" {
			root.Source = "external"
		}
		if abs, err := filepath.Abs(root.Dir); err == nil {
			root.Dir = abs
		}
		roots = append(roots, root)
	}
	opts.Roots = roots
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		opts:     opts,
		ctx:      ctx,
		cancel:   cancel,
		host:     opts.Host,
		store:    newConfigStore(opts.ConfigDir, opts.StateDir),
		entries:  map[string]*entry{},
		state:    stateDocument{Version: stateFileVersion, Plugins: map[string]pluginStateEntry{}},
		changeCh: make(chan struct{}, 1),
	}
}

// Changes returns a coalesced signal channel that receives a value whenever a
// plugin state, error, config or enablement changes.
func (m *Manager) Changes() <-chan struct{} { return m.changeCh }

func (m *Manager) notifyChangeLocked() {
	select {
	case m.changeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) locale() string {
	if m.opts.Locale != nil {
		if locale := m.opts.Locale(); locale != "" {
			return locale
		}
	}
	return "en-US"
}

func (m *Manager) logf(format string, args ...any) {
	if m.opts.Logf != nil {
		m.opts.Logf(format, args...)
	}
}

func (m *Manager) initializeTimeout() time.Duration { return m.opts.InitializeTimeout }
func (m *Manager) shutdownTimeout() time.Duration   { return m.opts.ShutdownTimeout }
func (m *Manager) callTimeout() time.Duration       { return m.opts.CallTimeout }
func (m *Manager) maxRestarts() int                 { return m.opts.MaxRestarts }
func (m *Manager) restartBackoff() time.Duration    { return m.opts.RestartBackoff }
func (m *Manager) maxRestartBackoff() time.Duration { return m.opts.MaxRestartBackoff }
func (m *Manager) stableUptime() time.Duration      { return m.opts.StableUptime }
func (m *Manager) pingInterval() time.Duration      { return m.opts.PingInterval }

// Load discovers plugins, restores persisted state and starts plugins that
// were left enabled. Individual plugin failures are recorded in Info.State and
// Info.Error instead of failing Load.
func (m *Manager) Load(ctx context.Context) error {
	m.mu.Lock()
	if m.loaded {
		m.mu.Unlock()
		return errors.New("plugin manager already loaded")
	}
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	m.loaded = true
	state, err := m.store.loadState()
	if err != nil {
		m.logf("plugins: %v; starting with default state", err)
		state = stateDocument{Version: stateFileVersion, Plugins: map[string]pluginStateEntry{}}
	}
	m.state = state
	m.discoverLocked()
	m.restoreEnabledLocked()
	m.mu.Unlock()
	return nil
}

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

func (m *Manager) startSupervisorLocked(e *entry) {
	if m.closed || !e.valid || !e.enabled {
		return
	}
	if supervisorActiveLocked(e) {
		return
	}
	runCtx, cancel := context.WithCancel(m.ctx)
	runDone := make(chan struct{})
	e.runCancel = cancel
	e.runDone = runDone
	e.state = StateStarting
	e.stateErr = ""
	e.inst = nil
	go m.supervise(e, runCtx, runDone)
}

func supervisorActiveLocked(e *entry) bool {
	if e.runDone == nil {
		return false
	}
	select {
	case <-e.runDone:
		return false
	default:
		return true
	}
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

// SetEnabled enables or disables a plugin. Enabling a plugin also enables its
// required dependencies and records the manifest's current permissions as
// granted. Disabling a plugin that other enabled plugins depend on fails.
func (m *Manager) SetEnabled(ctx context.Context, id string, enabled bool) error {
	if enabled {
		return m.enable(ctx, id)
	}
	return m.disable(ctx, id)
}

type savedEntryState struct {
	enabled bool
	granted map[string]bool
}

func permissionSet(manifest *Manifest) map[string]bool {
	granted := make(map[string]bool, len(manifest.Permissions))
	for _, permission := range manifest.Permissions {
		granted[permission] = true
	}
	return granted
}

func (m *Manager) enable(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if !e.valid {
		return e.invalidError()
	}
	order, err := m.resolveEnableOrderLocked(e)
	if err != nil {
		return err
	}
	saved := make(map[*entry]savedEntryState, len(order))
	for _, candidate := range order {
		granted := make(map[string]bool, len(candidate.granted))
		for key, value := range candidate.granted {
			granted[key] = value
		}
		saved[candidate] = savedEntryState{enabled: candidate.enabled, granted: granted}
	}
	for _, candidate := range order {
		prev := saved[candidate]
		switch {
		case prev.enabled && permissionsGrantedWith(prev.granted, candidate.manifest):
			candidate.granted = prev.granted
		case prev.enabled && candidate != e:
			m.rollbackEnableLocked(saved)
			return fmt.Errorf("dependency %s needs approval for new permissions: enable it first", candidate.id)
		default:
			candidate.enabled = true
			candidate.granted = permissionSet(candidate.manifest)
		}
	}
	if err := m.persistStateLocked(); err != nil {
		m.rollbackEnableLocked(saved)
		return err
	}
	for _, candidate := range order {
		if !supervisorActiveLocked(candidate) {
			candidate.restarts = 0
			m.startSupervisorLocked(candidate)
		}
	}
	m.notifyChangeLocked()
	return nil
}

func permissionsGrantedWith(granted map[string]bool, manifest *Manifest) bool {
	for _, permission := range manifest.Permissions {
		if !granted[permission] {
			return false
		}
	}
	return true
}

func (m *Manager) rollbackEnableLocked(saved map[*entry]savedEntryState) {
	for e, prev := range saved {
		e.enabled = prev.enabled
		e.granted = prev.granted
	}
}

// resolveEnableOrderLocked returns the target plus required dependencies in
// dependency-first order and rejects cycles, version mismatches, conflicts and
// unusable manifests before anything is enabled.
func (m *Manager) resolveEnableOrderLocked(target *entry) ([]*entry, error) {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	marks := map[string]int{}
	var order []*entry
	var visit func(e *entry, path []string) error
	visit = func(e *entry, path []string) error {
		switch marks[e.id] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("dependency cycle detected: %s", strings.Join(append(path, e.id), " -> "))
		}
		marks[e.id] = visiting
		if err := m.validateCandidateLocked(e); err != nil {
			return err
		}
		depIDs := make([]string, 0, len(e.manifest.parsedDependencies))
		for depID := range e.manifest.parsedDependencies {
			depIDs = append(depIDs, depID)
		}
		sort.Strings(depIDs)
		for _, depID := range depIDs {
			constraint := e.manifest.parsedDependencies[depID]
			dep, ok := m.entries[depID]
			if !ok {
				return fmt.Errorf("plugin %s: missing dependency %q", e.id, depID)
			}
			if !dep.valid {
				return fmt.Errorf("plugin %s: dependency %q is invalid", e.id, depID)
			}
			if !constraint.Match(dep.manifest.parsedVersion) {
				return fmt.Errorf("plugin %s: requires %s %s, installed %s", e.id, depID, constraint.String(), dep.manifest.Version)
			}
			if err := visit(dep, append(path, e.id)); err != nil {
				return err
			}
		}
		marks[e.id] = done
		order = append(order, e)
		return nil
	}
	if err := visit(target, nil); err != nil {
		return nil, err
	}
	inOrder := map[string]*entry{}
	for _, candidate := range order {
		inOrder[candidate.id] = candidate
	}
	for _, candidate := range order {
		for otherID, constraint := range candidate.manifest.parsedConflicts {
			other, ok := m.entries[otherID]
			if !ok || !other.valid || other.manifest == nil {
				continue
			}
			if _, inSet := inOrder[otherID]; !inSet && !other.enabled {
				continue
			}
			if constraint.Match(other.manifest.parsedVersion) {
				return nil, fmt.Errorf("plugin %s conflicts with %s %s", candidate.id, otherID, other.manifest.Version)
			}
		}
	}
	// Conflicts declared by already-enabled plugins are symmetric: enabling a
	// plugin that an enabled plugin conflicts with must also be rejected.
	for id, other := range m.entries {
		if !other.valid || !other.enabled || other.manifest == nil {
			continue
		}
		if _, inSet := inOrder[id]; inSet {
			continue
		}
		for candidateID, constraint := range other.manifest.parsedConflicts {
			candidate, ok := inOrder[candidateID]
			if ok && constraint.Match(candidate.manifest.parsedVersion) {
				return nil, fmt.Errorf("plugin %s conflicts with %s %s", other.id, candidateID, candidate.manifest.Version)
			}
		}
	}
	return order, nil
}

func (m *Manager) validateCandidateLocked(e *entry) error {
	if !e.valid {
		return e.invalidError()
	}
	if err := m.checkHostVersion(e.manifest); err != nil {
		return fmt.Errorf("plugin %s: %w", e.id, err)
	}
	if e.configErr != nil {
		return fmt.Errorf("plugin %s: invalid configuration: %w", e.id, e.configErr)
	}
	if e.manifest.HasCapability(pluginapi.CapabilityOCR) {
		// No host-side constraints yet; capability contracts are validated by
		// the consumer when invoked.
	}
	return nil
}

func (m *Manager) disable(ctx context.Context, id string) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if !e.valid {
		err := e.invalidError()
		m.mu.Unlock()
		return err
	}
	if !e.enabled {
		m.mu.Unlock()
		return nil
	}
	var dependents []string
	for otherID, other := range m.entries {
		if other == e || !other.valid || !other.enabled {
			continue
		}
		if m.dependsOnLocked(other, id, map[string]bool{}) {
			dependents = append(dependents, otherID)
		}
	}
	if len(dependents) > 0 {
		sort.Strings(dependents)
		m.mu.Unlock()
		return fmt.Errorf("cannot disable %s: required by %s", id, strings.Join(dependents, ", "))
	}
	e.enabled = false
	e.restarts = 0
	if err := m.persistStateLocked(); err != nil {
		e.enabled = true
		m.mu.Unlock()
		return err
	}
	active := supervisorActiveLocked(e)
	cancel := e.runCancel
	done := e.runDone
	if active {
		e.state = StateStopping
		e.stateErr = ""
		m.notifyChangeLocked()
	} else {
		if cancel != nil {
			cancel()
		}
		e.runCancel = nil
		e.runDone = nil
	}
	m.mu.Unlock()

	if active {
		cancel()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.shutdownTimeout() + 5*time.Second):
			return fmt.Errorf("timed out stopping plugin %s", id)
		}
	}
	m.mu.Lock()
	e.state = StateDisabled
	e.stateErr = ""
	e.inst = nil
	e.runCancel = nil
	e.runDone = nil
	m.notifyChangeLocked()
	m.mu.Unlock()
	return nil
}

func (m *Manager) dependsOnLocked(e *entry, target string, visited map[string]bool) bool {
	if visited[e.id] {
		return false
	}
	visited[e.id] = true
	for depID := range e.manifest.parsedDependencies {
		if depID == target {
			return true
		}
		if dep, ok := m.entries[depID]; ok && dep.valid && m.dependsOnLocked(dep, target, visited) {
			return true
		}
	}
	return false
}

// Restart stops a running plugin (if any) and starts it again, resetting its
// crash counter. It only works for plugins that are enabled.
func (m *Manager) Restart(ctx context.Context, id string) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if !e.valid {
		err := e.invalidError()
		m.mu.Unlock()
		return err
	}
	if !e.enabled {
		m.mu.Unlock()
		return fmt.Errorf("plugin %s is disabled", id)
	}
	active := supervisorActiveLocked(e)
	cancel := e.runCancel
	done := e.runDone
	if active {
		e.state = StateStopping
		e.stateErr = ""
		m.notifyChangeLocked()
	}
	m.mu.Unlock()
	if active {
		cancel()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.shutdownTimeout() + 5*time.Second):
			return fmt.Errorf("timed out stopping plugin %s", id)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if !e.enabled {
		return fmt.Errorf("plugin %s is disabled", id)
	}
	if err := m.checkStartableLocked(e); err != nil {
		e.state = StateFailed
		e.stateErr = err.Error()
		m.notifyChangeLocked()
		return err
	}
	e.restarts = 0
	m.startSupervisorLocked(e)
	m.notifyChangeLocked()
	return nil
}

// UpdateConfig validates and persists a partial config update for a plugin and
// notifies the running plugin. If a previously invalid config becomes valid
// while the plugin is enabled, its supervisor is started.
func (m *Manager) UpdateConfig(ctx context.Context, id string, patch map[string]any) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if !e.valid {
		err := e.invalidError()
		m.mu.Unlock()
		return err
	}
	values, err := applyConfigPatch(e.manifest.Config, e.storedConfig, patch)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if err := m.store.saveConfig(e.manifest.ID, values); err != nil {
		m.mu.Unlock()
		return err
	}
	wasConfigErr := e.configErr != nil
	e.storedConfig = cloneMap(values)
	e.configValues = cloneMap(values)
	e.configErr = nil
	inst := e.inst
	running := e.state == StateRunning && inst != nil
	if e.enabled && wasConfigErr && e.state == StateFailed && !supervisorActiveLocked(e) {
		if checkErr := m.checkStartableLocked(e); checkErr == nil {
			e.restarts = 0
			m.startSupervisorLocked(e)
		}
	}
	m.notifyChangeLocked()
	m.mu.Unlock()

	if running {
		notifyCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := inst.conn.notify(notifyCtx, pluginapi.MethodConfigChanged, pluginapi.ConfigParams{Config: cloneMap(values)})
		cancel()
		if err != nil {
			m.logf("plugins: notify config change to %s: %v", id, err)
		}
	}
	return nil
}

// RunCommand invokes a user-facing command declared in the plugin manifest.
func (m *Manager) RunCommand(ctx context.Context, id, name string, input map[string]any) (pluginapi.CommandResult, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return pluginapi.CommandResult{}, ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return pluginapi.CommandResult{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if !e.valid {
		err := e.invalidError()
		m.mu.Unlock()
		return pluginapi.CommandResult{}, err
	}
	command, ok := e.manifest.Command(name)
	if !ok {
		m.mu.Unlock()
		return pluginapi.CommandResult{}, fmt.Errorf("plugin %s has no command %q", id, name)
	}
	normalized, err := resolveCommandInput(command.Inputs, input)
	if err != nil {
		m.mu.Unlock()
		return pluginapi.CommandResult{}, err
	}
	inst := e.inst
	state := e.state
	stateErr := e.stateErr
	m.mu.Unlock()
	if inst == nil || state != StateRunning {
		if stateErr != "" {
			return pluginapi.CommandResult{}, fmt.Errorf("%w: %s (%s)", ErrNotRunning, id, stateErr)
		}
		return pluginapi.CommandResult{}, fmt.Errorf("%w: %s (%s)", ErrNotRunning, id, state)
	}
	callCtx, cancel := context.WithTimeout(ctx, m.callTimeout())
	defer cancel()
	var result pluginapi.CommandResult
	if err := inst.conn.call(callCtx, pluginapi.MethodCommand, pluginapi.CommandParams{Name: name, Input: normalized}, &result); err != nil {
		return pluginapi.CommandResult{}, err
	}
	return result, nil
}

// HasCapability reports whether any running plugin provides capability.
func (m *Manager) HasCapability(capability string) bool {
	_, ok := m.ProviderID(capability)
	return ok
}

// ProviderID returns the ID of the first running plugin (sorted by ID) that
// declares capability.
func (m *Manager) ProviderID(capability string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.sortedIDsLocked() {
		e := m.entries[id]
		if e.valid && e.enabled && e.state == StateRunning && e.inst != nil && e.manifest.HasCapability(capability) {
			return id, true
		}
	}
	return "", false
}

// CallCapability invokes method on the first running plugin providing
// capability and decodes the result. The returned string is the provider ID.
func (m *Manager) CallCapability(ctx context.Context, capability, method string, params, result any) (string, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", ErrClosed
	}
	var provider *entry
	var inst *instance
	for _, id := range m.sortedIDsLocked() {
		e := m.entries[id]
		if e.valid && e.enabled && e.state == StateRunning && e.inst != nil && e.manifest.HasCapability(capability) {
			provider = e
			inst = e.inst
			break
		}
	}
	m.mu.Unlock()
	if provider == nil || inst == nil {
		return "", fmt.Errorf("%w: %s", ErrNoProvider, capability)
	}
	callCtx, cancel := context.WithTimeout(ctx, m.callTimeout())
	defer cancel()
	if err := inst.conn.call(callCtx, method, params, result); err != nil {
		return provider.id, err
	}
	return provider.id, nil
}

// Call invokes an arbitrary RPC method on a running plugin. Prefer
// CallCapability for extension points.
func (m *Manager) Call(ctx context.Context, id, method string, params, result any) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	e, ok := m.entries[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	inst := e.inst
	state := e.state
	m.mu.Unlock()
	if inst == nil || state != StateRunning {
		return fmt.Errorf("%w: %s (%s)", ErrNotRunning, id, state)
	}
	callCtx, cancel := context.WithTimeout(ctx, m.callTimeout())
	defer cancel()
	return inst.conn.call(callCtx, method, params, result)
}

// PublishClipboardChanged notifies every running plugin holding
// clipboard.read about new clipboard content. Slow plugins that do not drain
// their input lose the notification instead of blocking the host.
func (m *Manager) PublishClipboardChanged(event pluginapi.ClipboardChangedParams) {
	m.mu.Lock()
	var targets []*instance
	for _, e := range m.entries {
		if e.valid && e.enabled && e.state == StateRunning && e.inst != nil {
			if inst := e.inst; inst.permissions[pluginapi.PermissionClipboardRead] {
				targets = append(targets, inst)
			}
		}
	}
	m.mu.Unlock()
	for _, inst := range targets {
		if err := inst.conn.tryNotify(pluginapi.MethodClipboardChanged, event); err != nil {
			m.logf("plugins: clipboard notification to %s dropped: %v", inst.entry.id, err)
		}
	}
}

// List returns a snapshot of all discovered plugins sorted by ID, with
// localized text resolved for the current locale.
func (m *Manager) List() []Info {
	locale := m.locale()
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := m.sortedIDsLocked()
	infos := make([]Info, 0, len(ids))
	for _, id := range ids {
		infos = append(infos, m.buildInfoLocked(m.entries[id], locale))
	}
	return infos
}

// Get returns the snapshot of one plugin.
func (m *Manager) Get(id string) (Info, bool) {
	locale := m.locale()
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Info{}, false
	}
	return m.buildInfoLocked(e, locale), true
}

func (m *Manager) buildInfoLocked(e *entry, locale string) Info {
	info := Info{
		ID:       e.id,
		Source:   e.source,
		State:    e.state,
		Enabled:  e.enabled,
		Error:    e.stateErr,
		Restarts: e.restarts,
	}
	if e.manifest == nil {
		info.Name = e.id
		return info
	}
	manifest := e.manifest
	info.ID = manifest.ID
	info.Name = manifest.Name.Resolve(locale)
	info.Description = manifest.Description.Resolve(locale)
	info.Version = manifest.Version
	info.APIVersion = manifest.APIVersion
	info.Author = manifest.Author
	info.License = manifest.License
	info.Homepage = manifest.Homepage
	info.Permissions = append([]string(nil), manifest.Permissions...)
	info.Capabilities = append([]string(nil), manifest.Capabilities...)
	for _, field := range manifest.Config {
		info.Config = append(info.Config, m.fieldInfoLocked(e, field, locale))
	}
	for _, command := range manifest.Commands {
		commandInfo := CommandInfo{
			ID:          command.ID,
			Title:       command.Title.Resolve(locale),
			Description: command.Description.Resolve(locale),
		}
		for _, input := range command.Inputs {
			commandInfo.Inputs = append(commandInfo.Inputs, m.fieldInfoLocked(e, input, locale))
		}
		info.Commands = append(info.Commands, commandInfo)
	}
	return info
}

func (m *Manager) fieldInfoLocked(e *entry, field ConfigField, locale string) FieldInfo {
	info := FieldInfo{
		Key:         field.Key,
		Type:        field.Type,
		Title:       field.Title.Resolve(locale),
		Description: field.Description.Resolve(locale),
		Placeholder: field.Placeholder.Resolve(locale),
		Required:    field.Required,
		Min:         field.Min,
		Max:         field.Max,
	}
	for _, option := range field.Options {
		info.Options = append(info.Options, OptionInfo{Value: option.Value, Label: option.Label.Resolve(locale)})
	}
	if value, ok := e.configValues[field.Key]; ok {
		info.Value = value
	} else if value, ok, err := defaultFieldValue(field); err == nil && ok {
		info.Value = value
	} else {
		info.Value = zeroFieldValue(field)
	}
	return info
}

// Close shuts down every running plugin gracefully and waits until they exit
// or ctx is done, in which case remaining plugin processes are killed.
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.cancel()
	type runningEntry struct {
		e    *entry
		done chan struct{}
	}
	var running []runningEntry
	for _, e := range m.entries {
		if e.runDone == nil {
			continue
		}
		select {
		case <-e.runDone:
			continue
		default:
		}
		running = append(running, runningEntry{e: e, done: e.runDone})
	}
	m.mu.Unlock()

	for i, item := range running {
		select {
		case <-item.done:
		case <-ctx.Done():
			m.mu.Lock()
			for _, rest := range running[i:] {
				if rest.e.inst != nil && rest.e.inst.proc != nil {
					rest.e.inst.proc.Kill()
				} else if rest.e.runCancel != nil {
					rest.e.runCancel()
				}
			}
			m.mu.Unlock()
			return ctx.Err()
		}
	}
	return nil
}

// Refresh stops running plugin processes, rediscovers plugin directories and
// restarts enabled plugins from the persisted state. It is used after
// installing, updating or removing a plugin while the app is running.
func (m *Manager) Refresh(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	type runningEntry struct {
		done chan struct{}
	}
	var running []runningEntry
	for _, e := range m.entries {
		if e.runCancel != nil {
			e.runCancel()
		}
		if e.runDone == nil {
			continue
		}
		select {
		case <-e.runDone:
			continue
		default:
			running = append(running, runningEntry{done: e.runDone})
		}
	}
	m.mu.Unlock()
	for _, item := range running {
		select {
		case <-item.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	state, err := m.store.loadState()
	if err != nil {
		m.logf("plugins: %v; keeping in-memory state", err)
	} else {
		m.state = state
	}
	m.entries = map[string]*entry{}
	m.discoverLocked()
	m.restoreEnabledLocked()
	m.notifyChangeLocked()
	return nil
}

// ShutdownTimeout returns the configured graceful shutdown timeout.
func (m *Manager) ShutdownTimeout() time.Duration { return m.shutdownTimeout() }
