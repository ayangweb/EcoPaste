//go:build windows

package desktopapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func setPasteTarget(history *windowsHistory, id string) {
	history.pasteMu.Lock()
	history.pasteTarget = id
	history.pasteMu.Unlock()
}

func TestWindowsSourceAppsListAndSetMode(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	blockedID := `C:\Apps\Blocked.exe`
	runningID := `C:\Apps\Running.exe`
	selfID := `C:\Apps\EcoPaste.exe`
	if err := db.EnsureApp(ctx, blockedID, "Blocked App", nil); err != nil {
		t.Fatal(err)
	}
	blockedMode := sourceapp.ModeBlockCapture | sourceapp.ModePastePlain
	if err := db.SaveSourceAppPermission(ctx, blockedID, blockedMode, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	policy := sourceapp.NewPolicy()
	policy.Apply(sourceapp.Permission{AppID: blockedID, Mode: blockedMode, Origin: sourceapp.OriginUser})
	apps := &windowsSourceApps{
		db: db, policy: policy, appIcons: storage.NewAppIconStore(filepath.Join(dir, "resources")),
		running: func() []windows.AppInfo {
			return []windows.AppInfo{
				{ID: blockedID, Name: "Blocked"},
				{ID: runningID, Name: "Running"},
				{ID: selfID, Name: "EcoPaste"},
			}
		},
		self: selfID,
	}

	listed, err := apps.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("listed apps = %+v, want 2", listed)
	}
	if listed[0].ID != blockedID || listed[0].Name != "Blocked App" || listed[0].Mode != blockedMode {
		t.Fatalf("first app = %+v", listed[0])
	}
	if listed[1].ID != runningID || listed[1].Name != "Running" || listed[1].Mode != sourceapp.ModeAllowed {
		t.Fatalf("second app = %+v", listed[1])
	}

	combined := sourceapp.ModeBlockCapture | sourceapp.ModePastePlain
	if err := apps.SetMode(ctx, runningID, "Running", combined); err != nil {
		t.Fatal(err)
	}
	if !policy.BlocksCapture(runningID) || !policy.PastePlain(runningID) {
		t.Fatal("policy did not apply new source app mode")
	}
	stored, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, permission := range stored {
		if permission.AppID == runningID {
			found = permission.Mode == combined && permission.Origin == sourceapp.OriginUser
		}
	}
	if !found {
		t.Fatalf("stored permissions = %+v, want running app %+v", stored, combined)
	}

	if err := apps.SetMode(ctx, selfID, "EcoPaste", sourceapp.ModeBlockCapture); err == nil || err.Error() != i18n.T(i18n.ErrorInvalidSourceApp) {
		t.Fatalf("self permission error = %v", err)
	}
	if err := apps.SetMode(ctx, runningID, "Running", sourceapp.ModeBlockCapture|sourceapp.ModeCopyPlain); err == nil || err.Error() != i18n.T(i18n.ErrorInvalidSourceApp) {
		t.Fatalf("conflicting mode error = %v", err)
	}
	if err := apps.SetMode(ctx, runningID, "Running", sourceapp.ModeAllowed); err != nil {
		t.Fatal(err)
	}
	if policy.BlocksCapture(runningID) || policy.PastePlain(runningID) {
		t.Fatal("allowed mode did not clear policy")
	}
}

func TestWindowsClipboardSourceAppRulesAffectCaptureAndPaste(t *testing.T) {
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
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	policy := sourceapp.NewPolicy()
	source := &fakeClipboardSource{}
	source.count.Store(1)
	writer := &fakeClipboardWriter{source: source}
	runtime := newWindowsClipboardRuntime(db, images, store, policy, source, writer, time.Hour, time.Hour, nil, nil, nil)
	defer runtime.stop()
	history := &windowsHistory{
		db: db, store: store, images: images, runtime: runtime, changed: runtime.changed,
		policy: policy, onPaste: func(context.Context) error { return nil },
	}
	ctx := context.Background()
	blockedID := `C:\Apps\Blocked.exe`
	richID := `C:\Apps\Rich.exe`
	targetID := `C:\Apps\Target.exe`

	policy.Apply(sourceapp.Permission{AppID: blockedID, Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser})
	source.set(clipboard.Payload{Text: "private copy"}, clipboard.SourceApp{ID: blockedID, Name: "Blocked"})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if page, err := db.Page(ctx, database.Query{Limit: 10}); err != nil || page.Total != 0 {
		t.Fatalf("blocked source stored: %+v, %v", page, err)
	}

	policy.Apply(sourceapp.Permission{AppID: richID, Mode: sourceapp.ModeCopyPlain, Origin: sourceapp.OriginUser})
	source.set(clipboard.Payload{Text: "rich text", HTML: "<b>rich text</b>"}, clipboard.SourceApp{ID: richID, Name: "Rich"})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil || page.Total != 1 {
		t.Fatalf("copy-plain source page = %+v, %v", page, err)
	}
	item, err := db.FindByID(ctx, page.Items[0].ID)
	if err != nil || item == nil {
		t.Fatalf("FindByID() = %+v, %v", item, err)
	}
	if item.SubKind != nil {
		t.Fatalf("copy-plain source kept rich sub kind: %q", *item.SubKind)
	}

	// A rich item from an unrestricted source must lose its HTML when pasted
	// into an app configured for plain-text paste.
	policy.Apply(sourceapp.Permission{AppID: richID, Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser})
	source.set(clipboard.Payload{Text: "formatted", HTML: "<i>formatted</i>"}, clipboard.SourceApp{ID: `C:\Apps\Other.exe`, Name: "Other"})
	if _, err := runtime.watcher.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	page, err = db.Page(ctx, database.Query{Limit: 10})
	if err != nil || page.Total != 2 {
		t.Fatalf("formatted page = %+v, %v", page, err)
	}
	var formattedID string
	var formatted *database.Item
	for _, candidate := range page.Items {
		item, err := db.FindByID(ctx, candidate.ID)
		if err != nil {
			t.Fatal(err)
		}
		if item != nil && item.SubKind != nil && *item.SubKind == database.SubHTML {
			formattedID = candidate.ID
			formatted = item
			break
		}
	}
	if formattedID == "" {
		t.Fatal("formatted item missing from page")
	}
	if formatted.SearchText == nil || *formatted.SearchText != "formatted" {
		t.Fatalf("formatted item = %+v, want plain search text", formatted)
	}
	policy.Apply(sourceapp.Permission{AppID: targetID, Mode: sourceapp.ModePastePlain, Origin: sourceapp.OriginUser})
	setPasteTarget(history, targetID)
	if err := history.Paste(ctx, formattedID); err != nil {
		t.Fatal(err)
	}
	writer.mu.Lock()
	plainWrite := writer.writes[len(writer.writes)-1]
	writer.mu.Unlock()
	if plainWrite.Text != "formatted" || plainWrite.HTML != "" {
		t.Fatalf("plain paste payload = %+v, want text only", plainWrite)
	}
	setPasteTarget(history, `C:\Apps\Plain.exe`)
	if err := history.Paste(ctx, formattedID); err != nil {
		t.Fatal(err)
	}
	writer.mu.Lock()
	richWrite := writer.writes[len(writer.writes)-1]
	writer.mu.Unlock()
	if richWrite.Text != "formatted" || richWrite.HTML == "" {
		t.Fatalf("unrestricted paste payload = %+v, want HTML preserved", richWrite)
	}
	setPasteTarget(history, `C:\Apps\Another.exe`)
	if err := history.PastePlain(ctx, formattedID); err != nil {
		t.Fatal(err)
	}
	writer.mu.Lock()
	forcedWrite := writer.writes[len(writer.writes)-1]
	writer.mu.Unlock()
	if forcedWrite.Text != "formatted" || forcedWrite.HTML != "" {
		t.Fatalf("forced plain paste payload = %+v, want text only", forcedWrite)
	}
}
