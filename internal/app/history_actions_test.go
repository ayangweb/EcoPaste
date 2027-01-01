package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

type recordingWriter struct {
	payload     clipboard.WritePayload
	err         error
	changeCount int
}

func (w *recordingWriter) Write(payload clipboard.WritePayload) (int, bool, error) {
	w.payload = payload
	if w.err != nil {
		return 0, false, w.err
	}
	w.changeCount++
	return w.changeCount, true, nil
}

func TestReuseActionsPreserveRepresentations(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	previousTrusted := inputTrusted
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted = previousTrusted })
	writer := &recordingWriter{}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:      db,
			images:  storage.NewImageStore(filepath.Join(root, "resources")),
			service: &clipboard.Service{DB: db, Writer: writer},
		},
	}
	ctx := context.Background()
	plain := "rich text"
	sub := database.SubHTML
	htmlID, _, err := db.Upsert(ctx, &database.Item{
		Kind:       database.KindText,
		SubKind:    &sub,
		Content:    "<b>rich text</b>",
		SearchText: &plain,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.CopyPlain(ctx, htmlID); err != nil {
		t.Fatal(err)
	}
	if writer.payload.Text != plain || writer.payload.HTML != "" {
		t.Errorf("copy plain payload = %+v", writer.payload)
	}
	if _, err := model.Copy(ctx, htmlID); err != nil {
		t.Fatal(err)
	}
	if writer.payload.Text != plain || writer.payload.HTML != "<b>rich text</b>" {
		t.Errorf("copy rich payload = %+v", writer.payload)
	}

	files := "/tmp/a\n/tmp/b"
	fileID, _, err := db.Upsert(ctx, &database.Item{
		Kind:    database.KindFiles,
		Content: files,
	})
	if err != nil {
		t.Fatal(err)
	}
	paste, hide, err := model.Activate(ctx, fileID)
	if err != nil {
		t.Fatal(err)
	}
	if !paste || !hide {
		t.Errorf("activate files returned paste=%v hide=%v", paste, hide)
	}
	if writer.payload.Text != "" || len(writer.payload.Files) != 2 || writer.payload.Files[0] != "/tmp/a" || writer.payload.Files[1] != "/tmp/b" {
		t.Errorf("files payload = %+v", writer.payload)
	}

	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"content": map[string]any{
			"copyThenHideWindow": true,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	writer.payload = clipboard.WritePayload{}
	if _, _, err := model.Activate(ctx, fileID); err != nil {
		t.Fatal(err)
	}
	if writer.payload.Text != "" || len(writer.payload.Files) != 2 || writer.payload.Files[0] != "/tmp/a" || writer.payload.Files[1] != "/tmp/b" {
		t.Errorf("files payload with hide enabled = %+v", writer.payload)
	}
	hide, err = model.Copy(ctx, htmlID)
	if err != nil {
		t.Fatal(err)
	}
	if !hide {
		t.Error("copy did not request hiding the panel")
	}

	before, err := db.FindByID(ctx, htmlID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := model.Activate(ctx, htmlID); err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, htmlID)
	if err != nil {
		t.Fatal(err)
	}
	if after.UseCount != before.UseCount || !after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("internal paste changed usage fields: before=%+v after=%+v", before, after)
	}

}

func TestPastePlainSourceAppForcesPlainText(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	previousTrusted := inputTrusted
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted = previousTrusted })
	source := clipboard.SourceApp{ID: "com.example.terminal", Name: "Terminal"}
	var target macos.AppInfo
	previousFrontmost := frontmostApp
	frontmostApp = func() macos.AppInfo { return target }
	t.Cleanup(func() { frontmostApp = previousFrontmost })

	policy := sourceapp.NewPolicy()
	writer := &recordingWriter{}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:         db,
			images:     storage.NewImageStore(filepath.Join(root, "resources")),
			service:    &clipboard.Service{DB: db, Writer: writer, SourceApps: policy},
			sourceApps: policy,
		},
	}
	ctx := context.Background()
	for _, payload := range []clipboard.Payload{
		{Text: "rich text", HTML: "<b>rich text</b>"},
		{Text: "rich text", RTF: `{\rtf1 rich text}`},
	} {
		target = macos.AppInfo{BundleID: source.ID, Name: source.Name}
		policy.Apply(sourceapp.Permission{AppID: source.ID, Mode: sourceapp.ModePastePlain, Origin: sourceapp.OriginUser})
		id, captured, err := model.runtime.service.Capture(ctx, payload, source)
		if err != nil || !captured {
			t.Fatalf("paste-only rule prevented capture: %v", err)
		}
		for _, test := range []struct {
			mode  sourceapp.Mode
			plain bool
		}{
			{sourceapp.ModePastePlain, true},
			{sourceapp.ModeCopyPlain, false},
			{sourceapp.ModeCopyPlain | sourceapp.ModePastePlain, true},
			{sourceapp.ModeBlockCapture | sourceapp.ModeBlockWake | sourceapp.ModePastePlain, true},
		} {
			policy.Apply(sourceapp.Permission{AppID: source.ID, Mode: test.mode, Origin: sourceapp.OriginUser})
			writer.payload = clipboard.WritePayload{}
			if _, _, err := model.Activate(ctx, id); err != nil {
				t.Fatal(err)
			}
			want := payload
			if test.plain {
				want = clipboard.Payload{Text: payload.Text}
			}
			if writer.payload.Text != want.Text || writer.payload.HTML != want.HTML || writer.payload.RTF != want.RTF {
				t.Errorf("mode %v applied the wrong paste formatting", test.mode)
			}
			writer.payload = clipboard.WritePayload{}
			if _, err := model.Copy(ctx, id); err != nil {
				t.Fatal(err)
			}
			if writer.payload.HTML != payload.HTML || writer.payload.RTF != payload.RTF {
				t.Errorf("mode %v changed copying a saved item", test.mode)
			}
		}

		target = macos.AppInfo{BundleID: "com.example.other", Name: "Other"}
		writer.payload = clipboard.WritePayload{}
		if _, _, err := model.Activate(ctx, id); err != nil {
			t.Fatal(err)
		}
		if writer.payload.HTML != payload.HTML || writer.payload.RTF != payload.RTF {
			t.Error("paste into an unrestricted app inherited the original source rule")
		}
	}
}

func TestActivatePlainPastesTextAsPlainText(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	previousTrusted := inputTrusted
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted = previousTrusted })
	var target macos.AppInfo
	previousFrontmost := frontmostApp
	frontmostApp = func() macos.AppInfo { return target }
	t.Cleanup(func() { frontmostApp = previousFrontmost })

	policy := sourceapp.NewPolicy()
	writer := &recordingWriter{}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:         db,
			images:     storage.NewImageStore(filepath.Join(root, "resources")),
			service:    &clipboard.Service{DB: db, Writer: writer, SourceApps: policy},
			sourceApps: policy,
		},
	}
	ctx := context.Background()
	source := clipboard.SourceApp{ID: "com.example.editor", Name: "Editor"}
	id, captured, err := model.runtime.service.Capture(ctx, clipboard.Payload{
		Text: "rich text",
		HTML: "<b>rich text</b>",
	}, source)
	if err != nil || !captured {
		t.Fatalf("capture = (%q, %v, %v)", id, captured, err)
	}
	target = macos.AppInfo{BundleID: "com.example.other", Name: "Other"}

	writer.payload = clipboard.WritePayload{}
	if _, _, err := model.Activate(ctx, id); err != nil {
		t.Fatal(err)
	}
	if writer.payload.HTML != "<b>rich text</b>" {
		t.Fatalf("normal paste lost rich representation: %+v", writer.payload)
	}

	writer.payload = clipboard.WritePayload{}
	if _, _, err := model.ActivatePlain(ctx, id); err != nil {
		t.Fatal(err)
	}
	if writer.payload.Text != "rich text" || writer.payload.HTML != "" || writer.payload.RTF != "" {
		t.Fatalf("plain activate payload = %+v", writer.payload)
	}

	files := "/tmp/a\n/tmp/b"
	fileID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindFiles, Content: files})
	if err != nil {
		t.Fatal(err)
	}
	writer.payload = clipboard.WritePayload{}
	if _, _, err := model.ActivatePlain(ctx, fileID); err != nil {
		t.Fatal(err)
	}
	if writer.payload.Text != "" || len(writer.payload.Files) != 2 || writer.payload.Files[0] != "/tmp/a" || writer.payload.Files[1] != "/tmp/b" {
		t.Fatalf("plain activate files payload = %+v", writer.payload)
	}
}

func TestClickActionModes(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	previousTrusted := inputTrusted
	inputTrusted = func() bool { return true }
	t.Cleanup(func() { inputTrusted = previousTrusted })
	writer := &recordingWriter{}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:      db,
			images:  storage.NewImageStore(filepath.Join(root, "resources")),
			service: &clipboard.Service{DB: db, Writer: writer},
		},
	}
	ctx := context.Background()
	content := "click text"
	id, _, err := db.Upsert(ctx, &database.Item{
		Kind:    database.KindText,
		Content: content,
	})
	if err != nil {
		t.Fatal(err)
	}
	setMode := func(value string) {
		t.Helper()
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"content": map[string]any{"autoPaste": value}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		mode         settings.AutoPaste
		singleWrites bool
		singlePastes bool
		doubleWrites bool
		doublePastes bool
	}{
		{settings.AutoPasteDisabled, false, false, false, false},
		{settings.AutoPasteSingleClickCopy, true, false, false, false},
		{settings.AutoPasteSingleClickPaste, true, true, false, false},
		{settings.AutoPasteDoubleClickCopy, false, false, true, false},
		{settings.AutoPasteDoubleClickPaste, false, false, true, true},
	}
	for _, tc := range cases {
		setMode(string(tc.mode))
		clicks := model.PanelOptions().Behavior
		wantPaste := tc.singlePastes || tc.doublePastes
		if clicks.SingleClick != tc.singleWrites || clicks.DoubleClick != tc.doubleWrites || clicks.Paste != wantPaste {
			t.Errorf("%s click behavior = %+v", tc.mode, clicks)
		}
		writer.payload = clipboard.WritePayload{}
		paste, _, err := model.ActivateSingleClick(ctx, id)
		if err != nil {
			t.Fatalf("%s single click: %v", tc.mode, err)
		}
		if wrote := writer.payload.Text == content; wrote != tc.singleWrites || paste != tc.singlePastes {
			t.Errorf("%s single click wrote=%t paste=%t", tc.mode, wrote, paste)
		}
		writer.payload = clipboard.WritePayload{}
		paste, _, err = model.ActivateDoubleClick(ctx, id)
		if err != nil {
			t.Fatalf("%s double click: %v", tc.mode, err)
		}
		if wrote := writer.payload.Text == content; wrote != tc.doubleWrites || paste != tc.doublePastes {
			t.Errorf("%s double click wrote=%t paste=%t", tc.mode, wrote, paste)
		}
	}
}
