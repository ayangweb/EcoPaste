package plugin

import (
	"context"
	"fmt"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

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
