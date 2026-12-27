//go:build windows

package windows

import (
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

type osVersionInfo struct {
	Size       uint32
	Major      uint32
	Minor      uint32
	Build      uint32
	PlatformID uint32
	CSDVersion [128]uint16
}

var (
	ntdll         = syscall.NewLazyDLL("ntdll.dll")
	rtlGetVersion = ntdll.NewProc("RtlGetVersion")
)

// SystemVersion returns the running Windows version and build number without
// manifest shims, so diagnostics report the real OS release.
func SystemVersion() (version, build string) {
	info := osVersionInfo{Size: uint32(unsafe.Sizeof(osVersionInfo{}))}
	status, _, _ := rtlGetVersion.Call(uintptr(unsafe.Pointer(&info)))
	if status != 0 {
		return "", ""
	}
	return fmt.Sprintf("%d.%d", info.Major, info.Minor), strconv.FormatUint(uint64(info.Build), 10)
}
