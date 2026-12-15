package app

import (
	"context"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

func newPermissionReset(cx *core.Scope, reset func(context.Context, core.Permission, string) error) func(core.Permission, func(error)) func() {
	parent, bundleID := cx.Context(), core.App().ID
	var running sync.Mutex
	return func(permission core.Permission, done func(error)) func() {
		ctx, cancel := context.WithCancel(parent)
		go func() {
			defer cancel()
			// Wait for a replaced tccutil process to exit before the next reset,
			// so it cannot revoke a grant from the new authorization flow.
			running.Lock()
			err := ctx.Err()
			if err == nil {
				err = reset(ctx, permission, bundleID)
			}
			running.Unlock()
			cx.Post(func() { done(err) })
		}()
		return cancel
	}
}
