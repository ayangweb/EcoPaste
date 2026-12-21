package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

// instance is one running plugin process and its RPC connection.
type instance struct {
	entry       *entry
	proc        *pluginProcess
	conn        *rpcConn
	permissions map[string]bool
	config      map[string]any
	initialized atomic.Bool

	done       chan struct{}
	doneOnce   sync.Once
	mu         sync.Mutex
	exitErr    error
	terminated sync.Once
	cleaned    sync.Once
}

func (inst *instance) markDone(err error) {
	inst.doneOnce.Do(func() {
		inst.mu.Lock()
		inst.exitErr = err
		inst.mu.Unlock()
		close(inst.done)
	})
}

func (inst *instance) err() error {
	inst.mu.Lock()
	defer inst.mu.Unlock()
	return inst.exitErr
}

// terminate performs the graceful JSON-RPC shutdown sequence and falls back to
// signals when the plugin does not exit within grace.
func (inst *instance) terminate(grace time.Duration) {
	inst.terminated.Do(func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
		_ = inst.conn.call(shutdownCtx, pluginapi.MethodShutdown, struct{}{}, nil)
		cancel()
		_ = inst.conn.tryNotify(pluginapi.MethodExit, nil)
		select {
		case <-inst.done:
		case <-time.After(grace):
			inst.proc.Kill()
			select {
			case <-inst.done:
			case <-time.After(2 * time.Second):
			}
		}
	})
}

// cleanup releases process and pipe resources. It kills the process if it is
// still alive (for example after a protocol failure closed the connection).
func (inst *instance) cleanup() {
	inst.cleaned.Do(func() {
		inst.conn.Close()
		inst.proc.Terminate(500 * time.Millisecond)
		inst.proc.Close()
		inst.conn.Wait()
	})
}

// supervise owns one plugin's process for the lifetime of an enable cycle. It
// starts the plugin, restarts it with exponential backoff after crashes, and
// tears it down when runCtx is canceled.
func (m *Manager) supervise(e *entry, runCtx context.Context, runDone chan struct{}) {
	defer close(runDone)
	backoff := m.restartBackoff()
	crashes := 0
	for {
		if runCtx.Err() != nil {
			return
		}
		if err := m.prepareStart(e); err != nil {
			if runCtx.Err() != nil {
				return
			}
			m.mu.Lock()
			if runCtx.Err() == nil {
				e.state = StateFailed
				e.stateErr = err.Error()
				m.notifyChangeLocked()
			}
			m.mu.Unlock()
			return
		}
		inst, err := m.spawnInstance(runCtx, e)
		if err != nil {
			if runCtx.Err() != nil {
				return
			}
			crashes++
			m.mu.Lock()
			e.restarts++
			if crashes > m.maxRestarts() {
				e.state = StateFailed
				e.stateErr = fmt.Sprintf("plugin failed to start %d times: %v", crashes, err)
				m.notifyChangeLocked()
				m.mu.Unlock()
				return
			}
			e.state = StateBackoff
			e.stateErr = err.Error()
			m.notifyChangeLocked()
			m.mu.Unlock()
			if !sleepCtx(runCtx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, m.maxRestartBackoff())
			continue
		}

		started := time.Now()
		m.mu.Lock()
		e.inst = inst
		e.state = StateRunning
		e.stateErr = ""
		m.notifyChangeLocked()
		m.mu.Unlock()

		pingCtx, stopPing := context.WithCancel(runCtx)
		if interval := m.pingInterval(); interval > 0 {
			go m.healthLoop(pingCtx, inst, interval)
		}

		select {
		case <-inst.done:
			stopPing()
			exitErr := inst.err()
			inst.cleanup()
			if runCtx.Err() != nil {
				return
			}
			m.mu.Lock()
			if e.inst == inst {
				e.inst = nil
			}
			crashes++
			e.restarts++
			if time.Since(started) >= m.stableUptime() {
				crashes = 1
				backoff = m.restartBackoff()
			}
			if crashes > m.maxRestarts() {
				e.state = StateFailed
				e.stateErr = fmt.Sprintf("plugin exited unexpectedly %d times: %v", crashes, exitErr)
				m.notifyChangeLocked()
				m.mu.Unlock()
				return
			}
			e.state = StateBackoff
			e.stateErr = fmt.Sprintf("plugin exited unexpectedly: %v", exitErr)
			m.notifyChangeLocked()
			m.mu.Unlock()
			if !sleepCtx(runCtx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, m.maxRestartBackoff())
		case <-runCtx.Done():
			stopPing()
			m.mu.Lock()
			if e.inst == inst && e.state != StateStopping {
				e.state = StateStopping
				m.notifyChangeLocked()
			}
			m.mu.Unlock()
			inst.terminate(m.shutdownTimeout())
			inst.cleanup()
			m.mu.Lock()
			if e.inst == inst {
				e.inst = nil
			}
			if !e.enabled {
				e.state = StateDisabled
				e.stateErr = ""
			}
			m.notifyChangeLocked()
			m.mu.Unlock()
			return
		}
	}
}

func (m *Manager) healthLoop(ctx context.Context, inst *instance, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	timeout := 5 * time.Second
	if interval < timeout {
		timeout = interval
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			go func() {
				pingCtx, cancel := context.WithTimeout(ctx, timeout)
				err := inst.conn.call(pingCtx, pluginapi.MethodPing, struct{}{}, nil)
				cancel()
				if err != nil && ctx.Err() == nil {
					inst.markDone(fmt.Errorf("health check failed: %w", err))
				}
			}()
		}
	}
}

type startSnapshot struct {
	id          string
	version     string
	dir         string
	entryPath   string
	dataDir     string
	config      map[string]any
	permissions []string
}

func (m *Manager) snapshotForStart(e *entry) (startSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return startSnapshot{}, ErrClosed
	}
	if !e.enabled {
		return startSnapshot{}, errors.New("plugin is disabled")
	}
	snapshot := startSnapshot{
		id:        e.manifest.ID,
		version:   e.manifest.Version,
		dir:       e.dir,
		entryPath: e.entryPath,
		config:    cloneMap(e.configValues),
	}
	if m.opts.StateDir != "" {
		snapshot.dataDir = filepath.Join(m.opts.StateDir, e.manifest.ID)
	}
	for _, permission := range e.manifest.Permissions {
		if e.granted[permission] {
			snapshot.permissions = append(snapshot.permissions, permission)
		}
	}
	return snapshot, nil
}

func (m *Manager) spawnInstance(runCtx context.Context, e *entry) (*instance, error) {
	snapshot, err := m.snapshotForStart(e)
	if err != nil {
		return nil, err
	}
	if snapshot.dataDir != "" {
		if err := os.MkdirAll(snapshot.dataDir, 0o700); err != nil {
			return nil, fmt.Errorf("create plugin data directory: %w", err)
		}
	}
	env := []string{
		"ECOPASTE_PLUGIN_ID=" + snapshot.id,
		"ECOPASTE_PLUGIN_VERSION=" + snapshot.version,
		"ECOPASTE_PLUGIN_DIR=" + snapshot.dir,
		"ECOPASTE_PLUGIN_DATA_DIR=" + snapshot.dataDir,
		"ECOPASTE_PLUGIN_PROTOCOL=" + pluginapi.ProtocolVersion,
		"ECOPASTE_HOST_VERSION=" + m.opts.HostVersion,
		"ECOPASTE_HOST_LOCALE=" + m.locale(),
	}
	proc, err := startPluginProcess(snapshot.entryPath, snapshot.dir, env, m.opts.LogDir, snapshot.id)
	if err != nil {
		return nil, err
	}
	inst := &instance{
		entry:       e,
		proc:        proc,
		permissions: map[string]bool{},
		config:      snapshot.config,
		done:        make(chan struct{}),
	}
	for _, permission := range snapshot.permissions {
		inst.permissions[permission] = true
	}
	inst.conn = newRPCConn(
		proc.stdout,
		proc.stdin,
		func(_ context.Context, method string, params json.RawMessage) (any, error) {
			return m.handleHostRequest(inst, method, params)
		},
		nil,
		func(err error) { inst.markDone(err) },
	)
	go func() {
		<-proc.exitCh
		if err := proc.Err(); err != nil {
			inst.markDone(fmt.Errorf("plugin process exited: %w", err))
		} else {
			inst.markDone(errors.New("plugin process exited"))
		}
	}()

	initCtx, cancel := context.WithTimeout(runCtx, m.initializeTimeout())
	var initResult pluginapi.InitializeResult
	err = inst.conn.call(initCtx, pluginapi.MethodInitialize, pluginapi.InitializeParams{
		ProtocolVersion: pluginapi.ProtocolVersion,
		Host: pluginapi.HostInfo{
			Name:    "EcoPaste",
			Version: m.opts.HostVersion,
			OS:      m.opts.OS,
			Arch:    m.opts.Arch,
		},
		Plugin: pluginapi.PluginContext{
			ID:       snapshot.id,
			Version:  snapshot.version,
			Dir:      snapshot.dir,
			DataDir:  snapshot.dataDir,
			Platform: m.opts.OS + "/" + m.opts.Arch,
		},
		Permissions: snapshot.permissions,
		Config:      cloneMap(snapshot.config),
		Locale:      m.locale(),
	}, &initResult)
	cancel()
	if err != nil {
		inst.cleanup()
		return nil, fmt.Errorf("initialize plugin: %w", err)
	}
	if !pluginapi.CompatibleProtocol(initResult.ProtocolVersion, pluginapi.ProtocolVersion) {
		inst.cleanup()
		return nil, fmt.Errorf("plugin negotiated incompatible protocol version %q", initResult.ProtocolVersion)
	}
	inst.initialized.Store(true)
	return inst, nil
}

// prepareStart verifies that all prerequisites for starting e still hold.
func (m *Manager) prepareStart(e *entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.checkStartableLocked(e)
}

func (m *Manager) checkStartableLocked(e *entry) error {
	if m.closed {
		return ErrClosed
	}
	if !e.valid || e.manifest == nil {
		return e.invalidError()
	}
	if !e.enabled {
		return errors.New("plugin is disabled")
	}
	if err := m.checkHostVersion(e.manifest); err != nil {
		return err
	}
	if e.configErr != nil {
		return fmt.Errorf("invalid configuration: %w", e.configErr)
	}
	for _, permission := range e.manifest.Permissions {
		if !e.granted[permission] {
			return fmt.Errorf("new permission %q requires approval: enable the plugin again to review its permissions", permission)
		}
	}
	for depID, constraint := range e.manifest.parsedDependencies {
		dep, ok := m.entries[depID]
		if !ok {
			return fmt.Errorf("missing dependency %q", depID)
		}
		if dep.manifest == nil {
			return fmt.Errorf("dependency %q is invalid", depID)
		}
		if !constraint.Match(dep.manifest.parsedVersion) {
			return fmt.Errorf("requires %s %s, installed %s", depID, constraint.String(), dep.manifest.Version)
		}
		if !dep.enabled {
			return fmt.Errorf("dependency %q is disabled", depID)
		}
		if dep.state == StateFailed || dep.state == StateInvalid {
			return fmt.Errorf("dependency %q is not available", depID)
		}
	}
	for otherID, constraint := range e.manifest.parsedConflicts {
		other, ok := m.entries[otherID]
		if ok && other.valid && other.enabled && other.manifest != nil && constraint.Match(other.manifest.parsedVersion) {
			return fmt.Errorf("conflicts with %s %s", otherID, other.manifest.Version)
		}
	}
	for otherID, other := range m.entries {
		if otherID == e.id || !other.valid || !other.enabled || other.manifest == nil {
			continue
		}
		if constraint, ok := other.manifest.parsedConflicts[e.id]; ok && constraint.Match(e.manifest.parsedVersion) {
			return fmt.Errorf("conflicts with %s %s", otherID, other.manifest.Version)
		}
	}
	return nil
}

func (m *Manager) checkHostVersion(manifest *Manifest) error {
	constraint := manifest.parsedMinHost
	if constraint == nil || m.opts.HostVersion == "" {
		return nil
	}
	hostVersion, err := ParseVersion(m.opts.HostVersion)
	if err != nil {
		// Development builds may carry non-semver versions; skip the check.
		return nil
	}
	if !constraint.Match(hostVersion) {
		return fmt.Errorf("requires EcoPaste %s, running %s", constraint.String(), m.opts.HostVersion)
	}
	return nil
}

func sleepCtx(ctx context.Context, duration time.Duration) bool {
	if duration <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextBackoff(current, max time.Duration) time.Duration {
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func cloneMap(source map[string]any) map[string]any {
	if source == nil {
		return map[string]any{}
	}
	clone := make(map[string]any, len(source))
	for key, value := range source {
		clone[key] = value
	}
	return clone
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
