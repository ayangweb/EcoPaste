package clipboard

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestRetentionCutoff(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		retention settings.Retention
		want      *time.Time
	}{
		{"disabled value", settings.Retention{Unit: settings.RetentionDays}, nil},
		{"forever", settings.Retention{Value: 7, Unit: settings.RetentionForever}, nil},
		{"hours", settings.Retention{Value: 2, Unit: settings.RetentionHours}, timePtr(now.Add(-2 * time.Hour))},
		{"days", settings.Retention{Value: 3, Unit: settings.RetentionDays}, timePtr(now.Add(-72 * time.Hour))},
		{"weeks", settings.Retention{Value: 1, Unit: settings.RetentionWeeks}, timePtr(now.Add(-7 * 24 * time.Hour))},
		{"months", settings.Retention{Value: 1, Unit: settings.RetentionMonths}, timePtr(now.Add(-30 * 24 * time.Hour))},
	}
	for _, tt := range tests {
		got := RetentionCutoff(tt.retention, now)
		if (got == nil) != (tt.want == nil) {
			t.Fatalf("%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got != nil && !got.Equal(*tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, *tt.want)
		}
	}
}

func timePtr(t time.Time) *time.Time { return &t }

func TestCleanupWithNoLimitsDoesNotAccessDatabase(t *testing.T) {
	service := &Service{Settings: func() settings.Clipboard { return settings.Default().Clipboard }}
	result, err := service.Cleanup(context.Background(), time.Now())
	if err != nil || result.Removed != 0 {
		t.Fatalf("disabled cleanup = %+v, %v", result, err)
	}
}

func TestCleanupRemovesExpiredImage(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.History.Retention = settings.Retention{Value: 1, Unit: settings.RetentionDays}
	svc, db, images := testService(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC()

	stored, err := images.StorePNG(cleanupPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	item := &database.Item{
		Kind:      database.KindImage,
		Content:   stored.FileName,
		CreatedAt: now.Add(-48 * time.Hour),
	}
	item.UpdatedAt = item.CreatedAt
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Cleanup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 {
		t.Errorf("removed = %d, want 1", result.Removed)
	}
	if _, err := images.Read(stored.FileName); err == nil {
		t.Error("image file still exists")
	}
}

func TestCleanupRemovesExpiredAlternateImage(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.History.Retention = settings.Retention{Value: 1, Unit: settings.RetentionDays}
	svc, db, images := testService(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC()

	stored, err := images.StorePNG(cleanupPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	item := &database.Item{
		Kind:      database.KindFiles,
		Content:   "/tmp/a",
		Formats:   []database.ItemFormat{{Kind: database.FormatImage, Content: stored.FileName}},
		CreatedAt: now.Add(-48 * time.Hour),
	}
	item.UpdatedAt = item.CreatedAt
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Cleanup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 1 {
		t.Errorf("removed = %d, want 1", result.Removed)
	}
	if _, err := images.Read(stored.FileName); err == nil {
		t.Error("alternate image file still exists")
	}
}

func TestStorageLimitBytes(t *testing.T) {
	if got := storageLimitBytes(0); got != 0 {
		t.Errorf("disabled limit = %d, want 0", got)
	}
	for _, gigabytes := range []uint32{1, 2, 4, 8, 16} {
		mb := gigabytes * 1024
		if got, want := storageLimitBytes(mb), int64(gigabytes)<<30; got != want {
			t.Errorf("%d GB limit = %d, want %d", gigabytes, got, want)
		}
	}
}

func TestCleanupByStorageKeepsNewest(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.History.MaxStorageMB = 1
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC()
	ids := make([]string, 0, 6)
	for index := range 6 {
		item := &database.Item{
			Kind:      database.KindText,
			Content:   strings.Repeat("x", 200_000) + strconv.Itoa(index),
			CreatedAt: now.Add(time.Duration(index) * time.Minute),
		}
		id, _, err := db.Upsert(ctx, item)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	before, err := svc.historyStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before <= 1<<20 {
		t.Fatalf("setup usage = %d, want above 1 MB", before)
	}
	result, err := svc.Cleanup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed == 0 {
		t.Fatal("storage cleanup removed nothing")
	}
	after, err := svc.historyStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after > 1<<20 {
		t.Errorf("usage after cleanup = %d, want at most %d", after, 1<<20)
	}
	newest, err := db.FindByID(ctx, ids[len(ids)-1])
	if err != nil {
		t.Fatal(err)
	}
	if newest == nil {
		t.Error("newest item was removed")
	}
	oldest, err := db.FindByID(ctx, ids[0])
	if err != nil {
		t.Fatal(err)
	}
	if oldest != nil {
		t.Error("oldest item was kept")
	}
}

func TestCleanupByStoragePreservesProtectedItems(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.History.MaxStorageMB = 1
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC()
	item := &database.Item{
		Kind:       database.KindText,
		Content:    strings.Repeat("x", 1_000_000),
		CreatedAt:  now.Add(-time.Hour),
		IsFavorite: true,
	}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(ctx, now); err != nil {
		t.Fatal(err)
	}
	kept, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if kept == nil {
		t.Error("protected item was removed by storage cleanup")
	}
}

func TestCleanupCombinesAllHistoryLimits(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.History.Retention = settings.Retention{Value: 1, Unit: settings.RetentionHours}
	cfg.History.MaxCount = 4
	cfg.History.MaxStorageMB = 1
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC()
	for index := range 8 {
		item := &database.Item{
			Kind:      database.KindText,
			Content:   strings.Repeat("x", 200_000) + strconv.Itoa(index),
			CreatedAt: now.Add(time.Duration(index-1) * time.Hour),
		}
		if index == 0 {
			item.CreatedAt = now.Add(-2 * time.Hour)
		}
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	result, err := svc.Cleanup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed == 0 {
		t.Fatal("combined cleanup removed nothing")
	}
	page, err := db.Page(ctx, database.Query{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total > 4 {
		t.Errorf("items after cleanup = %d, want at most 4", page.Total)
	}
	used, err := svc.historyStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if used > 1<<20 {
		t.Errorf("usage after cleanup = %d, want at most %d", used, 1<<20)
	}
}

func TestClearRemovesOnlyDeletedImageFiles(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, images := testService(t, cfg)
	ctx := context.Background()

	normal, err := images.StorePNG(cleanupPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	favorite, err := images.StorePNG(cleanupPNGSize(t, 3, 2))
	if err != nil {
		t.Fatal(err)
	}
	for _, stored := range []struct {
		image    string
		favorite bool
	}{
		{image: normal.FileName},
		{image: favorite.FileName, favorite: true},
	} {
		item := &database.Item{
			Kind: database.KindImage, Content: stored.image, IsFavorite: stored.favorite,
		}
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := svc.Clear(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := images.Read(normal.FileName); err == nil {
		t.Error("deleted image file still exists")
	}
	if _, err := images.Read(favorite.FileName); err != nil {
		t.Errorf("protected image file was removed: %v", err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || !page.Items[0].IsFavorite {
		t.Errorf("remaining items = %+v", page.Items)
	}

	if _, err := svc.Clear(ctx, true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := images.Read(favorite.FileName); err == nil {
		t.Error("favorite image file still exists after clearing all")
	}
}

func cleanupPNG(t *testing.T) []byte {
	return cleanupPNGSize(t, 2, 2)
}

func cleanupPNGSize(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
