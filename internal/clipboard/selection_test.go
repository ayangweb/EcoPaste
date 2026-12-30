package clipboard

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestSelectionTransferWritesOnceInClickOrder(t *testing.T) {
	ctx := t.Context()
	cfg := settings.Default().Clipboard
	cfg.Content.UpdateOnReuse = true
	svc, db, _ := testService(t, cfg)
	writer := &fakeWriter{}
	svc.Writer = writer
	svc.Guard = NewGuard()
	rich, plain := database.SubHTML, "第一行"
	first, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "<b>第一行</b>", SubKind: &rich, SearchText: &plain})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "  second\t "})
	if err != nil {
		t.Fatal(err)
	}
	req := presentation.BatchRequest{Action: presentation.BatchPaste, IDs: []string{second, first}}
	if changed, err := svc.ApplyBatch(ctx, req); err != nil || !changed {
		t.Fatal(err)
	}
	if writer.calls != 1 || writer.payload.Text != "  second\t \n第一行" || writer.payload.HTML != "" {
		t.Fatal("merged clipboard does not match the selected plain text")
	}
	if err := svc.Guard.Synchronize(func(self func(int) bool) error {
		if !self(writer.changeCount) {
			t.Fatal("missing self write suppression")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	writer.err = errors.New("cannot write")
	if changed, err := svc.ApplyBatch(ctx, req); err == nil || changed {
		t.Fatal("write failure not propagated")
	}
	for _, id := range req.IDs {
		item, err := db.FindByID(ctx, id)
		if err != nil || item.UseCount != 2 {
			t.Fatal("incorrect reuse count")
		}
	}
	req.IDs = append(req.IDs, "missing")
	if _, err := svc.ApplyBatch(ctx, req); err == nil || writer.calls != 2 {
		t.Fatal("partial write after missing item")
	}
}
func TestSelectionReverseTransferReversesPayload(t *testing.T) {
	ctx := t.Context()
	cfg := settings.Default().Clipboard
	cfg.Content.UpdateOnReuse = true
	svc, db, _ := testService(t, cfg)
	writer := &fakeWriter{}
	svc.Writer = writer
	svc.Guard = NewGuard()
	first, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "first"})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "second"})
	if err != nil {
		t.Fatal(err)
	}
	req := presentation.BatchRequest{Action: presentation.BatchPaste, IDs: []string{second, first}, Reverse: true}
	if changed, err := svc.ApplyBatch(ctx, req); err != nil || !changed {
		t.Fatalf("reverse paste failed: changed=%v err=%v", changed, err)
	}
	if writer.payload.Text != "first\nsecond" {
		t.Fatalf("reverse paste text = %q", writer.payload.Text)
	}
	if !slices.Equal(req.IDs, []string{second, first}) {
		t.Fatalf("reverse transfer mutated request ids: %v", req.IDs)
	}
	for _, id := range req.IDs {
		item, err := db.FindByID(ctx, id)
		if err != nil || item.UseCount != 2 {
			t.Fatal("reverse transfer did not reuse every selected item")
		}
	}
	copyReq := presentation.BatchRequest{Action: presentation.BatchCopy, IDs: []string{first, second}, Reverse: true}
	if changed, err := svc.ApplyBatch(ctx, copyReq); err != nil || !changed {
		t.Fatalf("reverse copy failed: changed=%v err=%v", changed, err)
	}
	if writer.payload.Text != "second\nfirst" {
		t.Fatalf("reverse copy text = %q", writer.payload.Text)
	}
}

func TestSelectionFilesAndImageCleanup(t *testing.T) {
	ctx := t.Context()
	svc, db, images := testService(t, settings.Default().Clipboard)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.Capture(ctx, Payload{PNG: buf.Bytes()}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil || item == nil {
		t.Fatal("image missing")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	fileID, _, err := svc.Capture(ctx, Payload{Files: []string{file}}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	textID, _, err := svc.Capture(ctx, Payload{Text: "sample"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	store := storage.NewDragStore(root)
	if _, err := svc.SelectionPayload(ctx, []string{id, textID}, store); err == nil {
		t.Fatal("mixed transfer accepted")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("partial staging leaked")
	}
	payload, err := svc.SelectionPayload(ctx, []string{fileID, id}, store)
	if err != nil || len(payload.Files) != 2 || payload.Files[0] != file || payload.Files[1] == images.OriginPath(item.Content) {
		t.Fatalf("invalid staged files: %v", err)
	}
	if data, err := os.ReadFile(payload.Files[1]); err != nil || !bytes.Equal(data, buf.Bytes()) {
		t.Fatal("staging changed the image")
	}
	if _, err := svc.ApplyBatch(ctx, presentation.BatchRequest{Action: presentation.BatchDelete, IDs: []string{id, fileID}}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{images.OriginPath(item.Content), images.ThumbPath(item.Content)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("deleted image still present")
		}
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("source file was deleted")
	}
}

func TestSelectionBatchMoveRequiresExistingGroup(t *testing.T) {
	ctx := t.Context()
	svc, db, _ := testService(t, settings.Default().Clipboard)
	id, _, err := svc.Capture(ctx, Payload{Text: "move me"}, SourceApp{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyBatch(ctx, presentation.BatchRequest{Action: presentation.BatchMove, IDs: []string{id}, GroupID: "missing"}); err == nil {
		t.Fatal("batch move accepted a missing group")
	}
	item, err := db.FindByID(ctx, id)
	if err != nil || item == nil || item.GroupID != nil {
		t.Fatal("failed batch move changed the item")
	}
	group, err := db.CreateGroup(ctx, "Batch")
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.ApplyBatch(ctx, presentation.BatchRequest{Action: presentation.BatchMove, IDs: []string{id}, GroupID: group.ID}); err != nil || !changed {
		t.Fatalf("batch move failed: changed=%v err=%v", changed, err)
	}
	item, err = db.FindByID(ctx, id)
	if err != nil || item == nil || item.GroupID == nil || *item.GroupID != group.ID {
		t.Fatal("batch move did not apply the group")
	}
}
