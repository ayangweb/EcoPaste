package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// loadSourceAppPolicy seeds the system defaults and builds the in-memory
// policy used by capture and shortcut handling.
func loadSourceAppPolicy(ctx context.Context, db *database.DB) (*sourceapp.Policy, error) {
	if err := db.SeedSourceAppPermissions(ctx, sourceapp.Defaults()); err != nil {
		return nil, err
	}
	permissions, err := db.ListSourceAppPermissions(ctx)
	if err != nil {
		return nil, err
	}
	policy := sourceapp.NewPolicy()
	policy.Replace(permissions)
	return policy, nil
}
