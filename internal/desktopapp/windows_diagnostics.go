//go:build windows

package desktopapp

import (
	"context"
	"encoding/json"
	"runtime"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

const diagnosticQueryTimeout = 2 * time.Second

// windowsDiagnosticReport is the document copied from Settings > About on
// Windows. Keys stay stable English identifiers across app languages.
type windowsDiagnosticReport struct {
	GeneratedAt string                    `json:"generatedAt"`
	App         windowsDiagnosticApp      `json:"app"`
	System      windowsDiagnosticSystem   `json:"system"`
	Settings    windowsDiagnosticSettings `json:"settings"`
	Storage     windowsDiagnosticStorage  `json:"storage"`
	History     windowsDiagnosticHistory  `json:"history"`
}

type windowsDiagnosticApp struct {
	Version     string `json:"version"`
	Build       string `json:"build,omitempty"`
	Development bool   `json:"development"`
}

type windowsDiagnosticSystem struct {
	OS      string `json:"os"`
	Version string `json:"version"`
	Build   string `json:"build,omitempty"`
	Arch    string `json:"arch"`
}

type windowsDiagnosticSettings struct {
	Available      bool   `json:"available"`
	Language       string `json:"language"`
	Theme          string `json:"theme"`
	MaxTextMB      uint32 `json:"maxTextMB"`
	MaxImageMB     uint32 `json:"maxImageMB"`
	AutoPaste      string `json:"autoPaste"`
	SecretHandling string `json:"secretHandling"`
	Retention      string `json:"retention"`
	MaxCount       uint32 `json:"maxCount"`
	MaxStorageMB   uint32 `json:"maxStorageMB"`
}

type windowsDiagnosticStorage struct {
	Environment string `json:"environment"`
	Location    string `json:"location"`
}

type windowsDiagnosticHistory struct {
	Available     bool  `json:"available"`
	SchemaVersion int   `json:"schemaVersion"`
	Total         int64 `json:"total"`
	Text          int64 `json:"text"`
	Image         int64 `json:"image"`
	Files         int64 `json:"files"`
}

// windowsDiagnostics builds the diagnostics report without clipboard content
// or absolute storage paths.
func windowsDiagnostics(paths *storage.Paths, store *settings.Store, db *database.DB, now time.Time) string {
	app := core.App()
	appVersion := app.Version
	if appVersion == "" {
		appVersion = "development"
	}
	osVersion, osBuild := windows.SystemVersion()
	if osVersion == "" {
		osVersion = "unknown"
	}
	environment := storage.Mode()
	if environment == "" {
		environment = "unknown"
	}
	location := "unknown"
	if paths != nil {
		location = "custom"
		if paths.Root == paths.Bootstrap {
			location = "default"
		}
	}
	report := windowsDiagnosticReport{
		GeneratedAt: now.Format(time.RFC3339),
		App: windowsDiagnosticApp{
			Version:     appVersion,
			Build:       app.Build,
			Development: app.Development || app.Version == "",
		},
		System: windowsDiagnosticSystem{
			OS:      "Windows",
			Version: osVersion,
			Build:   osBuild,
			Arch:    windowsDiagnosticArch(runtime.GOARCH),
		},
		Storage: windowsDiagnosticStorage{Environment: environment, Location: location},
	}
	if store != nil {
		snapshot := store.Snapshot()
		clipboard := snapshot.Clipboard
		report.Settings = windowsDiagnosticSettings{
			Available:      true,
			Language:       string(snapshot.Appearance.Language),
			Theme:          string(snapshot.Appearance.Theme),
			MaxTextMB:      clipboard.Capture.MaxTextMB,
			MaxImageMB:     clipboard.Capture.MaxImageMB,
			AutoPaste:      string(clipboard.Content.AutoPaste),
			SecretHandling: string(clipboard.Sensitive.Handling),
			Retention:      settings.FormatRetention(clipboard.History.Retention),
			MaxCount:       clipboard.History.MaxCount,
			MaxStorageMB:   clipboard.History.MaxStorageMB,
		}
	}
	if db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), diagnosticQueryTimeout)
		defer cancel()
		if stats, err := db.Stats(ctx); err == nil {
			report.History = windowsDiagnosticHistory{
				Available:     true,
				SchemaVersion: stats.SchemaVersion,
				Total:         stats.Total,
				Text:          stats.Text,
				Image:         stats.Image,
				Files:         stats.Files,
			}
		}
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return ""
	}
	return string(data) + "\n"
}

func windowsDiagnosticArch(arch string) string {
	switch arch {
	case "":
		return "unknown"
	case "amd64":
		return "x86_64"
	default:
		return arch
	}
}
