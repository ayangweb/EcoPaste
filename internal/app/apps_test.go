package app

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testAppRegistry(t *testing.T) (*appRegistry, *database.DB, *storage.AppIconStore) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store := storage.NewAppIconStore(dir)
	icons := newAppIconCache(store)
	icons.load = func(string) []byte { return testPNG(t) }
	registry := newAppRegistry(db, store, icons, sourceapp.NewPolicy(), "")
	registry.running = func() []sourceapp.AppInfo { return nil }
	registry.pathForID = func(string) string { return "" }
	return registry, db, store
}

func TestAppRegistryListsRunningAppsAndDropsThemAfterQuit(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	// A historical app row without a permission must not keep the app listed.
	if err := db.EnsureApp(ctx, "com.example.history", "History", nil); err != nil {
		t.Fatal(err)
	}
	registry.running = func() []sourceapp.AppInfo {
		return []sourceapp.AppInfo{
			{BundleID: "com.example.apple", Name: "apple"},
			{BundleID: "com.example.history", Name: "History"},
		}
	}

	apps, err := registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 || apps[0].ID != "com.example.apple" || apps[1].ID != "com.example.history" {
		t.Fatalf("apps = %+v", apps)
	}
	for _, app := range apps {
		if app.IconFile == nil {
			t.Errorf("%s has no icon", app.ID)
		}
		if app.Origin != "" {
			t.Errorf("%s should be transient, origin = %q", app.ID, app.Origin)
		}
	}

	registry.running = func() []sourceapp.AppInfo { return nil }
	apps, err = registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 0 {
		t.Fatalf("apps after quit = %+v, want none", apps)
	}
}

func TestAppRegistrySortsNamesCaseInsensitivelyAndByID(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	registry.permissions.Replace([]sourceapp.Permission{
		{AppID: "com.example.z", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser},
		{AppID: "com.example.a", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser},
		{AppID: "com.example.m", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser},
	})
	for _, app := range []database.App{
		{ID: "com.example.z", Name: "alpha"},
		{ID: "com.example.a", Name: "ALPHA"},
		{ID: "com.example.m", Name: "Beta"},
	} {
		if err := db.EnsureApp(ctx, app.ID, app.Name, nil); err != nil {
			t.Fatal(err)
		}
	}

	apps, err := registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"com.example.a", "com.example.z", "com.example.m"}
	if len(apps) != len(want) {
		t.Fatalf("apps = %+v", apps)
	}
	for i := range want {
		if apps[i].ID != want[i] {
			t.Errorf("apps[%d].ID = %q, want %q", i, apps[i].ID, want[i])
		}
	}
}

func TestAppRegistryIncludesConfiguredAppsThatAreNotRunning(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	registry.permissions.Replace([]sourceapp.Permission{
		{AppID: "com.example.configured", Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
		{AppID: "com.apple.Passwords", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginSystem},
	})
	if err := db.EnsureApp(ctx, "com.example.configured", "Configured", nil); err != nil {
		t.Fatal(err)
	}
	registry.pathForID = func(id string) string { return "/Applications/" + id + ".app" }
	registry.resolve = func(path string) (sourceapp.AppInfo, error) {
		return sourceapp.AppInfo{BundleID: "com.apple.Passwords", Name: "Passwords", Path: path}, nil
	}
	registry.icons.loadPath = func(string) []byte { return testPNG(t) }

	apps, err := registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("apps = %+v", apps)
	}
	byID := map[string]sourceApp{}
	for _, app := range apps {
		byID[app.ID] = app
	}
	if got := byID["com.example.configured"]; got.Name != "Configured" || got.Mode != sourceapp.ModeBlockWake {
		t.Errorf("configured app = %+v", got)
	}
	if got := byID["com.apple.Passwords"]; got.Name != "Passwords" || got.Mode != sourceapp.ModeBlockCapture {
		t.Errorf("default app = %+v", got)
	}
	for _, id := range []string{"com.example.configured", "com.apple.Passwords"} {
		if byID[id].IconFile == nil {
			t.Errorf("%s has no icon", id)
		}
	}
}

func TestAppRegistrySkipsBundlePathsForResolvedIcons(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	icon, err := store.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.persisted", "Zebra", &icon); err != nil {
		t.Fatal(err)
	}
	registry.permissions.Replace([]sourceapp.Permission{
		{AppID: "com.example.persisted", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser},
	})
	registry.running = func() []sourceapp.AppInfo {
		return []sourceapp.AppInfo{
			{BundleID: "com.example.running", Name: "alpha"},
			{BundleID: "com.example.persisted", Name: "Changed name"},
		}
	}
	pathCalls := 0
	registry.pathForID = func(string) string {
		pathCalls++
		return "/Applications/unused.app"
	}
	apps, err := registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pathCalls != 0 {
		t.Errorf("bundle path lookups = %d, want 0 for resolved icons", pathCalls)
	}
	if len(apps) != 2 || apps[0].ID != "com.example.running" || apps[0].Name != "alpha" ||
		apps[1].ID != "com.example.persisted" || apps[1].Name != "Zebra" {
		t.Fatalf("listed apps = %+v", apps)
	}
	for _, app := range apps {
		if app.IconFile == nil {
			t.Errorf("%s lost its icon", app.ID)
		}
	}
	if apps[1].Mode != sourceapp.ModeBlockCapture || apps[1].Origin != sourceapp.OriginUser {
		t.Errorf("stored permission = %+v", apps[1])
	}
}

func TestAppRegistryFallsBackToBundleMetadata(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	if err := db.EnsureApp(ctx, "com.example.missing", "delta", nil); err != nil {
		t.Fatal(err)
	}
	registry.permissions.Replace([]sourceapp.Permission{
		{AppID: "com.example.missing", Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
		{AppID: "com.example.new", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser},
		{AppID: "com.example.unresolved", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser},
	})
	registry.icons.load = func(string) []byte { return nil }
	pathCalls := map[string]int{}
	registry.pathForID = func(id string) string {
		pathCalls[id]++
		if id == "com.example.unresolved" {
			return ""
		}
		return "/Applications/" + id + ".app"
	}
	resolveCalls := 0
	registry.resolve = func(path string) (sourceapp.AppInfo, error) {
		resolveCalls++
		return sourceapp.AppInfo{Name: "Beta", Path: path}, nil
	}
	registry.icons.loadPath = func(string) []byte { return testPNG(t) }
	apps, err := registry.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{
		"com.example.missing": 1, "com.example.new": 1, "com.example.unresolved": 1,
	} {
		if pathCalls[id] != want {
			t.Errorf("bundle path lookups for %s = %d, want %d", id, pathCalls[id], want)
		}
	}
	if resolveCalls != 1 {
		t.Errorf("metadata lookups = %d, want 1 for the app without a stored name", resolveCalls)
	}
	if len(apps) != 3 || apps[0].ID != "com.example.new" || apps[0].Name != "Beta" ||
		apps[1].ID != "com.example.unresolved" || apps[1].Name != "com.example.unresolved" ||
		apps[2].ID != "com.example.missing" || apps[2].Name != "delta" {
		t.Fatalf("listed apps = %+v", apps)
	}
	if apps[0].IconFile == nil || apps[1].IconFile != nil || apps[2].IconFile == nil {
		t.Errorf("configured app icons = %+v", apps)
	}
}

func TestAppRegistryExcludesEcoPasteAndHistoryOnlyApps(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store := storage.NewAppIconStore(dir)
	icons := newAppIconCache(store)
	icons.load = func(string) []byte { return testPNG(t) }
	policy := sourceapp.NewPolicy()
	policy.Replace([]sourceapp.Permission{
		{AppID: storage.ReleaseBundleID, Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
		{AppID: storage.DevelopmentBundleID, Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser},
		{AppID: "com.example.configured", Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
	})
	registry := newAppRegistry(db, store, icons, policy, "com.example.self")
	registry.pathForID = func(string) string { return "" }
	registry.running = func() []sourceapp.AppInfo {
		return []sourceapp.AppInfo{
			{BundleID: storage.ReleaseBundleID, Name: "EcoPaste"},
			{BundleID: storage.DevelopmentBundleID, Name: "EcoPaste"},
			{BundleID: "com.example.self", Name: "EcoPaste"},
			{BundleID: "com.example.running", Name: "Runner"},
		}
	}
	if err := db.EnsureApp(context.Background(), "com.example.history", "History", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(context.Background(), "com.example.configured", "Configured", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(context.Background(), storage.ReleaseBundleID, "EcoPaste", nil); err != nil {
		t.Fatal(err)
	}

	apps, err := registry.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 || apps[0].ID != "com.example.configured" || apps[1].ID != "com.example.running" {
		t.Fatalf("apps = %+v, want only configured and running apps", apps)
	}
}

func TestAppRegistryKeepsRecordWhenUserAllowsAgain(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		t.Fatal(err)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	registry.permissions.Replace(permissions)

	if err := registry.SetPermission(ctx, "com.example.blocked", "Blocked", sourceapp.ModeBlockCapture); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPermission(ctx, "com.example.blocked", "Blocked", sourceapp.ModeAllowed); err != nil {
		t.Fatal(err)
	}
	stored, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]sourceapp.Permission{}
	for _, permission := range stored {
		byID[permission.AppID] = permission
	}
	if got := byID["com.example.blocked"]; got.Mode != sourceapp.ModeAllowed || got.Origin != sourceapp.OriginUser {
		t.Fatalf("allowed record = %+v, want user-owned allowed", got)
	}
	if registry.permissions.BlocksCapture("com.example.blocked") {
		t.Error("policy still blocks capture after the user allowed the app")
	}

	// A running app with no record must not gain one merely by being listed.
	if err := registry.SetPermission(ctx, "com.example.transient", "Transient", sourceapp.ModeAllowed); err != nil {
		t.Fatal(err)
	}
	stored, err = db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, permission := range stored {
		if permission.AppID == "com.example.transient" {
			t.Fatal("transient app unexpectedly gained a permission record")
		}
	}
	if _, ok := registry.permissions.PermissionFor("com.example.transient"); ok {
		t.Fatal("transient app unexpectedly entered the policy")
	}

	// A user allowance for a seeded password app also stays a user record.
	if err := registry.SetPermission(ctx, "com.apple.Passwords", "Passwords", sourceapp.ModeAllowed); err != nil {
		t.Fatal(err)
	}
	stored, err = db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID = map[string]sourceapp.Permission{}
	for _, permission := range stored {
		byID[permission.AppID] = permission
	}
	if got := byID["com.apple.Passwords"]; got.Mode != sourceapp.ModeAllowed || got.Origin != sourceapp.OriginUser {
		t.Fatalf("password allowance = %+v", got)
	}
}

func TestAppRegistryResetRestoresSeededDefaults(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPermission(ctx, "com.example.blocked", "Blocked", sourceapp.ModeBlockCapture); err != nil {
		t.Fatal(err)
	}
	if err := registry.ResetPermissions(ctx); err != nil {
		t.Fatal(err)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(permissions) != len(sourceapp.Defaults()) {
		t.Fatalf("permissions after reset = %+v", permissions)
	}
	defaultModes := make(map[string]sourceapp.Mode)
	for _, permission := range sourceapp.Defaults() {
		defaultModes[permission.AppID] = permission.Mode
	}
	for _, permission := range permissions {
		if permission.Origin != sourceapp.OriginSystem || permission.Mode != defaultModes[permission.AppID] {
			t.Errorf("reset permission = %+v", permission)
		}
	}
	if _, ok := registry.permissions.PermissionFor("com.example.blocked"); ok {
		t.Error("policy kept a user permission after reset")
	}
}

func TestAppRegistryConcurrentRuleChangesMatchDatabase(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	registry.icons.load = func(string) []byte { return nil }
	ctx := t.Context()
	for range 8 {
		var changes sync.WaitGroup
		for _, mode := range []sourceapp.Mode{
			sourceapp.ModeBlockCapture | sourceapp.ModeBlockWake,
			sourceapp.ModeCopyPlain | sourceapp.ModePastePlain,
		} {
			changes.Go(func() {
				if err := registry.SetPermission(ctx, "com.example.editor", "Editor", mode); err != nil {
					t.Error(err)
				}
			})
		}
		for _, update := range []func(context.Context) error{registry.ResetPermissions, registry.ReloadPermissions} {
			changes.Go(func() {
				if err := update(ctx); err != nil {
					t.Error(err)
				}
			})
		}
		changes.Wait()
		stored, err := db.ListSourceAppPermissions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if active := registry.permissions.Permissions(); !slices.Equal(active, stored) {
			t.Fatalf("active permissions = %v, stored = %v", active, stored)
		}
	}
}

func TestAppRegistryAddRefreshesWithoutDuplicates(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	registry.resolve = func(path string) (sourceapp.AppInfo, error) {
		return sourceapp.AppInfo{BundleID: "com.example.editor", Name: path, Path: path}, nil
	}
	registry.iconFromPath = func(string) []byte { return testPNG(t) }

	first, err := registry.Add(ctx, "First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Add(ctx, "Renamed")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || second.Name != "Renamed" {
		t.Errorf("first = %+v, second = %+v", first, second)
	}
	apps, err := db.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("apps = %+v", apps)
	}
	if second.IconFile == nil || !store.Exists(*second.IconFile) {
		t.Errorf("icon = %v", second.IconFile)
	}
}

func TestAppRegistryDeletePrunesUnusedIcon(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	keptIcon, err := store.StorePNG(testPNGBytes(t, 16, 16, 20))
	if err != nil {
		t.Fatal(err)
	}
	removedIcon, err := store.StorePNG(testPNGBytes(t, 16, 16, 80))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.kept", "Kept", &keptIcon); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.removed", "Removed", &removedIcon); err != nil {
		t.Fatal(err)
	}
	source := "com.example.kept"
	item := &database.Item{Kind: database.KindText, Content: "hello", SourceAppID: &source}
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}

	deleted, err := registry.DeleteUnreferenced(ctx, []string{"com.example.kept", "com.example.removed"})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != "com.example.removed" {
		t.Errorf("deleted = %v", deleted)
	}
	if !store.Exists(keptIcon) {
		t.Error("referenced icon was removed")
	}
	if store.Exists(removedIcon) {
		t.Error("unreferenced icon still exists")
	}
}
