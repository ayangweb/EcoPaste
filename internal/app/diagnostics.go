package app

import (
	"context"
	"encoding/json"
	"runtime"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

const diagnosticQueryTimeout = 2 * time.Second

// diagnosticInput is everything the report builder needs. Storage paths are
// reduced to a location label before the report is built and never copied in.
type diagnosticInput struct {
	app         core.AppInfo
	system      macos.SystemVersion
	arch        string
	permissions macos.PermissionState
	config      *settings.Settings
	environment string
	location    string
	history     *database.Stats
	generatedAt time.Time
}

// diagnosticReport is the document copied from Settings > About. Keys are
// stable English identifiers so reports stay readable across app languages.
type diagnosticReport struct {
	GeneratedAt string                `json:"generatedAt"`
	App         diagnosticApp         `json:"app"`
	System      diagnosticSystem      `json:"system"`
	Permissions diagnosticPermissions `json:"permissions"`
	Settings    diagnosticSettings    `json:"settings"`
	Storage     diagnosticStorage     `json:"storage"`
	History     diagnosticHistory     `json:"history"`
}

type diagnosticApp struct {
	Version     string `json:"version"`
	Build       string `json:"build,omitempty"`
	Development bool   `json:"development"`
}

type diagnosticSystem struct {
	OS      string `json:"os"`
	Version string `json:"version"`
	Build   string `json:"build,omitempty"`
	Arch    string `json:"arch"`
}

type diagnosticPermissions struct {
	Accessibility  string `json:"accessibility"`
	FullDiskAccess string `json:"fullDiskAccess"`
}

type diagnosticSettings struct {
	Available      bool     `json:"available"`
	Language       string   `json:"language"`
	Theme          string   `json:"theme"`
	CaptureOrder   []string `json:"captureOrder"`
	MaxTextMB      uint32   `json:"maxTextMB"`
	MaxImageMB     uint32   `json:"maxImageMB"`
	AutoPaste      string   `json:"autoPaste"`
	CopyPlain      bool     `json:"copyPlain"`
	SecretHandling string   `json:"secretHandling"`
	Retention      string   `json:"retention"`
	MaxCount       uint32   `json:"maxCount"`
}

type diagnosticStorage struct {
	Environment string `json:"environment"`
	Location    string `json:"location"`
}

type diagnosticHistory struct {
	Available     bool  `json:"available"`
	SchemaVersion int   `json:"schemaVersion"`
	Total         int64 `json:"total"`
	Text          int64 `json:"text"`
	Image         int64 `json:"image"`
	Files         int64 `json:"files"`
}

// diagnostics builds the report copied from Settings > About. It runs off the
// UI thread because reading history counts can wait on the database.
func (w *settingsWiring) diagnostics() string {
	input := diagnosticInput{
		app:         core.App(),
		system:      macos.OperatingSystemVersion(),
		arch:        runtime.GOARCH,
		permissions: macos.PermissionStatuses(),
		environment: storage.Mode(),
		location:    "unknown",
		generatedAt: time.Now(),
	}
	if w.store != nil {
		snapshot := w.store.Snapshot()
		input.config = &snapshot
	}
	if rt := w.runtime(); rt != nil {
		input.location = dataLocation(rt.paths)
		if rt.db != nil {
			ctx := rt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			ctx, cancel := context.WithTimeout(ctx, diagnosticQueryTimeout)
			defer cancel()
			if stats, err := rt.db.Stats(ctx); err == nil {
				input.history = &stats
			}
		}
	}
	return newDiagnosticReport(input)
}

func dataLocation(paths *storage.Paths) string {
	if paths == nil {
		return "unknown"
	}
	if paths.Root == paths.Bootstrap {
		return "default"
	}
	return "custom"
}

func newDiagnosticReport(input diagnosticInput) string {
	generatedAt := input.generatedAt
	if generatedAt.IsZero() {
		generatedAt = time.Now()
	}
	version := input.system.Version
	if version == "" {
		version = "unknown"
	}
	environment := input.environment
	if environment == "" {
		environment = "unknown"
	}
	location := input.location
	if location == "" {
		location = "unknown"
	}
	appVersion := input.app.Version
	if appVersion == "" {
		appVersion = "development"
	}

	report := diagnosticReport{
		// Keep the caller's location so the report carries the user's actual
		// UTC offset instead of relabeling the instant as UTC.
		GeneratedAt: generatedAt.Format(time.RFC3339),
		App: diagnosticApp{
			Version:     appVersion,
			Build:       input.app.Build,
			Development: input.app.Development || input.app.Version == "",
		},
		System: diagnosticSystem{
			OS:      "macOS",
			Version: version,
			Build:   input.system.Build,
			Arch:    diagnosticArch(input.arch),
		},
		Permissions: diagnosticPermissions{
			Accessibility:  diagnosticPermission(input.permissions.Accessibility),
			FullDiskAccess: diagnosticPermission(input.permissions.FullDiskAccess),
		},
		Storage: diagnosticStorage{
			Environment: environment,
			Location:    location,
		},
		History: diagnosticHistory{Available: input.history != nil},
	}
	if input.history != nil {
		report.History.SchemaVersion = input.history.SchemaVersion
		report.History.Total = input.history.Total
		report.History.Text = input.history.Text
		report.History.Image = input.history.Image
		report.History.Files = input.history.Files
	}
	if input.config != nil {
		clipboard := input.config.Clipboard
		report.Settings = diagnosticSettings{
			Available:      true,
			Language:       string(input.config.Appearance.Language),
			Theme:          string(input.config.Appearance.Theme),
			CaptureOrder:   captureOrderValues(clipboard.Capture.Order),
			MaxTextMB:      clipboard.Capture.MaxTextMB,
			MaxImageMB:     clipboard.Capture.MaxImageMB,
			AutoPaste:      string(clipboard.Content.AutoPaste),
			CopyPlain:      clipboard.Content.CopyPlain,
			SecretHandling: string(clipboard.Sensitive.Handling),
			Retention:      encodeRetention(clipboard.History.Retention),
			MaxCount:       clipboard.History.MaxCount,
		}
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return ""
	}
	return string(data) + "\n"
}

func diagnosticPermission(status core.PermissionStatus) string {
	switch status {
	case core.PermissionGranted:
		return "granted"
	case core.PermissionDenied:
		return "denied"
	case core.PermissionNotAsked:
		return "notAsked"
	case core.PermissionLimited:
		return "limited"
	case core.PermissionUnavailable:
		return "unavailable"
	case core.PermissionNotGated:
		return "notRequired"
	default:
		return "unknown"
	}
}

func diagnosticArch(arch string) string {
	if arch == "" {
		return "unknown"
	}
	if arch == "amd64" {
		return "x86_64"
	}
	return arch
}
