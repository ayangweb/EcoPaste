//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
)

func TestFormatDiagnosticReport(t *testing.T) {
	got := formatDiagnosticReport("EcoPaste 2.0.0", "macOS Version 26.1 (Build 25B78)",
		"/tmp/ecopaste", core.PermissionGranted, core.PermissionDenied)
	want := "EcoPaste 2.0.0\nmacOS Version 26.1 (Build 25B78)\n数据目录：/tmp/ecopaste\n辅助功能：已授权\n完全磁盘访问：未授权"
	if got != want {
		t.Fatalf("report = %q, want %q", got, want)
	}
}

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

func TestFormatDiagnosticReportInEnglish(t *testing.T) {
	i18n.SetLanguage("en-US")
	t.Cleanup(func() { i18n.SetLanguage("zh-CN") })

	got := formatDiagnosticReport("EcoPaste 2.0.0", "macOS Version 26.1",
		"/tmp/ecopaste", core.PermissionGranted, core.PermissionDenied)
	want := "EcoPaste 2.0.0\nmacOS Version 26.1\nData Folder: /tmp/ecopaste\nAccessibility: Granted\nFull Disk Access: Not Granted"
	if got != want {
		t.Fatalf("report = %q, want %q", got, want)
	}
}
