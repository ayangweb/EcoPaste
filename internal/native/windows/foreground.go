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
	getClassNameW             = user32.NewProc("GetClassNameW")
	openProcess               = kernel32.NewProc("OpenProcess")
	closeHandle               = kernel32.NewProc("CloseHandle")
	queryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")

	processPathBuffers = sync.Pool{New: func() any {
		return new([syscall.MAX_LONG_PATH]uint16)
	}}
)

const (
	processQueryLimitedInformation = 0x1000
	gwChild                        = 5
	gwHwndNext                     = 2
	applicationFrameHostExe        = "applicationframehost.exe"
	coreWindowClass                = "Windows.UI.Core.CoreWindow"
)

// ForegroundApp identifies the process owning the foreground window. UWP apps
// hosted by ApplicationFrameHost are attributed to the process of their
// CoreWindow child instead of the shared frame host. The executable path is
// the stable ID and the file name without extension is the display name.
func ForegroundApp() (id, name string) {
	hwnd, _, _ := getForegroundWindow.Call()
	if hwnd == 0 {
		return "", ""
	}
	id = windowProcessPath(hwnd)
	if id == "" {
		return "", ""
	}
	return id, appDisplayName(id)
}

// windowProcessPath resolves a window to its application's executable,
// unwrapping the ApplicationFrameHost process that hosts classic UWP frames.
// A frame host window without a hosted app process returns empty so callers
// never attribute activity to the shared shell host.
func windowProcessPath(hwnd uintptr) string {
	var pid uint32
	getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	path := processImagePath(pid)
	if path == "" {
		return ""
	}
	if !strings.EqualFold(filepath.Base(path), applicationFrameHostExe) {
		return path
	}
	return coreWindowProcessPath(hwnd)
}

func coreWindowProcessPath(parent uintptr) string {
	return findCoreWindowProcessPath(parent, 0)
}

func findCoreWindowProcessPath(parent uintptr, depth int) string {
	if depth > 3 {
		return ""
	}
	for child, _, _ := getWindow.Call(parent, gwChild); child != 0; child, _, _ = getWindow.Call(child, gwHwndNext) {
		var name [64]uint16
		length, _, _ := getClassNameW.Call(child, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if length == 0 {
			continue
		}
		if strings.EqualFold(syscall.UTF16ToString(name[:length]), coreWindowClass) {
			var pid uint32
			getWindowThreadProcessID.Call(child, uintptr(unsafe.Pointer(&pid)))
			if path := processImagePath(pid); path != "" && !strings.EqualFold(filepath.Base(path), applicationFrameHostExe) {
				return path
			}
		}
		if path := findCoreWindowProcessPath(child, depth+1); path != "" {
			return path
		}
	}
	return ""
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
