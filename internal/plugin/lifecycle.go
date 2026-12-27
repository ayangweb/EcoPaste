package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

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

// RemoveData deletes persisted configuration, private data and saved
// permissions for a disabled or already removed plugin.
func (m *Manager) RemoveData(id string) error {
	if !pluginIDPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id %q", id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if e, ok := m.entries[id]; ok {
		if e.enabled || supervisorActiveLocked(e) {
			return fmt.Errorf("plugin %s must be disabled before removing its data", id)
		}
		e.granted = map[string]bool{}
		e.kv = map[string]json.RawMessage{}
		e.storedConfig = map[string]any{}
		if e.manifest != nil {
			if values, err := resolveConfig(e.manifest.Config, map[string]any{}); err != nil {
				e.configErr = err
				e.configValues = map[string]any{}
			} else {
				e.configErr = nil
				e.configValues = values
			}
		} else {
			e.configValues = map[string]any{}
		}
	}
	if err := m.store.removeConfig(id); err != nil {
		return err
	}
	if err := m.store.removeData(id); err != nil {
		return err
	}
	if err := m.persistStateLocked(); err != nil {
		return err
	}
	m.notifyChangeLocked()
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
