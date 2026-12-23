//go:build linux

package desktopapp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestLinuxDiagnosticsReportIsStructuredAndPrivate(t *testing.T) {
	dir := t.TempDir()
	paths := &storage.Paths{
		Base:      dir,
		Bootstrap: filepath.Join(dir, "default"),
		Root:      filepath.Join(dir, "custom-root"),
		DB:        filepath.Join(dir, "custom-root", "db"),
		Resources: filepath.Join(dir, "custom-root", "resources"),
		Config:    filepath.Join(dir, "custom-root", "config"),
		State:     filepath.Join(dir, "custom-root", "state"),
		Logs:      filepath.Join(dir, "custom-root", "logs"),
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const marker = "diagnostics-secret-marker"
	if _, _, err := db.Upsert(context.Background(), &database.Item{Kind: database.KindText, Content: marker}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	raw := linuxDiagnostics(paths, store, db, now)
	if strings.Contains(raw, dir) || strings.Contains(raw, marker) {
		t.Fatalf("diagnostics leaked private data: %s", raw)
	}
	var report diagnosticReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatalf("diagnostics is not JSON: %v", err)
	}
	if report.GeneratedAt != now.Format(time.RFC3339) || report.Storage.Location != "custom" {
		t.Fatalf("diagnostics header = %+v", report)
	}
	if report.System.OS != "Linux" || report.System.Version == "" || report.System.Build == "" || report.System.Arch == "" {
		t.Fatalf("diagnostics system = %+v", report.System)
	}
	if !report.Settings.Available || !report.History.Available || report.History.Total != 1 || report.History.Text != 1 {
		t.Fatalf("diagnostics settings/history = %+v / %+v", report.Settings, report.History)
	}
}

func TestLinuxDiagnosticsHandlesMissingDependencies(t *testing.T) {
	dir := t.TempDir()
	defaultRoot := &storage.Paths{Base: dir, Bootstrap: dir, Root: dir}
	var parsed diagnosticReport
	if err := json.Unmarshal([]byte(linuxDiagnostics(defaultRoot, nil, nil, time.Unix(0, 0).UTC())), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Storage.Location != "default" || parsed.Settings.Available || parsed.History.Available {
		t.Fatalf("empty diagnostics = %+v", parsed)
	}
	if raw := linuxDiagnostics(nil, nil, nil, time.Now()); raw == "" {
		t.Fatal("nil paths produced an empty report")
	}
}
