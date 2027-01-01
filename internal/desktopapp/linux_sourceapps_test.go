//go:build linux

package desktopapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func setLinuxPasteTarget(history *linuxHistory, id string) {
	history.pasteMu.Lock()
	history.pasteTarget = id
	history.pasteMu.Unlock()
}

type recordingClipboardWriter struct {
	payloads []clipboard.WritePayload
}

func (w *recordingClipboardWriter) Write(payload clipboard.WritePayload) (int, bool, error) {
	w.payloads = append(w.payloads, payload)
	return len(w.payloads), true, nil
}

func writeLinuxDesktopEntry(t *testing.T, dir, id, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, id+".desktop"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxSourceAppsListAndSetMode(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	blockedID := "org.example.blocked"
	historyID := "org.example.mousepad"
	configuredID := "org.example.configured"
	selfID := "com.ayangweb.eco-paste"
	if err := db.EnsureApp(ctx, blockedID, "Blocked App", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, historyID, "Mousepad", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, selfID, "EcoPaste", nil); err != nil {
		t.Fatal(err)
	}
	blockedMode := sourceapp.ModeBlockCapture | sourceapp.ModePastePlain
	if err := db.SaveSourceAppPermission(ctx, blockedID, blockedMode, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSourceAppPermission(ctx, configuredID, sourceapp.ModeBlockWake, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	policy := sourceapp.NewPolicy()
	policy.Apply(sourceapp.Permission{AppID: blockedID, Mode: blockedMode, Origin: sourceapp.OriginUser})
	policy.Apply(sourceapp.Permission{AppID: configuredID, Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser})

	applications := filepath.Join(dir, "applications")
	if err := os.MkdirAll(applications, 0o755); err != nil {
		t.Fatal(err)
	}
	writeLinuxDesktopEntry(t, applications, configuredID, "[Desktop Entry]\nType=Application\nName=Configured Editor\nExec=configured-editor %F\n")
	writeLinuxDesktopEntry(t, applications, historyID, "[Desktop Entry]\nType=Application\nName=Mousepad Desktop\nExec=mousepad %F\n")
	resolver := &linuxIconResolver{
		icons:    newLinuxIconIndex(nil, storage.AppIconMaxEdge),
		desktops: newLinuxDesktopIndex([]string{applications}),
	}
	appIcons := storage.NewAppIconStore(filepath.Join(dir, "resources"))
	icons := newLinuxAppIconCache(appIcons, resolver)
	apps := newLinuxSourceApps(db, policy, appIcons, icons, resolver)

	listed, err := apps.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 {
		t.Fatalf("listed apps = %+v, want 3", listed)
	}
	want := []struct {
		id   string
		name string
		mode sourceapp.Mode
	}{
		{blockedID, "Blocked App", blockedMode},
		{configuredID, "Configured Editor", sourceapp.ModeBlockWake},
		{historyID, "Mousepad Desktop", sourceapp.ModeAllowed},
	}
	for i, expected := range want {
		if listed[i].ID != expected.id || listed[i].Name != expected.name || listed[i].Mode != expected.mode {
			t.Fatalf("app[%d] = %+v, want %+v", i, listed[i], expected)
		}
	}

	combined := sourceapp.ModeBlockCapture | sourceapp.ModePastePlain | sourceapp.ModeBlockWake
	if err := apps.SetMode(ctx, historyID, "Mousepad", combined); err != nil {
		t.Fatal(err)
	}
	if !policy.BlocksCapture(historyID) || !policy.PastePlain(historyID) || !policy.BlocksWake(historyID) {
		t.Fatal("policy did not apply new source app mode")
	}
	stored, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, permission := range stored {
		if permission.AppID == historyID {
			found = permission.Mode == combined && permission.Origin == sourceapp.OriginUser
		}
	}
	if !found {
		t.Fatalf("stored permissions = %+v, want history app %+v", stored, combined)
	}
	if err := apps.SetMode(ctx, selfID, "EcoPaste", sourceapp.ModeBlockCapture); err == nil || err.Error() != i18n.T(i18n.ErrorInvalidSourceApp) {
		t.Fatalf("self permission error = %v", err)
	}
	if err := apps.SetMode(ctx, "org.example.unconfigured", "", sourceapp.ModeAllowed); err != nil {
		t.Fatalf("allowing an unrestricted app should be a no-op, got %v", err)
	}
	if err := apps.SetMode(ctx, historyID, "Mousepad", sourceapp.ModeBlockCapture|sourceapp.ModeCopyPlain); err == nil || err.Error() != i18n.T(i18n.ErrorInvalidSourceApp) {
		t.Fatalf("conflicting mode error = %v", err)
	}
	if err := apps.SetMode(ctx, historyID, "Mousepad", sourceapp.ModeAllowed); err != nil {
		t.Fatal(err)
	}
	if policy.BlocksCapture(historyID) || policy.PastePlain(historyID) || policy.BlocksWake(historyID) {
		t.Fatal("allowed mode did not clear policy")
	}
	listed, err = apps.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range listed {
		if app.ID == selfID {
			t.Fatalf("self app leaked into list: %+v", listed)
		}
	}
}

func TestLinuxHistoryPastePlainFollowsTargetApp(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	subKind := database.SubHTML
	searchText := "formatted"
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind:       database.KindText,
		Content:    "<p><b>formatted</b></p>",
		SearchText: &searchText,
		SubKind:    &subKind,
	})
	if err != nil {
		t.Fatal(err)
	}
	writer := &recordingClipboardWriter{}
	policy := sourceapp.NewPolicy()
	history := &linuxHistory{
		db: db, store: store, policy: policy,
		runtime:      &linuxClipboardRuntime{service: &clipboard.Service{Writer: writer}},
		onPaste:      func(context.Context) error { return nil },
		frontmostApp: func() string { return "org.example.target" },
	}
	policy.Apply(sourceapp.Permission{AppID: "org.example.target", Mode: sourceapp.ModePastePlain, Origin: sourceapp.OriginUser})
	history.rememberPasteTarget()
	if got := history.pasteTargetApp(); got != "org.example.target" {
		t.Fatalf("paste target = %q, want org.example.target", got)
	}
	if err := history.Paste(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(writer.payloads) != 1 || writer.payloads[0].Text != "formatted" || writer.payloads[0].HTML != "" {
		t.Fatalf("plain paste payloads = %+v, want text only", writer.payloads)
	}
	history.excluded = func(id string) bool { return id == "org.example.self" }
	history.frontmostApp = func() string { return "org.example.self" }
	history.rememberPasteTarget()
	if got := history.pasteTargetApp(); got != "org.example.target" {
		t.Fatalf("excluded frontmost app replaced paste target with %q", got)
	}
	setLinuxPasteTarget(history, "org.example.other")
	if err := history.Paste(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(writer.payloads) != 2 || writer.payloads[1].Text != "formatted" || writer.payloads[1].HTML == "" {
		t.Fatalf("unrestricted paste payloads = %+v, want HTML preserved", writer.payloads)
	}
	if err := history.PastePlain(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(writer.payloads) != 3 || writer.payloads[2].Text != "formatted" || writer.payloads[2].HTML != "" {
		t.Fatalf("forced plain paste payloads = %+v, want text only", writer.payloads)
	}
}
