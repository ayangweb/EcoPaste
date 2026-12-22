//go:build linux

package desktopapp

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

var errPortalRegistrationCanceled = errors.New("portal shortcut registration canceled")

// portalHotKeyBinding is one shortcut requested from the GlobalShortcuts
// portal. The portal identifies grants by ID, so the ID must not change when
// the same action and trigger are bound again.
type portalHotKeyBinding struct {
	Action      string
	Key         string
	Trigger     string
	ID          string
	Description string
}

type portalHotKeyHandle struct {
	mu    sync.Mutex
	state desktop.HotKeyState
}

func (h *portalHotKeyHandle) State() desktop.HotKeyState {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

func (h *portalHotKeyHandle) set(state desktop.HotKeyState) {
	h.mu.Lock()
	h.state = state
	h.mu.Unlock()
}

type portalHotKeyEntry struct {
	binding portalHotKeyBinding
	handle  *portalHotKeyHandle
}

type portalHotKeySpec struct {
	binding portalHotKeyBinding
	handle  *portalHotKeyHandle
}

type portalHotKeyRegistration struct {
	client     *portalHotKeysClient
	gen        uint64
	app        *core.Scope
	entries    []portalHotKeyEntry
	specs      []portalHotKeySpec
	handles    map[string]*portalHotKeyHandle
	actions    map[string]func(token string)
	onChange   func()
	cancel     chan struct{}
	cancelOnce sync.Once
}

func (r *portalHotKeyRegistration) start() {
	go r.client.run(r)
}

func (r *portalHotKeyRegistration) release() {
	r.client.release(r)
}

func (r *portalHotKeyRegistration) canceled() {
	r.cancelOnce.Do(func() { close(r.cancel) })
}

func (r *portalHotKeyRegistration) notify() {
	if r.onChange != nil {
		r.onChange()
	}
}

func (r *portalHotKeyRegistration) setPendingState(state desktop.HotKeyState) {
	for i := range r.entries {
		entry := &r.entries[i]
		if entry.handle.State() == desktop.HotKeyPending {
			entry.handle.set(state)
		}
	}
}

func (r *portalHotKeyRegistration) applyBound(bound, unbound map[string]bool) {
	for i := range r.entries {
		entry := &r.entries[i]
		if entry.handle.State() != desktop.HotKeyPending {
			continue
		}
		switch {
		case bound[entry.binding.ID]:
			entry.handle.set(desktop.HotKeyRegistered)
		case unbound[entry.binding.ID]:
			entry.handle.set(desktop.HotKeyUnsupported)
		default:
			entry.handle.set(desktop.HotKeyTaken)
		}
	}
}

type portalActivation struct {
	app    *core.Scope
	action func(token string)
}

type portalResponse struct {
	code    uint32
	results map[string]dbus.Variant
}

type portalHotKeysClient struct {
	mu        sync.Mutex
	gen       uint64
	active    *portalHotKeyRegistration
	lifecycle sync.Mutex

	conn        *dbus.Conn
	tokenSeq    atomic.Uint64
	sessions    map[uint64]dbus.ObjectPath
	activations map[dbus.ObjectPath]map[string]portalActivation

	respMu      sync.Mutex
	respWaiters map[dbus.ObjectPath]chan portalResponse
}

func newPortalHotKeysClient() *portalHotKeysClient {
	return &portalHotKeysClient{
		sessions:    map[uint64]dbus.ObjectPath{},
		activations: map[dbus.ObjectPath]map[string]portalActivation{},
		respWaiters: map[dbus.ObjectPath]chan portalResponse{},
	}
}

var linuxPortalHotKeysClient = newPortalHotKeysClient()

func (c *portalHotKeysClient) newRegistration(app *core.Scope, bindings []portalHotKeyBinding, actions map[string]func(token string)) *portalHotKeyRegistration {
	c.mu.Lock()
	c.gen++
	reg := &portalHotKeyRegistration{
		client:  c,
		gen:     c.gen,
		app:     app,
		handles: make(map[string]*portalHotKeyHandle, len(bindings)),
		actions: actions,
		cancel:  make(chan struct{}),
	}
	seenTriggers := map[string]bool{}
	for _, binding := range bindings {
		handle := &portalHotKeyHandle{state: desktop.HotKeyPending}
		if binding.Trigger == "" {
			handle.state = desktop.HotKeyUnsupported
		} else if seenTriggers[binding.Trigger] {
			handle.state = desktop.HotKeyTaken
		}
		seenTriggers[binding.Trigger] = true
		reg.entries = append(reg.entries, portalHotKeyEntry{binding: binding, handle: handle})
		reg.handles[binding.Action] = handle
		if handle.state == desktop.HotKeyPending {
			reg.specs = append(reg.specs, portalHotKeySpec{binding: binding, handle: handle})
		}
	}
	old := c.active
	c.active = reg
	c.mu.Unlock()
	if old != nil {
		old.canceled()
	}
	return reg
}

func (c *portalHotKeysClient) isActive(gen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active != nil && c.active.gen == gen
}

func (c *portalHotKeysClient) release(reg *portalHotKeyRegistration) {
	reg.canceled()
	c.mu.Lock()
	if c.active == reg {
		c.active = nil
	}
	c.mu.Unlock()
	go func() {
		c.lifecycle.Lock()
		defer c.lifecycle.Unlock()
		keep := uint64(0)
		c.mu.Lock()
		if c.active != nil {
			keep = c.active.gen
		}
		c.mu.Unlock()
		c.closeStaleLocked(keep)
	}()
}

func (c *portalHotKeysClient) run(reg *portalHotKeyRegistration) {
	if len(reg.specs) == 0 {
		c.lifecycle.Lock()
		c.closeStaleLocked(reg.gen)
		c.lifecycle.Unlock()
		reg.notify()
		return
	}
	conn, err := c.beginRegistration(reg)
	if err != nil {
		if !errors.Is(err, errPortalRegistrationCanceled) {
			c.failRegistration(reg, desktop.HotKeyUnsupported)
		}
		return
	}
	session, err := c.createSession(reg, conn)
	if err != nil {
		if !errors.Is(err, errPortalRegistrationCanceled) {
			c.failRegistration(reg, desktop.HotKeyUnsupported)
		}
		return
	}
	if !c.isActive(reg.gen) {
		c.discardSession(conn, reg.gen, session)
		return
	}
	response, err := c.bindShortcuts(reg, conn, session)
	if err != nil {
		c.discardSession(conn, reg.gen, session)
		if errors.Is(err, errPortalRegistrationCanceled) {
			return
		}
		c.failRegistration(reg, desktop.HotKeyUnsupported)
		return
	}
	if response.code != 0 {
		c.discardSession(conn, reg.gen, session)
		c.failRegistration(reg, desktop.HotKeyUnsupported)
		return
	}
	bound := portalBoundShortcutIDs(response.results)
	unbound := portalUnboundShortcutIDs(response.results)
	c.lifecycle.Lock()
	if !c.isActive(reg.gen) {
		c.discardSessionLocked(conn, reg.gen, session)
		c.lifecycle.Unlock()
		return
	}
	actions := make(map[string]portalActivation, len(reg.specs))
	for _, spec := range reg.specs {
		if bound[spec.binding.ID] {
			if action := reg.actions[spec.binding.Action]; action != nil {
				actions[spec.binding.ID] = portalActivation{app: reg.app, action: action}
			}
		}
	}
	c.activations[session] = actions
	c.lifecycle.Unlock()
	reg.applyBound(bound, unbound)
	reg.notify()
}

func (c *portalHotKeysClient) beginRegistration(reg *portalHotKeyRegistration) (*dbus.Conn, error) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.closeStaleLocked(reg.gen)
	if !c.isActive(reg.gen) {
		return nil, errPortalRegistrationCanceled
	}
	return c.ensureConnLocked()
}

func (c *portalHotKeysClient) awaitResponse(reg *portalHotKeyRegistration, waiter <-chan portalResponse, timeout time.Duration) (portalResponse, error) {
	var timer <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C
	}
	select {
	case response := <-waiter:
		return response, nil
	case <-reg.cancel:
		return portalResponse{}, errPortalRegistrationCanceled
	case <-timer:
		return portalResponse{}, errors.New("GlobalShortcuts portal request timed out")
	}
}

func (c *portalHotKeysClient) failRegistration(reg *portalHotKeyRegistration, state desktop.HotKeyState) {
	if !c.isActive(reg.gen) {
		return
	}
	reg.setPendingState(state)
	reg.notify()
}

func (c *portalHotKeysClient) discardSession(conn *dbus.Conn, gen uint64, session dbus.ObjectPath) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.discardSessionLocked(conn, gen, session)
}

func (c *portalHotKeysClient) discardSessionLocked(conn *dbus.Conn, gen uint64, session dbus.ObjectPath) {
	if current, ok := c.sessions[gen]; ok && current == session {
		delete(c.sessions, gen)
	}
	delete(c.activations, session)
	c.closeSession(conn, session)
}

func (c *portalHotKeysClient) closeStaleLocked(keep uint64) {
	for gen, session := range c.sessions {
		if gen == keep {
			continue
		}
		c.closeSession(c.conn, session)
		delete(c.sessions, gen)
		delete(c.activations, session)
	}
}
