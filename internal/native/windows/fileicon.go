//go:build windows

package windows

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	shGetFileInfoW = shell32.NewProc("SHGetFileInfoW")
	shGetImageList = shell32.NewProc("SHGetImageList")
)

const (
	fileIconPixels       = 256
	fileIconLegacyPixels = 32
	shgfiIcon            = 0x000000100
	shgfiLargeIcon       = 0x000000000
	shgfiSysIconIndex    = 0x000004000
	shilJumbo            = 0x4
	ildTransparent       = 0x1
	maxPathChars         = 260
	imageListRelease     = 2
	imageListGetIcon     = 10
)

// iidIImageList is IID_IImageList {46EB5926-582E-4017-9FDF-E8998DAA0950}.
var iidIImageList = syscall.GUID{
	Data1: 0x46EB5926,
	Data2: 0x582E,
	Data3: 0x4017,
	Data4: [8]byte{0x9F, 0xDF, 0xE8, 0x99, 0x8D, 0xAA, 0x09, 0x50},
}

// shFileInfo mirrors SHFILEINFOW. Keeping the display and type names makes
// the struct exactly the size the shell API expects to write.
type shFileInfo struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [maxPathChars]uint16
	szTypeName    [80]uint16
}

// FileIconPNG returns the shell's jumbo icon for a live file or folder as a
// 256x256 straight-alpha PNG so high-DPI previews do not upscale a 32px large
// icon. It falls back to the classic 32x32 large icon when the jumbo image
// list is unavailable, and returns nil when the path has no usable icon.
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
		shgfiSysIconIndex,
	)
	if result != 0 {
		if hIcon := imageListIcon(info.iIcon, shilJumbo); hIcon != 0 {
			defer destroyIcon.Call(hIcon)
			if data := iconHandlePNG(hIcon, fileIconPixels); data != nil {
				return data
			}
		}
	}
	return legacyFileIconPNG(pathPtr)
}

func legacyFileIconPNG(pathPtr *uint16) []byte {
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
	return iconHandlePNG(info.hIcon, fileIconLegacyPixels)
}

func imageListIcon(index int32, listType uintptr) uintptr {
	var list unsafe.Pointer
	hr, _, _ := shGetImageList.Call(
		listType,
		uintptr(unsafe.Pointer(&iidIImageList)),
		uintptr(unsafe.Pointer(&list)),
	)
	if hr != 0 || list == nil {
		return 0
	}
	defer comCall(list, imageListRelease)
	var hIcon uintptr
	hr = comCall(list, imageListGetIcon, uintptr(index), ildTransparent, uintptr(unsafe.Pointer(&hIcon)))
	if hr != 0 {
		return 0
	}
	return hIcon
}

func comCall(object unsafe.Pointer, method int, args ...uintptr) uintptr {
	vtable := *(*unsafe.Pointer)(object)
	proc := *(*uintptr)(unsafe.Add(vtable, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	call := append([]uintptr{uintptr(object)}, args...)
	result, _, _ := syscall.SyscallN(proc, call...)
	return result
}
