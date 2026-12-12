package database

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func TestSourceAppPermissionsKeepUserChoiceOverSeededDefault(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		t.Fatal(err)
	}
	passwords := sourceapp.Permission{AppID: "com.apple.Passwords", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser}
	if err := db.SaveSourceAppPermission(ctx, passwords.AppID, passwords.Mode, passwords.Origin); err != nil {
		t.Fatal(err)
	}
	// Re-seeding at the next launch must not turn the user allowance back into
	// a system default.
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		t.Fatal(err)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]sourceapp.Permission{}
	for _, permission := range permissions {
		byID[permission.AppID] = permission
	}
	if got := byID["com.apple.Passwords"]; got.Mode != sourceapp.ModeAllowed || got.Origin != sourceapp.OriginUser {
		t.Fatalf("passwords = %+v", got)
	}
	if got := byID["com.apple.keychainaccess"]; got.Mode != sourceapp.ModeBlockCapture || got.Origin != sourceapp.OriginSystem {
		t.Fatalf("keychain = %+v", got)
	}
}

func TestSourceAppPermissionsAcceptPlainTextModes(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, mode := range []sourceapp.Mode{sourceapp.ModeCopyPlain, sourceapp.ModePastePlain} {
		if err := db.SaveSourceAppPermission(ctx, "com.example.app", mode, sourceapp.OriginUser); err != nil {
			t.Fatal(err)
		}
		permissions, err := db.ListSourceAppPermissions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(permissions) != 1 || permissions[0].Mode != mode {
			t.Fatalf("permissions = %+v, want mode %q", permissions, mode)
		}
	}
}

func TestResetSourceAppPermissionsRestoresDefaultsAndReturnsRemovedIDs(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSourceAppPermission(ctx, "com.example.user", sourceapp.ModeBlockWake, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	removed, err := db.ResetSourceAppPermissions(ctx, sourceapp.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 3 {
		t.Fatalf("removed = %v", removed)
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(permissions) != len(sourceapp.Defaults()) {
		t.Fatalf("permissions = %+v", permissions)
	}
	for _, permission := range permissions {
		if permission.Origin != sourceapp.OriginSystem || permission.Mode != sourceapp.ModeBlockCapture {
			t.Errorf("reset permission = %+v", permission)
		}
	}
}
