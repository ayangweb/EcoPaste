//go:build windows

package desktopapp

import (
	"strconv"
	"strings"
)

const (
	adminTaskArgument        = "--ecopaste-admin-task"
	adminRestartArgument     = "--ecopaste-admin-restart"
	showSettingsArgument     = "--ecopaste-show-settings"
	enableAdminArgPrefix     = "--ecopaste-enable-admin="
	standardRestartArgPrefix = "--ecopaste-standard-restarted="
	nsgoLoginArgument        = "--nsgo-launched-at-login"
	legacyLoginArgument      = "--auto-launch"
)

type windowsStartupOptions struct {
	EnableAdminFromPID       uint32
	StandardRestartedFromPID uint32
	ShowSettings             bool
	AdminTaskLaunch          bool
	AdminRestartLaunch       bool
	LoginLaunch              bool
}

func parseWindowsStartupArgs(args []string) windowsStartupOptions {
	var options windowsStartupOptions
	for _, arg := range args {
		switch {
		case arg == adminTaskArgument:
			options.AdminTaskLaunch = true
		case arg == adminRestartArgument:
			options.AdminRestartLaunch = true
		case arg == showSettingsArgument:
			options.ShowSettings = true
		case arg == nsgoLoginArgument || arg == strings.TrimPrefix(nsgoLoginArgument, "-"),
			arg == legacyLoginArgument || arg == strings.TrimPrefix(legacyLoginArgument, "-"):
			options.LoginLaunch = true
		case strings.HasPrefix(arg, enableAdminArgPrefix):
			if pid, ok := parseWindowsPID(strings.TrimPrefix(arg, enableAdminArgPrefix)); ok {
				options.EnableAdminFromPID = pid
			}
		case strings.HasPrefix(arg, standardRestartArgPrefix):
			if pid, ok := parseWindowsPID(strings.TrimPrefix(arg, standardRestartArgPrefix)); ok {
				options.StandardRestartedFromPID = pid
			}
		}
	}
	return options
}

func parseWindowsPID(value string) (uint32, bool) {
	pid, err := strconv.ParseUint(value, 10, 32)
	if err != nil || pid == 0 {
		return 0, false
	}
	return uint32(pid), true
}

func (o windowsStartupOptions) waitPID() uint32 {
	if o.EnableAdminFromPID != 0 {
		return o.EnableAdminFromPID
	}
	return o.StandardRestartedFromPID
}
