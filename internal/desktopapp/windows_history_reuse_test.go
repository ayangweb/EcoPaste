//go:build windows

package desktopapp

import (
	"context"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestWindowsHistoryReuseUpdatesUsageAndOrderWhenEnabled(t *testing.T) {
	env := newAboutTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := env.store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"updateOnReuse": true}}}); err != nil {
		t.Fatal(err)
	}
	created := time.Now().UTC().Add(-2 * time.Hour)
	olderID, _, err := env.db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "older", CreatedAt: created, UpdatedAt: created})
	if err != nil {
		t.Fatal(err)
	}
	newerID, _, err := env.db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "newer", CreatedAt: created.Add(time.Hour), UpdatedAt: created.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	history := &windowsHistory{db: env.db, store: env.store, images: env.images, runtime: env.runtime, changed: env.runtime.changed}
	pasteCalls := 0
	history.onPaste = func(context.Context) error { pasteCalls++; return nil }
	drain := func() {
		for {
			select {
			case <-env.runtime.changed:
			default:
				return
			}
		}
	}
	expectSignal := func(t *testing.T, want bool) {
		t.Helper()
		select {
		case <-env.runtime.changed:
			if !want {
				t.Fatal("reuse signaled a list refresh for createdAt sort")
			}
		default:
			if want {
				t.Fatal("reuse did not signal a list refresh")
			}
		}
	}
	waitPast := func(ts time.Time) {
		for !time.Now().UTC().After(ts) {
			time.Sleep(time.Millisecond)
		}
	}

	drain()
	if err := history.Copy(ctx, olderID, false); err != nil {
		t.Fatal(err)
	}
	afterCopy, err := env.db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterCopy.UseCount != 2 || !afterCopy.UpdatedAt.After(created) {
		t.Fatalf("copy usage = %+v", afterCopy)
	}
	expectSignal(t, true)
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != olderID {
		t.Fatalf("updatedAt order = %+v", page.Items)
	}

	waitPast(afterCopy.UpdatedAt)
	drain()
	if err := history.Paste(ctx, olderID); err != nil {
		t.Fatal(err)
	}
	if pasteCalls != 1 {
		t.Fatalf("paste calls = %d, want 1", pasteCalls)
	}
	afterPaste, err := env.db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPaste.UseCount != 3 || !afterPaste.UpdatedAt.After(afterCopy.UpdatedAt) {
		t.Fatalf("paste usage = %+v", afterPaste)
	}
	expectSignal(t, true)

	if _, err := env.store.Update(map[string]any{"clipboard": map[string]any{"content": map[string]any{"sort": "createdAtDesc"}}}); err != nil {
		t.Fatal(err)
	}
	waitPast(afterPaste.UpdatedAt)
	drain()
	if err := history.Copy(ctx, olderID, true); err != nil {
		t.Fatal(err)
	}
	afterPlain, err := env.db.FindByID(ctx, olderID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPlain.UseCount != 4 || !afterPlain.UpdatedAt.After(afterPaste.UpdatedAt) {
		t.Fatalf("plain copy usage = %+v", afterPlain)
	}
	expectSignal(t, false)
	page, err = history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != newerID {
		t.Fatalf("createdAt order = %+v", page.Items)
	}
}
