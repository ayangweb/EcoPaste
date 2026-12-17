//go:build windows

package windows

import (
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// AppInfo is one running desktop application discovered from its top-level
// windows. ID is the executable path, matching clipboard source app IDs.
type AppInfo struct {
	ID   string
	Name string
}

var (
	enumWindows          = user32.NewProc("EnumWindows")
	isWindowVisible      = user32.NewProc("IsWindowVisible")
	getWindow            = user32.NewProc("GetWindow")
	getWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")

	enumWindowsCallback = syscall.NewCallback(collectRunningAppWindow)

	runningAppsMu      sync.Mutex
	runningAppsWindows []AppInfo
	runningAppsSeen    map[string]struct{}
)

// RunningApps lists applications that currently own a visible, titled
// top-level window, de-duplicated by executable path and sorted by name.
func RunningApps() []AppInfo {
	runningAppsMu.Lock()
	runningAppsWindows = runningAppsWindows[:0]
	runningAppsSeen = make(map[string]struct{})
	enumWindows.Call(enumWindowsCallback, 0)
	out := append([]AppInfo(nil), runningAppsWindows...)
	runningAppsSeen = nil
	runningAppsMu.Unlock()

	sort.SliceStable(out, func(i, j int) bool {
		left := strings.ToLower(out[i].Name)
		right := strings.ToLower(out[j].Name)
		if left == right {
			return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
		}
		return left < right
	})
	return out
}

func collectRunningAppWindow(hwnd, _ uintptr) uintptr {
	if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	// Owned windows are dialogs or popups of another application window.
	if owner, _, _ := getWindow.Call(hwnd, 4); owner != 0 {
		return 1
	}
	if length, _, _ := getWindowTextLengthW.Call(hwnd); length == 0 {
		return 1
	}
	var pid uint32
	getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	path := processImagePath(pid)
	if path == "" {
		return 1
	}
	key := strings.ToLower(path)
	if _, seen := runningAppsSeen[key]; seen {
		return 1
	}
	runningAppsSeen[key] = struct{}{}
	runningAppsWindows = append(runningAppsWindows, AppInfo{ID: path, Name: appDisplayName(path)})
	return 1
}
