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
	runningAppsPids    map[uint32]struct{}
)

// RunningApps lists applications that currently own a visible, titled
// top-level window, de-duplicated by executable path and sorted by name.
func RunningApps() []AppInfo {
	runningAppsMu.Lock()
	runningAppsWindows = runningAppsWindows[:0]
	runningAppsSeen = make(map[string]struct{})
	runningAppsPids = make(map[uint32]struct{})
	enumWindows.Call(enumWindowsCallback, 0)
	out := append([]AppInfo(nil), runningAppsWindows...)
	runningAppsSeen = nil
	runningAppsPids = nil
	runningAppsMu.Unlock()

	type keyedApp struct {
		AppInfo
		nameKey string
		idKey   string
	}
	keyed := make([]keyedApp, len(out))
	for i, app := range out {
		keyed[i] = keyedApp{AppInfo: app, nameKey: strings.ToLower(app.Name), idKey: strings.ToLower(app.ID)}
	}
	sort.SliceStable(keyed, func(i, j int) bool {
		if keyed[i].nameKey == keyed[j].nameKey {
			return keyed[i].idKey < keyed[j].idKey
		}
		return keyed[i].nameKey < keyed[j].nameKey
	})
	for i := range keyed {
		out[i] = keyed[i].AppInfo
	}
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
	if pid == 0 {
		return 1
	}
	if _, seen := runningAppsPids[pid]; seen {
		return 1
	}
	runningAppsPids[pid] = struct{}{}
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
