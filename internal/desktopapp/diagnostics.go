package desktopapp

import (
	"context"
	"encoding/json"
	"runtime"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

const diagnosticQueryTimeout = 2 * time.Second

// diagnosticReport is the document copied from Settings > About. Keys stay
// stable English identifiers across app languages.
type diagnosticReport struct {
	GeneratedAt string             `json:"generatedAt"`
	App         diagnosticApp      `json:"app"`
	System      diagnosticSystem   `json:"system"`
	Settings    diagnosticSettings `json:"settings"`
	Storage     diagnosticStorage  `json:"storage"`
	History     diagnosticHistory  `json:"history"`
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

type diagnosticSettings struct {
	Available      bool   `json:"available"`
	Language       string `json:"language"`
	Theme          string `json:"theme"`
	MaxTextMB      uint32 `json:"maxTextMB"`
	MaxImageMB     uint32 `json:"maxImageMB"`
	KeepAllFormats bool   `json:"keepAllFormats"`
	AutoPaste      string `json:"autoPaste"`
	SecretHandling string `json:"secretHandling"`
	Retention      string `json:"retention"`
	MaxCount       uint32 `json:"maxCount"`
	MaxStorageMB   uint32 `json:"maxStorageMB"`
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

// buildDiagnostics assembles the diagnostics report without clipboard content
// or absolute storage paths.
func buildDiagnostics(paths *storage.Paths, store *settings.Store, db *database.DB, now time.Time, system diagnosticSystem) string {
	app := core.App()
	appVersion := app.Version
	if appVersion == "" {
		appVersion = "development"
	}
	if system.OS == "" {
		system.OS = "unknown"
	}
	if system.Version == "" {
		system.Version = "unknown"
	}
	system.Arch = diagnosticArch(runtime.GOARCH)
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
	report := diagnosticReport{
		GeneratedAt: now.Format(time.RFC3339),
		App: diagnosticApp{
			Version:     appVersion,
			Build:       app.Build,
			Development: app.Development || app.Version == "",
		},
		System:  system,
		Storage: diagnosticStorage{Environment: environment, Location: location},
	}
	if store != nil {
		snapshot := store.Snapshot()
		clipboard := snapshot.Clipboard
		report.Settings = diagnosticSettings{
			Available:      true,
			Language:       string(snapshot.Appearance.Language),
			Theme:          string(snapshot.Appearance.Theme),
			MaxTextMB:      clipboard.Capture.MaxTextMB,
			MaxImageMB:     clipboard.Capture.MaxImageMB,
			KeepAllFormats: clipboard.Capture.KeepAllFormats,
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
			report.History = diagnosticHistory{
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

func diagnosticArch(arch string) string {
	switch arch {
	case "":
		return "unknown"
	case "amd64":
		return "x86_64"
	default:
		return arch
	}
}
