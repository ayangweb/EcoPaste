//go:build darwin

package macos

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const permissionResetTimeout = 10 * time.Second

// ResetPermission clears only the requested service for the current app's bundle.
// It blocks until tccutil exits, so callers must keep it off the AppKit thread.
func ResetPermission(ctx context.Context, permission core.Permission, bundleID string) error {
	return resetPermission(ctx, permission, bundleID, func(ctx context.Context, path string, args ...string) error {
		return exec.CommandContext(ctx, path, args...).Run()
	})
}

func resetPermission(ctx context.Context, permission core.Permission, bundleID string,
	run func(context.Context, string, ...string) error) error {
	var service string
	switch permission {
	case core.PermissionAccessibility:
		service = "Accessibility"
	case core.PermissionFullDiskAccess:
		service = "SystemPolicyAllFiles"
	default:
		return fmt.Errorf("reset permission: unsupported service %q", permission)
	}
	if !validPermissionBundleID(bundleID) {
		return fmt.Errorf("reset permission: invalid bundle identifier")
	}
	ctx, cancel := context.WithTimeout(ctx, permissionResetTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("reset %s permission: %w", service, err)
	}
	if err := run(ctx, "/usr/bin/tccutil", "reset", service, bundleID); err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			err = contextErr
		}
		return fmt.Errorf("reset %s permission: %w", service, err)
	}
	return nil
}

func validPermissionBundleID(bundleID string) bool {
	parts := strings.Split(bundleID, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || part[0] == '-' {
			return false
		}
		for _, char := range part {
			if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' {
				continue
			}
			return false
		}
	}
	return true
}
