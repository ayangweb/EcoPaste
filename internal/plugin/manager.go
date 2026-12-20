package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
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
