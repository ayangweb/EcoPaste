//go:build windows

package desktopapp

import "github.com/ayangweb/EcoPaste/internal/storage"

type windowsPathBox = dataPathBox

func newWindowsPathBox(paths *storage.Paths) *windowsPathBox {
	return newDataPathBox(paths)
}
