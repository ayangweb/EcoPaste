//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/core"
)

var (
	accessibilityCheckOnce sync.Once
	axIsProcessTrusted     func() bool
	permissionGrants       = permissionCache{state: PermissionState{
		Accessibility: core.PermissionUnknown, FullDiskAccess: core.PermissionUnknown,
	}}
)

// PermissionState is one coherent snapshot of the permissions used by EcoPaste.
// Unknown must remain distinct from a refusal when macOS cannot tell the status.
type PermissionState struct {
	Accessibility  core.PermissionStatus
	FullDiskAccess core.PermissionStatus
}

type permissionCache struct {
	mu    sync.RWMutex
	state PermissionState
}

func (c *permissionCache) current() PermissionState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

func (c *permissionCache) update(state PermissionState) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == state {
		return false
	}
	c.state = state
	return true
}

// PermissionStatuses returns the last snapshot checked through NSGo.
func PermissionStatuses() PermissionState {
	return permissionGrants.current()
}

// SetPermissionState publishes the application coordinator's NSGo results.
func SetPermissionState(state PermissionState) bool {
	if !permissionGrants.update(state) {
		return false
	}
	onMain(refreshOpenPermissionLabels)
	return true
}

// AccessibilityGranted checks immediately before a synchronous paste action.
// NSGo's asynchronous status API cannot guard the subsequent CGEventPost calls
// against a grant revoked since the last application activation.
func AccessibilityGranted() bool {
	accessibilityCheckOnce.Do(func() {
		services, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
			purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return
		}
		address, err := purego.Dlsym(services, "AXIsProcessTrusted")
		if err == nil {
			purego.RegisterFunc(&axIsProcessTrusted, address)
		}
	})
	return axIsProcessTrusted != nil && axIsProcessTrusted()
}

// FullDiskAccessGranted reports the capability NSGo last observed. macOS has no
// authoritative public Full Disk Access query; unknown never authorizes a read.
func FullDiskAccessGranted() bool {
	return PermissionStatuses().FullDiskAccess.Allowed()
}
