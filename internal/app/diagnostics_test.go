package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func TestDiagnosticReportIsStructuredAndPathFree(t *testing.T) {
	config := settings.Default()
	config.Appearance.Language = settings.LanguageAuto
	config.Appearance.Theme = settings.ThemeDark
	config.Clipboard.Capture.MaxTextMB = 8
	config.Clipboard.Capture.MaxImageMB = 64
	config.Clipboard.Content.AutoPaste = settings.AutoPasteSingleClickPaste
	config.Clipboard.Content.CopyPlain = true
	config.Clipboard.Sensitive.Handling = settings.SecretHandlingSkip
	config.Clipboard.History = settings.History{
		Retention: settings.Retention{Value: 3, Unit: settings.RetentionDays},
		MaxCount:  500,
	}
	stats := database.Stats{SchemaVersion: 2, Total: 12, Text: 7, Image: 3, Files: 2}
	report := newDiagnosticReport(diagnosticInput{
		app:         core.AppInfo{Version: "2.0.0", Build: "42", Development: false},
		system:      macos.SystemVersion{Version: "26.1", Build: "25B78"},
		arch:        "arm64",
		permissions: macos.PermissionState{Accessibility: core.PermissionGranted, FullDiskAccess: core.PermissionDenied},
		config:      &config,
		environment: "prod",
		location:    "custom",
		history:     &stats,
		generatedAt: time.Date(2026, 12, 14, 10, 30, 0, 0, time.FixedZone("CST", 8*3600)),
	})

	if !strings.HasSuffix(report, "\n") {
		t.Fatal("report does not end with a newline")
	}
	if strings.Contains(report, "/") {
		t.Fatalf("report contains a file path: %s", report)
	}
	root := decodeDiagnosticReport(t, report)
	wantSections := []string{"generatedAt", "app", "system", "permissions", "settings", "storage", "history"}
	if len(root) != len(wantSections) {
		t.Fatalf("report sections = %v, want %v", root, wantSections)
	}
	for _, key := range wantSections {
		if _, ok := root[key]; !ok {
			t.Errorf("report is missing %q", key)
		}
	}
	if root["generatedAt"] != "2026-12-14T10:30:00+08:00" {
		t.Errorf("generatedAt = %v", root["generatedAt"])
	}

	app := diagnosticSection(t, root, "app")
	if app["version"] != "2.0.0" || app["build"] != "42" || app["development"] != false {
		t.Errorf("app = %v", app)
	}
	system := diagnosticSection(t, root, "system")
	if system["os"] != "macOS" || system["version"] != "26.1" || system["build"] != "25B78" || system["arch"] != "arm64" {
		t.Errorf("system = %v", system)
	}
	permissions := diagnosticSection(t, root, "permissions")
	if permissions["accessibility"] != "granted" || permissions["fullDiskAccess"] != "denied" {
		t.Errorf("permissions = %v", permissions)
	}
	settingsSection := diagnosticSection(t, root, "settings")
	if settingsSection["available"] != true || settingsSection["language"] != "auto" || settingsSection["theme"] != "dark" {
		t.Errorf("settings = %v", settingsSection)
	}
	if settingsSection["maxTextMB"] != float64(8) || settingsSection["maxImageMB"] != float64(64) {
		t.Errorf("capture limits = %v", settingsSection)
	}
	if settingsSection["autoPaste"] != "singleClickPaste" || settingsSection["copyPlain"] != true ||
		settingsSection["secretHandling"] != "skip" || settingsSection["retention"] != "3d" ||
		settingsSection["maxCount"] != float64(500) {
		t.Errorf("clipboard settings = %v", settingsSection)
	}
	order, ok := settingsSection["captureOrder"].([]any)
	if !ok || len(order) != 5 || order[0] != "files" || order[4] != "text" {
		t.Errorf("capture order = %v", settingsSection["captureOrder"])
	}
	storageSection := diagnosticSection(t, root, "storage")
	if storageSection["environment"] != "prod" || storageSection["location"] != "custom" {
		t.Errorf("storage = %v", storageSection)
	}
	history := diagnosticSection(t, root, "history")
	if history["available"] != true || history["schemaVersion"] != float64(2) ||
		history["total"] != float64(12) || history["text"] != float64(7) ||
		history["image"] != float64(3) || history["files"] != float64(2) {
		t.Errorf("history = %v", history)
	}
}

func TestDiagnosticReportKeepsTimestampOffset(t *testing.T) {
	cases := []struct {
		name string
		at   time.Time
		want string
	}{
		{
			name: "east",
			at:   time.Date(2026, 12, 14, 20, 41, 38, 0, time.FixedZone("CST", 8*3600)),
			want: "2026-12-14T20:41:38+08:00",
		},
		{
			name: "west",
			at:   time.Date(2026, 12, 14, 7, 41, 38, 0, time.FixedZone("EST", -5*3600)),
			want: "2026-12-14T07:41:38-05:00",
		},
		{
			name: "utc",
			at:   time.Date(2026, 12, 14, 12, 41, 38, 0, time.UTC),
			want: "2026-12-14T12:41:38Z",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := decodeDiagnosticReport(t, newDiagnosticReport(diagnosticInput{generatedAt: tc.at}))
			if root["generatedAt"] != tc.want {
				t.Errorf("generatedAt = %v, want %q", root["generatedAt"], tc.want)
			}
		})
	}
}

func TestDiagnosticReportMarksUnavailableSections(t *testing.T) {
	report := newDiagnosticReport(diagnosticInput{
		system:      macos.SystemVersion{},
		arch:        "arm64",
		permissions: macos.PermissionState{},
		generatedAt: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC),
	})
	root := decodeDiagnosticReport(t, report)
	app := diagnosticSection(t, root, "app")
	if app["version"] != "development" || app["development"] != true {
		t.Errorf("development app = %v", app)
	}
	if _, ok := app["build"]; ok {
		t.Errorf("empty build was not omitted: %v", app)
	}
	system := diagnosticSection(t, root, "system")
	if system["version"] != "unknown" {
		t.Errorf("unknown system version = %v", system)
	}
	settingsSection := diagnosticSection(t, root, "settings")
	if settingsSection["available"] != false {
		t.Errorf("settings availability = %v", settingsSection)
	}
	history := diagnosticSection(t, root, "history")
	if history["available"] != false || history["schemaVersion"] != float64(0) {
		t.Errorf("history availability = %v", history)
	}
	storageSection := diagnosticSection(t, root, "storage")
	if storageSection["environment"] != "unknown" || storageSection["location"] != "unknown" {
		t.Errorf("storage fallback = %v", storageSection)
	}
}

func TestDiagnosticPermissionValues(t *testing.T) {
	for status, want := range map[core.PermissionStatus]string{
		core.PermissionGranted:     "granted",
		core.PermissionDenied:      "denied",
		core.PermissionNotAsked:    "notAsked",
		core.PermissionLimited:     "limited",
		core.PermissionUnavailable: "unavailable",
		core.PermissionNotGated:    "notRequired",
		core.PermissionUnknown:     "unknown",
	} {
		if got := diagnosticPermission(status); got != want {
			t.Errorf("diagnosticPermission(%v) = %q, want %q", status, got, want)
		}
	}
}

func TestDiagnosticArch(t *testing.T) {
	for arch, want := range map[string]string{
		"arm64": "arm64",
		"amd64": "x86_64",
		"":      "unknown",
	} {
		if got := diagnosticArch(arch); got != want {
			t.Errorf("diagnosticArch(%q) = %q, want %q", arch, got, want)
		}
	}
}

func TestDataLocationClassifiesWithoutExposingPaths(t *testing.T) {
	if got := dataLocation(nil); got != "unknown" {
		t.Errorf("nil paths = %q", got)
	}
	if got := dataLocation(&storage.Paths{Root: "/tmp/data", Bootstrap: "/tmp/data"}); got != "default" {
		t.Errorf("default location = %q", got)
	}
	if got := dataLocation(&storage.Paths{Root: "/tmp/custom", Bootstrap: "/tmp/data"}); got != "custom" {
		t.Errorf("custom location = %q", got)
	}
}

func decodeDiagnosticReport(t *testing.T, report string) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal([]byte(report), &root); err != nil {
		t.Fatalf("decode report: %v\n%s", err, report)
	}
	return root
}

func diagnosticSection(t *testing.T, root map[string]any, key string) map[string]any {
	t.Helper()
	section, ok := root[key].(map[string]any)
	if !ok {
		t.Fatalf("report section %q = %v", key, root[key])
	}
	return section
}
