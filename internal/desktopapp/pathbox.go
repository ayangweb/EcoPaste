package desktopapp

import (
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

// dataPathBox publishes the current data root to closures and settings reads
// while a data-root move swaps the underlying paths atomically.
type dataPathBox struct {
	value atomic.Pointer[storage.Paths]
}

func newDataPathBox(paths *storage.Paths) *dataPathBox {
	box := &dataPathBox{}
	box.Store(paths)
	return box
}

func (b *dataPathBox) Load() *storage.Paths {
	if b == nil {
		return nil
	}
	return b.value.Load()
}

func (b *dataPathBox) Store(paths *storage.Paths) {
	if b != nil && paths != nil {
		b.value.Store(paths)
	}
}
