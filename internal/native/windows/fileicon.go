//go:build windows

package windows

import (
	"strings"
	"syscall"
	"unsafe"
)

var shGetFileInfoW = shell32.NewProc("SHGetFileInfoW")

const (
	fileIconPixels = 32
	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000
	maxPathChars   = 260
)

// shFileInfo mirrors SHFILEINFOW. Keeping the display and type names makes
// the struct exactly the size the shell API expects to write.
type shFileInfo struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [maxPathChars]uint16
	szTypeName    [80]uint16
}

// FileIconPNG returns the shell's large icon for a live file or folder as a
// 32x32 straight-alpha PNG. It returns nil when the path has no usable icon.
func FileIconPNG(path string) []byte {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	var info shFileInfo
	result, _, _ := shGetFileInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
		shgfiIcon|shgfiLargeIcon,
	)
	if result == 0 || info.hIcon == 0 {
		return nil
	}
	defer destroyIcon.Call(info.hIcon)
	return iconHandlePNG(info.hIcon, fileIconPixels)
}
