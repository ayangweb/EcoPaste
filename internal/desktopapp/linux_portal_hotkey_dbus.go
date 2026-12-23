//go:build linux

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/nsgo-dev/nsgo/core"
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

func (c *portalHotKeysClient) ensureConnLocked() (*dbus.Conn, error) {
	if c.conn != nil && c.conn.Connected() {
		return c.conn, nil
	}
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		return nil, err
	}
	if err = conn.Auth(nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err = conn.Hello(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err = conn.AddMatchSignal(dbus.WithMatchInterface(portalRequestIface), dbus.WithMatchMember("Response")); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err = conn.AddMatchSignal(dbus.WithMatchInterface(portalGlobalShortcutsIface), dbus.WithMatchMember("Activated")); err != nil {
		_ = conn.Close()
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
	timedOut := ctx.Err() != nil
	cancel()
	if err != nil {
		if timedOut {
			// The portal may still complete a request whose reply timed out.
			c.reapLateCreateSession(conn, reqPath, waiter)
			return "", err
		}
		c.removeResponseWaiter(reqPath)
		return "", err
	}
	response, err := c.awaitResponse(reg, waiter, portalCreateSessionTimeout)
	if err != nil {
		c.reapLateCreateSession(conn, reqPath, waiter)
		return "", err
	}
	c.removeResponseWaiter(reqPath)
	if response.code != 0 {
		return "", fmt.Errorf("GlobalShortcuts CreateSession returned code %d", response.code)
	}
	session := portalVariantString(response.results["session_handle"])
	if session == "" {
		return "", errors.New("GlobalShortcuts CreateSession returned no session handle")
	}
	return dbus.ObjectPath(session), nil
}

// reapLateCreateSession waits briefly for a response to an abandoned
// CreateSession request and closes the session it created so canceled or
// timed-out registrations do not leak portal sessions.
func (c *portalHotKeysClient) reapLateCreateSession(conn *dbus.Conn, reqPath dbus.ObjectPath, waiter <-chan portalResponse) {
	timer := time.NewTimer(portalCreateSessionTimeout)
	defer timer.Stop()
	select {
	case response := <-waiter:
		if response.code != 0 {
			break
		}
		session := portalVariantString(response.results["session_handle"])
		if session != "" {
			c.discardSession(conn, 0, dbus.ObjectPath(session))
		}
	case <-timer.C:
	}
	c.removeResponseWaiter(reqPath)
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
			token := portalActivatedToken(signal.Body)
			c.lifecycle.Lock()
			activation, ok := c.activations[session][id]
			c.lifecycle.Unlock()
			if !ok || activation.action == nil {
				continue
			}
			if activation.app != nil {
				activation.app.Post(func() { activation.action(token) })
			} else {
				go activation.action(token)
			}
		}
	}
}

// portalActivatedToken reads the optional activation_token in the
// GlobalShortcuts Activated options dictionary. Wayland compositors attach it
// so the app can raise and focus the window it opens for the shortcut.
func portalActivatedToken(body []any) string {
	if len(body) < 4 {
		return ""
	}
	switch options := body[3].(type) {
	case map[string]dbus.Variant:
		if value, ok := options["activation_token"]; ok {
			return portalVariantString(value)
		}
	case map[string]any:
		if value, ok := options["activation_token"]; ok {
			if variant, ok := value.(dbus.Variant); ok {
				return portalVariantString(variant)
			}
			if text, ok := value.(string); ok {
				return text
			}
		}
	}
	return ""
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
	for id, unbound := range portalShortcutIDs(results) {
		if !unbound {
			ids[id] = true
		}
	}
	return ids
}

func portalUnboundShortcutIDs(results map[string]dbus.Variant) map[string]bool {
	ids := map[string]bool{}
	for id, unbound := range portalShortcutIDs(results) {
		if unbound {
			ids[id] = true
		}
	}
	return ids
}

func portalShortcutIDs(results map[string]dbus.Variant) map[string]bool {
	unboundIDs := map[string]bool{}
	value, ok := results["shortcuts"]
	if !ok {
		return unboundIDs
	}
	raw := reflect.ValueOf(value.Value())
	if !raw.IsValid() || raw.Kind() != reflect.Slice {
		return unboundIDs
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
			unbound := entry.Len() > 1 && portalShortcutTriggerUnbound(entry.Index(1))
			unboundIDs[idValue.String()] = unbound
		}
	}
	return unboundIDs
}

// KDE keeps denied or previously unassigned shortcuts as returning bindings
// with an empty trigger_description; treat them as unavailable so the UI does
// not report shortcuts that have no active key combination.
func portalShortcutTriggerUnbound(value reflect.Value) bool {
	for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) {
		value = value.Elem()
	}
	if !value.IsValid() || value.Kind() != reflect.Map || value.Type().Key().Kind() != reflect.String {
		return false
	}
	trigger := value.MapIndex(reflect.ValueOf("trigger_description").Convert(value.Type().Key()))
	if !trigger.IsValid() {
		return false
	}
	for trigger.Kind() == reflect.Interface || trigger.Kind() == reflect.Pointer {
		trigger = trigger.Elem()
	}
	if !trigger.IsValid() || !trigger.CanInterface() {
		return false
	}
	if variant, ok := trigger.Interface().(dbus.Variant); ok {
		for {
			switch inner := variant.Value().(type) {
			case dbus.Variant:
				variant = inner
			case string:
				return inner == ""
			default:
				return false
			}
		}
	}
	text, ok := trigger.Interface().(string)
	return ok && text == ""
}
