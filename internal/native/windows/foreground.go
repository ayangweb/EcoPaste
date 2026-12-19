//go:build windows

package windows

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	getForegroundWindow       = user32.NewProc("GetForegroundWindow")
	getWindowThreadProcessID  = user32.NewProc("GetWindowThreadProcessId")
	openProcess               = kernel32.NewProc("OpenProcess")
	closeHandle               = kernel32.NewProc("CloseHandle")
	queryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")

	processPathBuffers = sync.Pool{New: func() any {
		return new([syscall.MAX_LONG_PATH]uint16)
	}}
)

const processQueryLimitedInformation = 0x1000

// ForegroundApp identifies the process owning the foreground window. The
// executable path is the stable ID and the file name without extension is
// the display name.
func ForegroundApp() (id, name string) {
	hwnd, _, _ := getForegroundWindow.Call()
	if hwnd == 0 {
		return "", ""
	}
	var pid uint32
	getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	id = processImagePath(pid)
	if id == "" {
		return "", ""
	}
	return id, appDisplayName(id)
}

func processImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	handle, _, _ := openProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return ""
	}
	defer closeHandle.Call(handle)
	buf := processPathBuffers.Get().(*[syscall.MAX_LONG_PATH]uint16)
	defer processPathBuffers.Put(buf)
	size := uint32(len(buf))
	if ok, _, _ := queryFullProcessImageName.Call(handle, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); ok == 0 || size == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}

func appDisplayName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}
