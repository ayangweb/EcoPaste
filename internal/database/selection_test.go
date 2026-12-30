package database

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestMatchingItemsAndAtomicSelection(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t)
	group, err := db.CreateGroup(ctx, "Select")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for index := range 167 {
		value := fmt.Sprintf("batch-%03d", index)
		item := testItem(KindText, value, value)
		item.IsFavorite = index%2 == 0
		item.IsPinned = index == 14
		item.CreatedAt = time.Unix(100, 0)
		if index > 2 {
			item.GroupID = &group.ID
		}
		id, _, err := db.Upsert(ctx, item)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	yes := true
	for _, sort := range []Sort{SortCreatedAt, SortUseCount, ""} {
		q := Query{Keyword: "batch", Favorite: &yes, GroupID: &group.ID, Filter: "text", Sort: sort, Limit: 80}
		var matches []string
		if err := db.MatchingItems(ctx, q, func(item Item) { matches = append(matches, item.ID) }); err != nil {
			t.Fatal(err)
		}
		var paged []string
		for {
			page, err := db.Page(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range page.Items {
				paged = append(paged, item.ID)
			}
			if !page.HasMore {
				break
			}
			q.Offset = len(paged)
		}
		if !slices.Equal(matches, paged) || len(matches) != 82 || matches[0] != ids[14] {
			t.Errorf("selection diverges from pages for %s", sort)
		}
	}
	for _, set := range [][]string{nil, {ids[1], ids[2]}, {ids[1], ids[14]}, {ids[1], "missing"}, {ids[1], ids[1]}} {
		if _, err := db.DeleteSelection(ctx, set); !errors.Is(err, ErrSelectionChanged) {
			t.Fatalf("invalid deletion returned %v", err)
		}
		if item, err := db.FindByID(ctx, ids[1]); err != nil || item == nil {
			t.Fatal("failed delete committed a partial result")
		}
	}
	if err := db.SetFavorites(ctx, []string{ids[1], "missing"}, true); !errors.Is(err, ErrSelectionChanged) {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, ids[1])
	if err != nil || item.IsFavorite {
		t.Fatal("failed update committed a partial result")
	}
	if err := db.SetPins(ctx, ids, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetFavorites(ctx, ids, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroups(ctx, ids, "unknown"); err == nil {
		t.Fatal("invalid group accepted")
	}
	if err := db.SetGroups(ctx, ids, group.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroups(ctx, ids, ""); err != nil {
		t.Fatal(err)
	}
	item, err = db.FindByID(ctx, ids[14])
	if err != nil || item.GroupID != nil || item.IsFavorite || item.IsPinned || !item.UpdatedAt.Equal(item.CreatedAt) {
		t.Fatal("unexpected metadata or reuse time")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := db.DeleteSelection(canceled, ids); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	result, err := db.DeleteSelection(ctx, ids)
	if err != nil || result.Removed != int64(len(ids)) {
		t.Fatalf("deleted %d: %v", result.Removed, err)
	}
	page, err := db.Page(ctx, Query{Keyword: "batch"})
	if err != nil || page.Total != 0 {
		t.Fatal("stale search result after deletion")
	}
}

func TestLargeSelectionExceedsLegacyParameterLimit(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t)
	const count = 1200
	ids := make([]string, 0, count)
	for index := range count {
		value := fmt.Sprintf("bulk-%04d", index)
		item := testItem(KindText, value, value)
		item.CreatedAt = time.Unix(100, 0)
		id, _, err := db.Upsert(ctx, item)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	visited := 0
	if err := db.VisitSelection(ctx, ids, func(item Item) error {
		if item.ID != ids[visited] {
			t.Fatalf("selection order diverged at %d", visited)
		}
		visited++
		return nil
	}); err != nil || visited != count {
		t.Fatalf("visited %d: %v", visited, err)
	}
	if err := db.SetFavorites(ctx, ids, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DeleteSelection(ctx, ids); !errors.Is(err, ErrSelectionChanged) {
		t.Fatalf("protected large delete returned %v", err)
	}
	if err := db.SetFavorites(ctx, ids, false); err != nil {
		t.Fatal(err)
	}
	result, err := db.DeleteSelection(ctx, ids)
	if err != nil || result.Removed != count {
		t.Fatalf("deleted %d of %d: %v", result.Removed, count, err)
	}
}
