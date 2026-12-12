package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestPasteActionsRequireAccessibilityButCopyDoesNot(t *testing.T) {
	model, id := filePreviewModel(t, []string{"/tmp/permission-test.txt"}, "f")
	writer := &recordingWriter{}
	model.runtime.service = &clipboard.Service{DB: model.runtime.db, Writer: writer}
	previous := inputTrusted
	granted := false
	inputTrusted = func() bool { return granted }
	t.Cleanup(func() { inputTrusted = previous })
	ctx := context.Background()
	for _, test := range []struct {
		name   string
		mode   settings.AutoPaste
		action func(context.Context, string) (bool, bool, error)
	}{
		{"keyboard", settings.AutoPasteDisabled, model.Activate},
		{"single click", settings.AutoPasteSingleClickPaste, model.ActivateSingleClick},
		{"double click", settings.AutoPasteDoubleClickPaste, model.ActivateDoubleClick},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := model.store.Update(map[string]any{
				"clipboard": map[string]any{"content": map[string]any{"autoPaste": test.mode}},
			}); err != nil {
				t.Fatal(err)
			}
			granted = false
			before := writer.changeCount
			paste, hide, err := test.action(ctx, id)
			if !errors.Is(err, keystroke.ErrPermission) || paste || hide {
				t.Fatalf("denied paste = (%t, %t, %v)", paste, hide, err)
			}
			if writer.changeCount != before {
				t.Error("denied paste changed the clipboard")
			}
			granted = true
			paste, hide, err = test.action(ctx, id)
			if err != nil || !paste || !hide || writer.changeCount != before+1 {
				t.Fatalf("authorized paste = (%t, %t, %v), writes = %d", paste, hide, err, writer.changeCount-before)
			}
		})
	}
	granted = false
	if _, err := model.Copy(ctx, id); err != nil {
		t.Fatalf("copy without accessibility: %v", err)
	}
	if got := writer.payload.Files; len(got) != 1 || got[0] != "/tmp/permission-test.txt" {
		t.Errorf("copied files = %v", got)
	}
	// Permission decisions must not mutate the stored file representation.
	item, err := model.runtime.db.FindByID(ctx, id)
	if err != nil || item == nil || item.Kind != database.KindFiles {
		t.Fatalf("stored file item = %+v, %v", item, err)
	}
}

func TestSendPasteUsesUpdatedAccessibilityGrant(t *testing.T) {
	previousTrusted, previousPost := inputTrusted, postPaste
	t.Cleanup(func() { inputTrusted, postPaste = previousTrusted, previousPost })
	granted := false
	inputTrusted = func() bool { return granted }
	calls := 0
	var postError error
	postPaste = func() error {
		calls++
		return postError
	}
	model := &historyModel{}
	for _, allowed := range []bool{false, true, false} {
		granted = allowed
		before := calls
		err := model.SendPaste()
		if !allowed {
			if !errors.Is(err, keystroke.ErrPermission) || calls != before {
				t.Errorf("denied SendPaste = %v, posted %d events", err, calls-before)
			}
		} else if err != nil || calls != before+1 {
			t.Errorf("authorized SendPaste = %v, posted %d events", err, calls-before)
		}
	}
	granted = true
	postError = errors.New("could not create event")
	if err := model.SendPaste(); !errors.Is(err, postError) {
		t.Errorf("posting error = %v, want %v", err, postError)
	}
}
