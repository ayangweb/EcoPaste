package clipboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestWriteItemUpdatesUsageWhenReuseSettingEnabled(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Content.UpdateOnReuse = true
	svc, db, _ := testService(t, cfg)
	writer := &fakeWriter{}
	svc.Writer = writer
	ctx := context.Background()
	created := time.Now().UTC().Add(-time.Hour)
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "reuse me", CreatedAt: created, UpdatedAt: created,
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	before := *item
	updated, err := svc.WriteItem(ctx, item, false)
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Fatal("WriteItem reported no usage update")
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.UseCount != before.UseCount+1 || !after.UpdatedAt.After(before.UpdatedAt) || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("usage before=%+v after=%+v", before, after)
	}

	writer.err = errors.New("write failed")
	failedUpdated, err := svc.WriteItem(ctx, item, false)
	if err == nil || failedUpdated {
		t.Fatalf("failed WriteItem = %t, %v", failedUpdated, err)
	}
	failed, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if failed.UseCount != after.UseCount || !failed.UpdatedAt.Equal(after.UpdatedAt) {
		t.Fatalf("failed write changed usage: after=%+v failed=%+v", after, failed)
	}
}

func TestWriteTextWritesPlainTextThroughGuard(t *testing.T) {
	svc, _, _ := testService(t, settings.Default().Clipboard)
	writer := &fakeWriter{}
	svc.Writer = writer
	svc.Guard = NewGuard()

	if err := svc.WriteText(context.Background(), "plain text"); err != nil {
		t.Fatal(err)
	}
	if writer.calls != 1 || writer.payload.Text != "plain text" || writer.payload.HTML != "" || writer.payload.RTF != "" || len(writer.payload.PNG) != 0 || len(writer.payload.Files) != 0 {
		t.Fatalf("write calls=%d payload=%+v, want plain text only", writer.calls, writer.payload)
	}
	selfWrite := false
	if err := svc.Guard.Synchronize(func(isSelfWrite func(int) bool) error {
		selfWrite = isSelfWrite(writer.changeCount)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !selfWrite {
		t.Fatal("WriteText did not register its pasteboard change with the guard")
	}
}

func TestWriteItemPreservesUsageByDefault(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	svc.Writer = &fakeWriter{}
	ctx := context.Background()
	created := time.Now().UTC().Add(-time.Hour)
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "keep usage", CreatedAt: created, UpdatedAt: created,
	})
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.WriteItem(ctx, item, false)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Fatal("WriteItem updated usage while the setting is off")
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.UseCount != item.UseCount || !after.UpdatedAt.Equal(item.UpdatedAt) {
		t.Fatalf("usage changed with setting off: before=%+v after=%+v", item, after)
	}
}

func TestWriteItemKeepsPasteboardWriteWhenUsageUpdateFails(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Content.UpdateOnReuse = true
	svc, db, _ := testService(t, cfg)
	writer := &fakeWriter{}
	svc.Writer = writer
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	item := &database.Item{ID: "missing", Kind: database.KindText, Content: "still written"}
	updated, err := svc.WriteItem(context.Background(), item, false)
	if err != nil {
		t.Fatalf("WriteItem error = %v, want nil", err)
	}
	if updated {
		t.Fatal("WriteItem reported a usage update after a database failure")
	}
	if writer.calls != 1 {
		t.Fatalf("writer calls = %d, want 1", writer.calls)
	}
}
