package clipboard

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testService(t *testing.T, cfg settings.Clipboard) (*Service, *database.DB, *storage.ImageStore) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "db", "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	return &Service{
		DB:         db,
		Images:     images,
		Settings:   func() settings.Clipboard { return cfg },
		SourceApps: sourceapp.NewPolicy(),
	}, db, images
}

func TestCaptureStoresTextAndDeduplicates(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	source := SourceApp{ID: "com.example.app", Name: "Example"}

	id, changed, err := svc.Capture(ctx, Payload{Text: "hello world"}, source)
	if err != nil {
		t.Fatal(err)
	}
	if !changed || id == "" {
		t.Fatalf("changed = %v id = %q", changed, id)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindText || item.Content != "hello world" {
		t.Errorf("item = %+v", item)
	}
	if item.SourceAppID == nil || *item.SourceAppID != source.ID {
		t.Errorf("source = %v", item.SourceAppID)
	}
	if item.UseCount != 1 || item.CreatedAt.IsZero() || !item.UpdatedAt.Equal(item.CreatedAt) {
		t.Errorf("new item timestamps/use count = %+v", item)
	}
	createdAt := item.CreatedAt

	id, _, err = svc.Capture(ctx, Payload{Text: "hello world"}, source)
	if err != nil {
		t.Fatal(err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("duplicate created another row: %+v", page)
	}
	if again, _ := db.FindByID(ctx, id); again.UseCount != 2 {
		t.Errorf("use count = %d, want 2", again.UseCount)
	} else if !again.CreatedAt.Equal(createdAt) {
		t.Errorf("duplicate capture changed created_at: %v -> %v", createdAt, again.CreatedAt)
	}
}

func TestCaptureDetailedDistinguishesNewAndRepeatedContent(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	createdAt := time.Now().UTC().Add(-time.Hour)
	seed := &database.Item{
		Kind:      database.KindText,
		Content:   "repeat me",
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
		UseCount:  1,
	}
	id, duplicate, err := db.Upsert(ctx, seed)
	if err != nil || duplicate {
		t.Fatalf("seed upsert duplicate=%t err=%v", duplicate, err)
	}

	gotID, changed, deduplicated, err := svc.CaptureDetailed(ctx, Payload{Text: "repeat me"}, SourceApp{})
	if err != nil || !changed || !deduplicated || gotID != id {
		t.Fatalf("repeat capture id=%q changed=%t duplicate=%t err=%v", gotID, changed, deduplicated, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !item.CreatedAt.Equal(createdAt) || !item.UpdatedAt.After(createdAt) || item.UseCount != 2 {
		t.Fatalf("repeat capture fields = %+v", item)
	}

	newID, changed, deduplicated, err := svc.CaptureDetailed(ctx, Payload{Text: "new content"}, SourceApp{})
	if err != nil || !changed || deduplicated || newID == "" {
		t.Fatalf("new capture id=%q changed=%t duplicate=%t err=%v", newID, changed, deduplicated, err)
	}
	newItem, err := db.FindByID(ctx, newID)
	if err != nil {
		t.Fatal(err)
	}
	if newItem.UseCount != 1 || newItem.CreatedAt.IsZero() || !newItem.UpdatedAt.Equal(newItem.CreatedAt) {
		t.Fatalf("new capture fields = %+v", newItem)
	}
}

func TestBlockCaptureAppsAreNotCaptured(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	svc.SourceApps.Replace([]sourceapp.Permission{
		{AppID: "com.example.blockCapture", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser},
		{AppID: "com.example.blockBoth", Mode: sourceapp.ModeBlockCapture | sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
		{AppID: "com.example.blockWake", Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser},
		{AppID: "com.example.pasteOnly", Mode: sourceapp.ModeBlockCapture | sourceapp.ModePastePlain, Origin: sourceapp.OriginUser},
	})
	ctx := context.Background()
	for _, id := range []string{"com.example.blockCapture", "com.example.blockBoth", "com.example.pasteOnly"} {
		if _, changed, err := svc.Capture(ctx, Payload{Text: "secret"}, SourceApp{ID: id}); err != nil || changed {
			t.Errorf("%s: changed = %v err = %v", id, changed, err)
		}
	}
	// Blocking wake alone still records the content.
	if _, changed, err := svc.Capture(ctx, Payload{Text: "still captured"}, SourceApp{ID: "com.example.blockWake"}); err != nil || !changed {
		t.Fatalf("block wake app: changed = %v err = %v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 {
		t.Errorf("recorded %d rows, want only the block-wake app", page.Total)
	}
}

func TestDefaultPasswordAppsAreNotCaptured(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("password-manager defaults only apply on macOS")
	}
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	svc.SourceApps = sourceapp.NewPolicy()
	svc.SourceApps.Replace(sourceapp.Defaults())
	ctx := context.Background()
	for _, id := range []string{"com.apple.keychainaccess", "com.apple.Passwords"} {
		if _, changed, err := svc.Capture(ctx, Payload{Text: "secret from " + id}, SourceApp{ID: id}); err != nil || changed {
			t.Errorf("%s: changed = %v err = %v", id, changed, err)
		}
	}
	if _, changed, err := svc.Capture(ctx, Payload{Text: "normal"}, SourceApp{ID: "com.example.editor"}); err != nil || !changed {
		t.Fatalf("normal app: changed = %v err = %v", changed, err)
	}
	page, err := db.Page(context.Background(), database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 {
		t.Errorf("recorded %d rows, want only the normal app", page.Total)
	}
}

func TestSecretCapturePolicy(t *testing.T) {
	secret := "sk-" + strings.Repeat("z", 32)
	ctx := context.Background()

	cfg := settings.Default().Clipboard
	cfg.Sensitive.Handling = settings.SecretHandlingSkip
	svc, db, _ := testService(t, cfg)
	if _, changed, err := svc.Capture(ctx, Payload{Text: secret}, SourceApp{}); err != nil || changed {
		t.Fatalf("excluded secret: changed = %v err = %v", changed, err)
	}
	page, err := db.Page(ctx, database.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 {
		t.Errorf("excluded secret created %d rows", page.Total)
	}

	cfg.Sensitive.Handling = settings.SecretHandlingMask
	svc.Settings = func() settings.Clipboard { return cfg }
	id, changed, err := svc.Capture(ctx, Payload{Text: secret}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("collected secret: changed = %v err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !item.IsSensitive {
		t.Error("secret was not marked sensitive")
	}

	source := SourceApp{ID: "com.example.editor", Name: "Editor"}
	svc.SourceApps.Apply(sourceapp.Permission{
		AppID: source.ID, Mode: sourceapp.ModeSkipSensitive | sourceapp.ModeCopyPlain, Origin: sourceapp.OriginUser,
	})
	if _, changed, err := svc.Capture(ctx, Payload{Text: secret, HTML: "<b>content</b>"}, source); err != nil || changed {
		t.Fatalf("source rule allowed a sensitive repeat: changed=%v err=%v", changed, err)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil || after == nil || after.UseCount != item.UseCount || !after.UpdatedAt.Equal(item.UpdatedAt) {
		t.Fatalf("skipped repeat changed history: %v", err)
	}
	cfg.Sensitive.Handling = settings.SecretHandlingSkip
	svc.SourceApps.Apply(sourceapp.Permission{
		AppID: source.ID, Mode: sourceapp.ModeCopyPlain | sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser,
	})
	if _, changed, err := svc.Capture(ctx, Payload{Text: secret}, source); err != nil || changed {
		t.Fatalf("source rules overrode global skip: changed=%v err=%v", changed, err)
	}
}

func TestCaptureKeepsMostSpecificRepresentation(t *testing.T) {
	for _, test := range []struct {
		name    string
		payload Payload
		subKind database.SubKind
	}{
		{name: "html before rtf", payload: Payload{Text: "plain", HTML: "<b>html</b>", RTF: "{\\rtf1 rtf}"}, subKind: database.SubHTML},
		{name: "rtf before plain", payload: Payload{Text: "plain", RTF: "{\\rtf1 rtf}"}, subKind: database.SubRTF},
		{name: "plain only", payload: Payload{Text: "plain"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := settings.Default().Clipboard
			svc, db, _ := testService(t, cfg)
			ctx := context.Background()
			id, _, err := svc.Capture(ctx, test.payload, SourceApp{})
			if err != nil {
				t.Fatal(err)
			}
			item, _ := db.FindByID(ctx, id)
			if test.subKind == "" {
				if item.SubKind != nil {
					t.Fatalf("sub kind = %v, want plain text", item.SubKind)
				}
			} else if item.SubKind == nil || *item.SubKind != test.subKind {
				t.Fatalf("sub kind = %v, want %s", item.SubKind, test.subKind)
			}
			if item.SearchText == nil || *item.SearchText != "plain" {
				t.Errorf("search text = %v", item.SearchText)
			}
		})
	}
}

func TestCaptureImage(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, images := testService(t, cfg)
	ctx := context.Background()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	id, changed, err := svc.Capture(ctx, Payload{PNG: buf.Bytes()}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed = %v err = %v", changed, err)
	}
	item, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != database.KindImage || item.Width == nil || *item.Width != 2 {
		t.Errorf("item = %+v", item)
	}
	if _, err := os.Stat(images.OriginPath(item.Content)); err != nil {
		t.Errorf("image not stored: %v", err)
	}
}

func TestCaptureFiles(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, changed, err := svc.Capture(ctx, Payload{Files: []string{file, dir}}, SourceApp{})
	if err != nil || !changed {
		t.Fatalf("changed = %v err = %v", changed, err)
	}
	item, _ := db.FindByID(ctx, id)
	if item.Kind != database.KindFiles {
		t.Fatalf("kind = %q", item.Kind)
	}
	if item.FileTypes == nil || *item.FileTypes != "f,d" {
		t.Errorf("file types = %v", item.FileTypes)
	}
	if got := DecodeFiles(item.Content); len(got) != 2 {
		t.Errorf("paths = %v", got)
	}
}

func TestCaptureCachesIconsOnlyForAcceptedFileRepresentation(t *testing.T) {
	for _, test := range []struct {
		name     string
		files    bool
		blocked  bool
		kind     database.Kind
		wantIcon int
	}{
		{name: "files", files: true, kind: database.KindFiles, wantIcon: 1},
		{name: "image without files", kind: database.KindImage},
		{name: "capture blocked", files: true, blocked: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := settings.Default().Clipboard
			svc, db, _ := testService(t, cfg)
			if test.blocked {
				svc.SourceApps.Replace([]sourceapp.Permission{
					{AppID: "com.example.blocked", Mode: sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser},
				})
			}
			ctx := context.Background()
			paths := []string{filepath.Join(t.TempDir(), "note.txt")}
			calls := 0
			svc.CacheFileIcons = func(gotCtx context.Context, got []string) {
				calls++
				if gotCtx != ctx || !slices.Equal(got, paths) {
					t.Errorf("cache received context=%v, paths=%q", gotCtx, got)
				}
				page, err := db.Page(ctx, database.Query{})
				if err != nil || len(page.Items) != 1 || page.Items[0].Kind != database.KindFiles {
					t.Errorf("icon cache ran before file history persisted: page=%+v, err=%v", page, err)
				}
			}
			payload := Payload{
				Text: "a file and other representations",
				PNG:  ingestFixturePNG(t),
			}
			if test.files {
				payload.Files = paths
			}
			id, captured, err := svc.Capture(ctx, payload, SourceApp{ID: "com.example.blocked"})
			if err != nil || captured != !test.blocked {
				t.Fatalf("capture accepted=%t, err=%v", captured, err)
			}
			if calls != test.wantIcon {
				t.Errorf("cache calls = %d, want %d", calls, test.wantIcon)
			}
			if captured {
				item, err := db.FindByID(ctx, id)
				if err != nil || item.Kind != test.kind {
					t.Errorf("captured item = %+v, err=%v; want kind %s", item, err, test.kind)
				}
			}
		})
	}
}

func TestCaptureDoesNotCacheIconsWhenPersistenceFails(t *testing.T) {
	svc, db, _ := testService(t, settings.Default().Clipboard)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	svc.CacheFileIcons = func(context.Context, []string) {
		t.Error("icon cache ran for failed capture")
	}
	if _, captured, err := svc.Capture(context.Background(), Payload{Files: []string{"/tmp/note.txt"}}, SourceApp{}); err == nil || captured {
		t.Errorf("failed persistence accepted=%t, err=%v", captured, err)
	}
}

func TestTextSizeLimit(t *testing.T) {
	svc, _, _ := testService(t, settings.Default().Clipboard)
	svc.policy.maxTextBytes = 1 << 20
	big := strings.Repeat("x", 1024*1024+1)
	if _, changed, err := svc.Capture(context.Background(), Payload{Text: big}, SourceApp{}); err != nil || changed {
		t.Fatalf("changed = %v err = %v", changed, err)
	}
}

func TestImageSizeLimit(t *testing.T) {
	svc, _, _ := testService(t, settings.Default().Clipboard)
	svc.policy.maxImageBytes = 1 << 20
	big := make([]byte, 1024*1024+1)
	if _, changed, err := svc.Capture(context.Background(), Payload{PNG: big}, SourceApp{}); err != nil || changed {
		t.Fatalf("changed = %v err = %v", changed, err)
	}
}

type fakeSource struct {
	count   atomic.Int64
	payload Payload
}

func (f *fakeSource) ChangeCount() int { return int(f.count.Load()) }

func (f *fakeSource) Read() (Payload, SourceApp, error) {
	return f.payload, SourceApp{ID: "fake", Name: "Fake"}, nil
}

func TestWatcherReportsChangesOnly(t *testing.T) {
	source := &fakeSource{payload: Payload{Text: "new"}}
	captured := make(chan string, 4)
	w := &Watcher{
		Source:   source,
		Interval: 10 * time.Millisecond,
		Capture: func(_ context.Context, payload Payload, _ SourceApp) {
			captured <- payload.Text
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	time.Sleep(30 * time.Millisecond)
	select {
	case text := <-captured:
		t.Fatalf("watcher captured the initial pasteboard: %q", text)
	default:
	}
	source.count.Add(1)
	select {
	case text := <-captured:
		if text != "new" {
			t.Fatalf("text = %q", text)
		}
	case <-time.After(time.Second):
		t.Fatal("watcher did not report a change")
	}
}

type fakeWriter struct {
	payload     WritePayload
	calls       int
	changeCount int
}

func (f *fakeWriter) Write(p WritePayload) (int, bool, error) {
	f.calls++
	f.payload = p
	f.changeCount++
	return f.changeCount, true, nil
}

func TestBuildWritePreservesRepresentations(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, _, _ := testService(t, cfg)
	plain := "plain"
	html := database.SubHTML
	text := &database.Item{Kind: database.KindText, Content: "<b>plain</b>", SearchText: &plain, SubKind: &html}

	got, err := svc.BuildWrite(text, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "plain" || got.HTML != "<b>plain</b>" || got.RTF != "" {
		t.Errorf("write = %+v", got)
	}
	got, err = svc.BuildWrite(text, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "plain" || got.HTML != "" {
		t.Errorf("plain write = %+v", got)
	}

	files := "/a\n/b"
	got, err = svc.BuildWrite(&database.Item{Kind: database.KindFiles, Content: files}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 2 || got.Files[1] != "/b" {
		t.Errorf("files = %v", got.Files)
	}
	got, err = svc.BuildWrite(&database.Item{Kind: database.KindFiles, Content: files}, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "" || len(got.Files) != 2 || got.Files[0] != "/a" || got.Files[1] != "/b" {
		t.Errorf("plain text option changed files = %+v", got)
	}
}

func TestCapturePreservesTextWhitespace(t *testing.T) {
	cfg := settings.Default().Clipboard
	svc, db, _ := testService(t, cfg)
	ctx := context.Background()
	for _, tc := range []struct{ input, summary string }{
		{"\r\n\t ", "↵⇥␣"},
		{"  code\n", "code"},
		{"\n", "↵"},
	} {
		id, changed, err := svc.Capture(ctx, Payload{Text: tc.input}, SourceApp{})
		if err != nil || !changed {
			t.Fatalf("capture %q = %q, %t, %v", tc.input, id, changed, err)
		}
		item, err := db.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if item.Content != tc.input {
			t.Errorf("content = %q, want %q", item.Content, tc.input)
		}
		if item.SearchText == nil || *item.SearchText != strings.TrimSpace(tc.input) {
			t.Errorf("search text = %v, want %q", item.SearchText, strings.TrimSpace(tc.input))
		}
		if item.Summary == nil || *item.Summary != tc.summary {
			t.Errorf("summary = %v, want %q", item.Summary, tc.summary)
		}
		for _, plainText := range []bool{false, true} {
			write, err := svc.BuildWrite(item, plainText)
			if err != nil {
				t.Fatal(err)
			}
			if write.Text != tc.input {
				t.Errorf("write plain=%t text = %q, want %q", plainText, write.Text, tc.input)
			}
		}
	}
	if _, changed, err := svc.Capture(ctx, Payload{Text: ""}, SourceApp{}); err != nil || changed {
		t.Errorf("empty text capture = changed %t, %v", changed, err)
	}
}

func TestWriteItemsSuppressTheirOwnEventsAndAllowExternalRepeats(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload Payload
	}{
		{name: "text", payload: Payload{Text: "round trip"}},
		{name: "rich text", payload: Payload{Text: "rich text", HTML: "<b>rich text</b>"}},
		{name: "files", payload: Payload{Files: []string{"/tmp/a", "/tmp/b"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := settings.Default().Clipboard
			svc, db, _ := testService(t, cfg)
			svc.Guard = NewGuard()
			writer := &fakeWriter{}
			svc.Writer = writer
			ctx := context.Background()
			id, _, err := svc.Capture(ctx, tc.payload, SourceApp{})
			if err != nil {
				t.Fatal(err)
			}
			item, err := db.FindByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			before := *item
			source := &pollSource{count: writer.changeCount, payload: tc.payload}
			watcher := &Watcher{
				Source: source,
				Guard:  svc.Guard,
				Capture: func(ctx context.Context, payload Payload, source SourceApp) {
					if _, _, err := svc.Capture(ctx, payload, source); err != nil {
						t.Errorf("capture: %v", err)
					}
				},
			}
			if read, err := watcher.Poll(ctx); err != nil || read {
				t.Fatalf("initial poll = %t, %v", read, err)
			}
			if err := svc.WriteItem(ctx, item, false); err != nil {
				t.Fatal(err)
			}
			source.count = writer.changeCount
			source.payload = Payload(writer.payload)
			if read, err := watcher.Poll(ctx); err != nil || read {
				t.Fatalf("internal write poll = %t, %v", read, err)
			}
			afterWrite, err := db.FindByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if afterWrite.UseCount != before.UseCount || !afterWrite.CreatedAt.Equal(before.CreatedAt) || !afterWrite.UpdatedAt.Equal(before.UpdatedAt) {
				t.Fatalf("internal write changed row: before=%+v after=%+v", before, afterWrite)
			}
			source.count++
			if read, err := watcher.Poll(ctx); err != nil || !read {
				t.Fatalf("external repeat poll = %t, %v", read, err)
			}
			afterRepeat, err := db.FindByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if afterRepeat.UseCount != before.UseCount+1 || !afterRepeat.CreatedAt.Equal(before.CreatedAt) || !afterRepeat.UpdatedAt.After(before.UpdatedAt) {
				t.Fatalf("external repeat fields: before=%+v after=%+v", before, afterRepeat)
			}
		})
	}
}

func TestWriteItemHonorsCanceledContext(t *testing.T) {
	writer := &fakeWriter{}
	svc := &Service{Writer: writer}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.WriteItem(ctx, &database.Item{Kind: database.KindText, Content: "text"}, false)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WriteItem error = %v, want context.Canceled", err)
	}
	if writer.calls != 0 {
		t.Fatalf("writer called %d times after cancellation", writer.calls)
	}
}
