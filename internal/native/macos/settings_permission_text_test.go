//go:build darwin

package macos

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestPermissionText(t *testing.T) {
	for status, want := range map[core.PermissionStatus]string{
		core.PermissionGranted:     "已授权",
		core.PermissionDenied:      "未授权",
		core.PermissionUnknown:     "无法确认",
		core.PermissionUnavailable: "不可用",
		core.PermissionNotAsked:    "未请求",
		core.PermissionLimited:     "部分授权",
		core.PermissionNotGated:    "无需授权",
	} {
		if got := permissionText(status); got != want {
			t.Errorf("permissionText(%v) = %q, want %q", status, got, want)
		}
	}
}
