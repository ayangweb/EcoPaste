package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type hotKeyBinding struct {
	id     string
	key    string
	handle *desktop.HotKey
}

func (k *hotKeySet) register(request *hotKeyRequest) {
	if err := request.ctx.Err(); err != nil {
		request.done(err)
		return
	}
	if k.closed {
		request.done(context.Canceled)
		return
	}
	k.cancelPending(context.Canceled)
	k.release()
	k.applyStored()
	k.pending = request
	var owner *core.Scope
	k.app.Run(func() { owner = k.app.Child() })
	k.owner = owner
	owner.Run(func() {
		bindings := make([]hotKeyBinding, 0, 2)
		for _, binding := range []struct {
			id, key string
			action  func()
		}{
			{"openClipboard", k.openClipboard, k.togglePanel},
			{"openPreference", k.openPreference, k.openSettings},
		} {
			if binding.key == "" || binding.action == nil {
				continue
			}
			handle := desktop.RegisterHotKey(owner, registrationShortcut(binding.key), k.action(owner, binding.action))
			bindings = append(bindings, hotKeyBinding{id: binding.id, key: binding.key, handle: handle})
		}
		owner.Effect(func() {
			if _, pending := hotKeyResult(bindings, request.changed); pending {
				return
			}
			// Finish under the app owner so releasing a paused registration never
			// disposes the effect while it is still running.
			k.app.Post(func() { k.registrationFinished(owner, request, bindings) })
		})
	})
}

// A hotkey owns only its registration. Windows and their subscriptions belong
// to the app even when a shortcut opened them immediately before recording.
func (k *hotKeySet) action(owner *core.Scope, action func()) func() {
	return func() {
		if !k.closed && !k.suspended && k.owner == owner {
			k.app.Run(action)
		}
	}
}

func (k *hotKeySet) registrationFinished(owner *core.Scope, request *hotKeyRequest, bindings []hotKeyBinding) {
	if k.pending != request || k.owner != owner {
		return
	}
	err, pending := hotKeyResult(bindings, request.changed)
	if pending {
		return
	}
	if canceled := request.ctx.Err(); canceled != nil {
		err = canceled
		k.release()
	}
	k.pending = nil
	if k.suspended {
		k.release()
	}
	request.done(err)
}

func hotKeyResult(bindings []hotKeyBinding, changed string) (error, bool) {
	var result error
	pending := false
	for _, binding := range bindings {
		state := binding.handle.State()
		pending = pending || state == desktop.HotKeyPending
		if result != nil || changed != "" && binding.id != changed {
			continue
		}
		switch state {
		case desktop.HotKeyTaken:
			result = fmt.Errorf(i18n.T(i18n.ShortcutOccupied), binding.key)
		case desktop.HotKeyUnsupported:
			result = fmt.Errorf(i18n.T(i18n.ShortcutRegister), binding.key)
		}
	}
	return result, pending
}

// NSGo already normalizes modifiers; its key vocabulary uses direction names
// while the current settings contract uses Arrow names.
func registrationShortcut(value string) string {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(value, " ", "")), "+")
	last := len(parts) - 1
	switch parts[last] {
	case "arrowup":
		parts[last] = "up"
	case "arrowdown":
		parts[last] = "down"
	case "arrowleft":
		parts[last] = "left"
	case "arrowright":
		parts[last] = "right"
	case "esc":
		parts[last] = "escape"
	}
	return strings.Join(parts, "+")
}
