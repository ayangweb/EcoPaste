package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/itemshortcut"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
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
		if k.db != nil && k.onItem != nil {
			if items, err := k.db.ItemShortcuts(request.ctx); err != nil {
				slog.Error("load item shortcuts", "module", "app.hotkey", "error", err)
			} else {
				for _, item := range items {
					if item.Shortcut == "" {
						continue
					}
					id := item.ID
					action := func() {
						if k.onItem != nil {
							k.onItem(id)
						}
					}
					handle := desktop.RegisterHotKey(owner, registrationShortcut(item.Shortcut), k.action(owner, action))
					bindings = append(bindings, hotKeyBinding{id: itemshortcut.BindingID(id), key: item.Shortcut, handle: handle})
				}
			}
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
	logItemHotKeyErrors(bindings, request.changed)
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
		if result != nil {
			continue
		}
		if changed == "" {
			// A full reload checks the application shortcuts. Per-item
			// shortcuts are independent; their failures are logged below and
			// never block saving unrelated settings.
			if strings.HasPrefix(binding.id, "item:") {
				continue
			}
		} else if binding.id != changed {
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

func logItemHotKeyErrors(bindings []hotKeyBinding, changed string) {
	if changed != "" {
		return
	}
	for _, binding := range bindings {
		if !strings.HasPrefix(binding.id, "item:") {
			continue
		}
		switch binding.handle.State() {
		case desktop.HotKeyTaken, desktop.HotKeyUnsupported:
			slog.Warn("register item shortcut", "module", "app.hotkey",
				"id", binding.id, "key", binding.key, "state", binding.handle.State())
		}
	}
}

// NSGo already normalizes modifiers; its key vocabulary uses direction names
// while the current settings contract uses Arrow names.
func registrationShortcut(value string) string {
	return shortcut.NSGoKey(value)
}
