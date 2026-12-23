//go:build windows

package desktopapp

import "context"

// DragFiles resolves what a Windows row drag carries.
func (h *windowsHistory) DragFiles(ctx context.Context, id string) ([]string, error) {
	return h.drag.resolve(ctx, id, h.findEntry, h.images)
}
