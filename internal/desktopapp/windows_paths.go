//go:build windows

package desktopapp

import (
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

// windowsPathBox publishes the current data root to closures and settings
// reads while a data-root move swaps the underlying paths atomically.
type windowsPathBox struct {
	value atomic.Pointer[storage.Paths]
}

func newWindowsPathBox(paths *storage.Paths) *windowsPathBox {
	box := &windowsPathBox{}
	box.Store(paths)
	return box
}

func (b *windowsPathBox) Load() *storage.Paths {
	if b == nil {
		return nil
	}
	return b.value.Load()
}

func (b *windowsPathBox) Store(paths *storage.Paths) {
	if b != nil && paths != nil {
		b.value.Store(paths)
	}
}
