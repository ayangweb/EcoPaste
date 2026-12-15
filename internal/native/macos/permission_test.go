//go:build darwin

package macos

import (
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestPermissionCachePreservesStatuses(t *testing.T) {
	cache := permissionCache{state: PermissionState{
		Accessibility: core.PermissionUnknown, FullDiskAccess: core.PermissionUnknown,
	}}
	for _, status := range []core.PermissionStatus{
		core.PermissionGranted, core.PermissionDenied, core.PermissionUnknown,
		core.PermissionUnavailable, core.PermissionNotAsked, core.PermissionLimited,
		core.PermissionNotGated,
	} {
		state := PermissionState{Accessibility: status, FullDiskAccess: status}
		if !cache.update(state) {
			t.Errorf("change to %v was not reported", status)
		}
		for range 20 {
			if got := cache.current(); got != state {
				t.Fatalf("cached permissions = %+v, want %+v", got, state)
			}
		}
		if cache.update(state) {
			t.Errorf("unchanged %v was reported as changed", status)
		}
	}
}

func TestPermissionCacheConcurrentReadsAndUpdates(t *testing.T) {
	var cache permissionCache
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Go(func() {
			for index := range 100 {
				if worker == 0 {
					status := core.PermissionGranted
					if index%2 == 0 {
						status = core.PermissionUnknown
					}
					cache.update(PermissionState{Accessibility: status, FullDiskAccess: status})
				}
				state := cache.current()
				if state.Accessibility != state.FullDiskAccess {
					t.Error("read a partially refreshed permission state")
				}
			}
		})
	}
	workers.Wait()
}

func TestFullDiskAccessRequiresObservedCapability(t *testing.T) {
	before := PermissionStatuses()
	t.Cleanup(func() { permissionGrants.update(before) })
	for _, status := range []core.PermissionStatus{
		core.PermissionUnknown, core.PermissionUnavailable, core.PermissionDenied,
		core.PermissionNotAsked, core.PermissionGranted,
	} {
		permissionGrants.update(PermissionState{FullDiskAccess: status})
		if got, want := FullDiskAccessGranted(), status == core.PermissionGranted; got != want {
			t.Errorf("FullDiskAccessGranted(%v) = %t, want %t", status, got, want)
		}
	}
}
