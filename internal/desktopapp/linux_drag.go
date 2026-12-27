//go:build linux

package desktopapp

import "context"

// DragFiles resolves what a Linux row drag carries; NSGo's GTK drag source
// publishes the returned paths to file managers and other apps.
func (h *linuxHistory) DragFiles(ctx context.Context, id string) ([]string, error) {
	return h.drag.resolve(ctx, id, h.findEntry, h.images)
}
