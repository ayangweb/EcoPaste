//go:build linux

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	portalDestination          = "org.freedesktop.portal.Desktop"
	portalObjectPath           = "/org/freedesktop/portal/desktop"
	portalGlobalShortcutsIface = "org.freedesktop.portal.GlobalShortcuts"
	portalRegistryIface        = "org.freedesktop.host.portal.Registry"
	portalRequestIface         = "org.freedesktop.portal.Request"
	portalSessionIface         = "org.freedesktop.portal.Session"

	portalCreateSessionTimeout = 15 * time.Second
	portalCloseSessionTimeout  = 2 * time.Second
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
	actions    map[string]func()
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

func (r *portalHotKeyRegistration) applyBound(bound map[string]bool) {
	for i := range r.entries {
		entry := &r.entries[i]
		if entry.handle.State() != desktop.HotKeyPending {
			continue
		}
		if bound[entry.binding.ID] {
			entry.handle.set(desktop.HotKeyRegistered)
		} else {
			entry.handle.set(desktop.HotKeyTaken)
		}
	}
}

type portalActivation struct {
	app    *core.Scope
	action func()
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
	connInit    bool
	connErr     error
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

func (c *portalHotKeysClient) newRegistration(app *core.Scope, bindings []portalHotKeyBinding, actions map[string]func()) *portalHotKeyRegistration {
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
		c.lifecycle.Lock()
		c.closeSession(conn, session)
		c.lifecycle.Unlock()
		return
	}
	response, err := c.bindShortcuts(reg, conn, session)
	if err != nil {
		if errors.Is(err, errPortalRegistrationCanceled) {
			return
		}
		c.discardSession(conn, reg.gen, session)
		c.failRegistration(reg, desktop.HotKeyUnsupported)
		return
	}
	if response.code != 0 {
		c.discardSession(conn, reg.gen, session)
		c.failRegistration(reg, desktop.HotKeyUnsupported)
		return
	}
	bound := portalBoundShortcutIDs(response.results)
	c.lifecycle.Lock()
	if !c.isActive(reg.gen) {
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
	reg.applyBound(bound)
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

func (c *portalHotKeysClient) ensureConnLocked() (*dbus.Conn, error) {
	if c.connInit {
		return c.conn, c.connErr
	}
	c.connInit = true
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		c.connErr = err
		return nil, err
	}
	if err = conn.Auth(nil); err != nil {
		_ = conn.Close()
		c.connErr = err
		return nil, err
	}
	if err = conn.Hello(); err != nil {
		_ = conn.Close()
		c.connErr = err
		return nil, err
	}
	if err = conn.AddMatchSignal(dbus.WithMatchInterface(portalRequestIface), dbus.WithMatchMember("Response")); err != nil {
		_ = conn.Close()
		c.connErr = err
		return nil, err
	}
	if err = conn.AddMatchSignal(dbus.WithMatchInterface(portalGlobalShortcutsIface), dbus.WithMatchMember("Activated")); err != nil {
		_ = conn.Close()
		c.connErr = err
		return nil, err
	}
	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	go c.handleSignals(signals)
	// Registry.Register must be the first portal call on this connection so
	// the portal can attribute the app ID to unsandboxed shortcuts. Older
	// portals may not implement the registry; the subsequent shortcut calls
	// still determine availability.
	if appID := core.App().ID; appID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = conn.Object(portalDestination, portalObjectPath).CallWithContext(ctx, portalRegistryIface+".Register", 0, appID, map[string]dbus.Variant{}).Err
		cancel()
	}
	c.conn = conn
	return conn, nil
}

func (c *portalHotKeysClient) createSession(reg *portalHotKeyRegistration, conn *dbus.Conn) (dbus.ObjectPath, error) {
	token := c.nextToken("create")
	reqPath := portalRequestPath(conn, token)
	waiter := c.addResponseWaiter(reqPath)
	c.lifecycle.Lock()
	if !c.isActive(reg.gen) {
		c.lifecycle.Unlock()
		c.removeResponseWaiter(reqPath)
		return "", errPortalRegistrationCanceled
	}
	ctx, cancel := context.WithTimeout(context.Background(), portalCreateSessionTimeout)
	call := conn.Object(portalDestination, portalObjectPath).CallWithContext(ctx, portalGlobalShortcutsIface+".CreateSession", 0, map[string]dbus.Variant{
		"handle_token":         dbus.MakeVariant(token),
		"session_handle_token": dbus.MakeVariant(c.nextToken("session")),
	})
	c.lifecycle.Unlock()
	err := call.Store(new(dbus.ObjectPath))
	cancel()
	if err != nil {
		c.removeResponseWaiter(reqPath)
		return "", err
	}
	response, err := c.awaitResponse(reg, waiter, portalCreateSessionTimeout)
	c.removeResponseWaiter(reqPath)
	if err != nil {
		return "", err
	}
	if response.code != 0 {
		return "", fmt.Errorf("GlobalShortcuts CreateSession returned code %d", response.code)
	}
	session := portalVariantString(response.results["session_handle"])
	if session == "" {
		return "", errors.New("GlobalShortcuts CreateSession returned no session handle")
	}
	return dbus.ObjectPath(session), nil
}

type portalShortcutSpec struct {
	ID          string
	Description string
	Trigger     string
}

func (c *portalHotKeysClient) bindShortcuts(reg *portalHotKeyRegistration, conn *dbus.Conn, session dbus.ObjectPath) (portalResponse, error) {
	specs := make([]portalShortcutSpec, 0, len(reg.specs))
	for _, spec := range reg.specs {
		specs = append(specs, portalShortcutSpec{
			ID:          spec.binding.ID,
			Description: spec.binding.Description,
			Trigger:     spec.binding.Trigger,
		})
	}
	shortcuts := make([]portalShortcutArg, 0, len(specs))
	for _, spec := range specs {
		shortcuts = append(shortcuts, portalShortcutArg{
			ID: spec.ID,
			Props: map[string]dbus.Variant{
				"description":       dbus.MakeVariant(spec.Description),
				"preferred_trigger": dbus.MakeVariant(spec.Trigger),
			},
		})
	}
	token := c.nextToken("bind")
	reqPath := portalRequestPath(conn, token)
	waiter := c.addResponseWaiter(reqPath)
	c.lifecycle.Lock()
	if !c.isActive(reg.gen) {
		c.closeSession(conn, session)
		c.lifecycle.Unlock()
		c.removeResponseWaiter(reqPath)
		return portalResponse{}, errPortalRegistrationCanceled
	}
	c.sessions[reg.gen] = session
	ctx, cancel := context.WithTimeout(context.Background(), portalCreateSessionTimeout)
	call := conn.Object(portalDestination, portalObjectPath).CallWithContext(ctx, portalGlobalShortcutsIface+".BindShortcuts", 0,
		session, shortcuts, "", map[string]dbus.Variant{"handle_token": dbus.MakeVariant(token)})
	c.lifecycle.Unlock()
	err := call.Store(new(dbus.ObjectPath))
	cancel()
	if err != nil {
		c.removeResponseWaiter(reqPath)
		return portalResponse{}, err
	}
	response, err := c.awaitResponse(reg, waiter, 0)
	c.removeResponseWaiter(reqPath)
	return response, err
}

type portalShortcutArg struct {
	ID    string
	Props map[string]dbus.Variant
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
	if current, ok := c.sessions[gen]; ok && current == session {
		delete(c.sessions, gen)
	}
	delete(c.activations, session)
	c.closeSession(conn, session)
}

func (c *portalHotKeysClient) closeStaleLocked(keep uint64) {
	if c.conn == nil {
		return
	}
	for gen, session := range c.sessions {
		if gen == keep {
			continue
		}
		c.closeSession(c.conn, session)
		delete(c.sessions, gen)
		delete(c.activations, session)
	}
}

func (c *portalHotKeysClient) closeSession(conn *dbus.Conn, session dbus.ObjectPath) {
	if conn == nil || session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), portalCloseSessionTimeout)
	defer cancel()
	_ = conn.Object(portalDestination, session).CallWithContext(ctx, portalSessionIface+".Close", 0).Err
}

func (c *portalHotKeysClient) nextToken(prefix string) string {
	return "ecopaste_" + prefix + "_" + strconv.FormatUint(c.tokenSeq.Add(1), 10)
}

func portalRequestPath(conn *dbus.Conn, token string) dbus.ObjectPath {
	for _, name := range conn.Names() {
		if !strings.HasPrefix(name, ":") {
			continue
		}
		sender := strings.ReplaceAll(strings.TrimPrefix(name, ":"), ".", "_")
		return dbus.ObjectPath(portalObjectPath + "/request/" + sender + "/" + token)
	}
	return ""
}

func (c *portalHotKeysClient) addResponseWaiter(path dbus.ObjectPath) chan portalResponse {
	ch := make(chan portalResponse, 1)
	c.respMu.Lock()
	c.respWaiters[path] = ch
	c.respMu.Unlock()
	return ch
}

func (c *portalHotKeysClient) removeResponseWaiter(path dbus.ObjectPath) {
	c.respMu.Lock()
	delete(c.respWaiters, path)
	c.respMu.Unlock()
}

func (c *portalHotKeysClient) handleSignals(signals <-chan *dbus.Signal) {
	for signal := range signals {
		switch signal.Name {
		case portalRequestIface + ".Response":
			if len(signal.Body) < 2 {
				continue
			}
			code, ok := signal.Body[0].(uint32)
			if !ok {
				continue
			}
			results, _ := signal.Body[1].(map[string]dbus.Variant)
			c.respMu.Lock()
			waiter := c.respWaiters[signal.Path]
			c.respMu.Unlock()
			if waiter == nil {
				continue
			}
			select {
			case waiter <- portalResponse{code: code, results: results}:
			default:
			}
		case portalGlobalShortcutsIface + ".Activated":
			if len(signal.Body) < 2 {
				continue
			}
			session := portalBodyPath(signal.Body[0])
			id, _ := signal.Body[1].(string)
			if session == "" || id == "" {
				continue
			}
			c.lifecycle.Lock()
			activation, ok := c.activations[session][id]
			c.lifecycle.Unlock()
			if !ok || activation.action == nil {
				continue
			}
			if activation.app != nil {
				activation.app.Post(activation.action)
			} else {
				go activation.action()
			}
		}
	}
}

func portalBodyPath(value any) dbus.ObjectPath {
	switch path := value.(type) {
	case dbus.ObjectPath:
		return path
	case string:
		return dbus.ObjectPath(path)
	default:
		return ""
	}
}

func portalVariantString(value dbus.Variant) string {
	for {
		switch inner := value.Value().(type) {
		case string:
			return inner
		case dbus.ObjectPath:
			return string(inner)
		case dbus.Variant:
			value = inner
		default:
			return ""
		}
	}
}

func portalBoundShortcutIDs(results map[string]dbus.Variant) map[string]bool {
	ids := map[string]bool{}
	value, ok := results["shortcuts"]
	if !ok {
		return ids
	}
	raw := reflect.ValueOf(value.Value())
	if !raw.IsValid() || raw.Kind() != reflect.Slice {
		return ids
	}
	for i := 0; i < raw.Len(); i++ {
		entry := raw.Index(i)
		for entry.Kind() == reflect.Interface {
			entry = entry.Elem()
		}
		if entry.Kind() != reflect.Slice || entry.Len() == 0 {
			continue
		}
		idValue := entry.Index(0)
		for idValue.Kind() == reflect.Interface {
			idValue = idValue.Elem()
		}
		if idValue.Kind() == reflect.String && idValue.String() != "" {
			ids[idValue.String()] = true
		}
	}
	return ids
}
