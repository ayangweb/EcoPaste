package database

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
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
	defaults := permissionTestDefaults()
	if err := db.SeedSourceAppPermissions(ctx, defaults); err != nil {
		t.Fatal(err)
	}
	passwords := sourceapp.Permission{AppID: "com.apple.Passwords", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser}
	if err := db.SaveSourceAppPermission(ctx, passwords.AppID, passwords.Mode, passwords.Origin); err != nil {
		t.Fatal(err)
	}
	// Re-seeding at the next launch must not turn the user allowance back into
	// a system default.
	if err := db.SeedSourceAppPermissions(ctx, defaults); err != nil {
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

const modeCheck = `CHECK (mode IN ('allowed', 'blockCapture', 'blockWake', 'blockCaptureAndWake', 'copyPlain', 'pastePlain'))`

func permissionTestDefaults() []sourceapp.Permission {
	return []sourceapp.Permission{
		{AppID: "com.apple.keychainaccess", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginSystem},
		{AppID: "com.apple.Passwords", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginSystem},
	}
}

func TestSourceAppPermissionsExpandModeConstraint(t *testing.T) {
	for _, operation := range []string{"save", "seed", "merge"} {
		t.Run(operation, func(t *testing.T) {
			ctx := t.Context()
			current := openTestDB(t)
			const created, updated = "2026-12-01T00:00:00.000000000Z", "2026-12-02T00:00:00.000000000Z"
			if _, err := current.sql.ExecContext(ctx, `ALTER TABLE clipboard_app_permissions ADD `+modeCheck+`;
				INSERT INTO clipboard_app_permissions (app_id, mode, origin, created_at, updated_at) VALUES
				('com.apple.Passwords', 'allowed', 'user', ?, ?),
				('com.example.blocked', 'blockCaptureAndWake', 'user', ?, ?)`, created, updated, created, updated); err != nil {
				t.Fatal(err)
			}
			item := &Item{ID: "existing", Kind: KindText, Content: "local"}
			if _, _, err := current.Upsert(ctx, item); err != nil {
				t.Fatal(err)
			}
			editor := sourceapp.Permission{
				AppID: "com.example.editor", Mode: sourceapp.ModeCopyPlain | sourceapp.ModePastePlain, Origin: sourceapp.OriginUser,
			}
			var err error
			switch operation {
			case "save":
				err = current.SaveSourceAppPermission(ctx, editor.AppID, editor.Mode, editor.Origin)
			case "seed":
				editor.Origin = sourceapp.OriginSystem
				err = current.SeedSourceAppPermissions(ctx, []sourceapp.Permission{editor})
			case "merge":
				backup := openTestDB(t)
				if err := backup.SaveSourceAppPermission(ctx, editor.AppID, editor.Mode, editor.Origin); err != nil {
					t.Fatal(err)
				}
				_, err = current.MergeBackup(ctx, backup)
			}
			if err != nil {
				t.Fatal(err)
			}
			want := []sourceapp.Permission{
				{AppID: "com.apple.Passwords", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser},
				{AppID: "com.example.blocked", Mode: sourceapp.ModeBlockCaptureAndWake, Origin: sourceapp.OriginUser},
				editor,
			}
			if got, err := current.ListSourceAppPermissions(ctx); err != nil || !slices.Equal(got, want) {
				t.Fatalf("permissions = %+v, %v, want %+v", got, err, want)
			}
			var preserved int
			if err := current.sql.QueryRowContext(ctx, `SELECT count(*) FROM clipboard_app_permissions
				WHERE created_at = ? AND updated_at = ?`, created, updated).Scan(&preserved); err != nil || preserved != 2 {
				t.Fatalf("permissions with original timestamps = %d, %v", preserved, err)
			}
			got, err := current.FindByID(ctx, item.ID)
			if err != nil || got == nil || got.Content != item.Content || !got.CreatedAt.Equal(item.CreatedAt) || !got.UpdatedAt.Equal(item.UpdatedAt) {
				t.Fatalf("local history changed, error = %v", err)
			}
		})
	}
}

func TestSourceAppPermissionsRollBackModeCheckOnMergeFailure(t *testing.T) {
	ctx := t.Context()
	current, backup := openTestDB(t), openTestDB(t)
	if _, err := current.sql.ExecContext(ctx, `ALTER TABLE clipboard_app_permissions ADD `+modeCheck); err != nil {
		t.Fatal(err)
	}
	if err := backup.SaveSourceAppPermission(ctx, "com.example.editor", sourceapp.ModeSkipSensitive, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	// A conflicting history ID fails after permissions have been merged.
	if _, _, err := current.Upsert(ctx, &Item{ID: "shared", Kind: KindText, Content: "local"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backup.Upsert(ctx, &Item{ID: "shared", Kind: KindText, Content: "imported"}); err != nil {
		t.Fatal(err)
	}
	if _, err := current.MergeBackup(ctx, backup); err == nil || !strings.Contains(err.Error(), "merge backup item") {
		t.Fatalf("expected a history conflict, got %v", err)
	}
	var definition string
	if err := current.sql.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE name = 'clipboard_app_permissions'`).Scan(&definition); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(definition, modeCheck) {
		t.Fatal("failed merge removed the original mode constraint")
	}
	if got, err := current.ListSourceAppPermissions(ctx); err != nil || len(got) != 0 {
		t.Fatalf("permissions after failed merge = %+v, %v", got, err)
	}
}

func TestSourceAppPermissionsResetPreservesOtherChecks(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t)
	if _, err := db.sql.ExecContext(ctx, `ALTER TABLE clipboard_app_permissions ADD CHECK (mode <> 'copyPlain+pastePlain')`); err != nil {
		t.Fatal(err)
	}
	allowed := sourceapp.Permission{AppID: "com.apple.Passwords", Mode: sourceapp.ModeAllowed, Origin: sourceapp.OriginUser}
	if err := db.SaveSourceAppPermission(ctx, allowed.AppID, allowed.Mode, allowed.Origin); err != nil {
		t.Fatal(err)
	}
	editor := sourceapp.Permission{AppID: "com.example.editor", Mode: sourceapp.ModeCopyPlain | sourceapp.ModePastePlain, Origin: sourceapp.OriginSystem}
	if _, err := db.ResetSourceAppPermissions(ctx, []sourceapp.Permission{editor}); err == nil {
		t.Fatal("reset bypassed a different mode constraint")
	}
	if got, err := db.ListSourceAppPermissions(ctx); err != nil || len(got) != 1 || got[0] != allowed {
		t.Fatalf("failed reset lost user choice: %+v, %v", got, err)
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
	if err := db.SeedSourceAppPermissions(ctx, permissionTestDefaults()); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveSourceAppPermission(ctx, "com.example.user", sourceapp.ModeBlockWake, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	removed, err := db.ResetSourceAppPermissions(ctx, permissionTestDefaults())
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
	if len(permissions) != len(permissionTestDefaults()) {
		t.Fatalf("permissions = %+v", permissions)
	}
	for _, permission := range permissions {
		if permission.Origin != sourceapp.OriginSystem || permission.Mode != sourceapp.ModeBlockCapture {
			t.Errorf("reset permission = %+v", permission)
		}
	}
}
