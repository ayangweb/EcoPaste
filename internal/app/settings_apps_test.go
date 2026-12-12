package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func TestSettingsModelAppliesSourceAppMode(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	icon := "icon.png"
	model.listSourceApps = func() ([]sourceApp, error) {
		return []sourceApp{
			{ID: "com.example.a", Name: "A", IconFile: &icon, Mode: sourceapp.ModeBlockCapture},
			{ID: "com.example.b", Name: "B", Mode: sourceapp.ModeBlockWake},
			{ID: "com.apple.Passwords", Name: "Passwords", Mode: sourceapp.ModeBlockCapture},
		}, nil
	}
	model.appIconPath = func(name string) string { return "/icons/" + name }
	var applied []sourceapp.Permission
	model.setSourceAppMode = func(id, name string, mode sourceapp.Mode) error {
		applied = append(applied, sourceapp.Permission{AppID: id, Mode: mode, Origin: sourceapp.OriginUser})
		return nil
	}

	if err := model.Apply("sourceApps.mode", presentation.SettingsAppSelection{
		ID: "com.example.a", Name: "A", Mode: string(sourceapp.ModeBlockCaptureAndWake),
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.Apply("sourceApps.mode", presentation.SettingsAppSelection{
		ID: "com.example.b", Name: "B", Mode: string(sourceapp.ModeAllowed),
	}); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 2 || applied[0].AppID != "com.example.a" ||
		applied[0].Mode != sourceapp.ModeBlockCaptureAndWake ||
		applied[1].AppID != "com.example.b" || applied[1].Mode != sourceapp.ModeAllowed {
		t.Fatalf("applied = %+v", applied)
	}

	values := model.Load()
	if len(values.Apps) != 3 {
		t.Fatalf("apps = %+v", values.Apps)
	}
	byID := map[string]presentation.SettingsApp{}
	for _, app := range values.Apps {
		byID[app.ID] = app
	}
	if got := byID["com.example.a"]; got.Mode != string(sourceapp.ModeBlockCapture) ||
		got.IconPath != "/icons/icon.png" {
		t.Errorf("A = %+v", got)
	}
	if got := byID["com.apple.Passwords"].Mode; got != string(sourceapp.ModeBlockCapture) {
		t.Errorf("Passwords default mode = %q", got)
	}
}

func TestSettingsModelRejectsUnknownSourceAppMode(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	calls := 0
	model.setSourceAppMode = func(string, string, sourceapp.Mode) error {
		calls++
		return nil
	}
	if err := model.Apply("sourceApps.mode", presentation.SettingsAppSelection{
		ID: "com.example.a", Mode: "silent",
	}); err == nil {
		t.Fatal("expected an invalid mode error")
	}
	if calls != 0 {
		t.Fatalf("invalid mode reached the permission store %d times", calls)
	}
}

func TestSettingsResetResetsSourceAppPermissions(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	model.setAutoStart = nil
	model.setAppearance = nil
	model.setLanguage = nil
	reset := 0
	model.resetSourceApps = func() error {
		reset++
		return nil
	}
	if err := model.Apply("settings.reset", nil); err != nil {
		t.Fatal(err)
	}
	if reset != 1 {
		t.Fatalf("source-app resets = %d, want 1", reset)
	}
}
