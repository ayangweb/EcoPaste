package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/keystroke"
)

func newPlainPasteTestModel() (*historyModel, *recordingWriter) {
	writer := &recordingWriter{}
	return &historyModel{
		runtime: &clipboardRuntime{
			service: &clipboard.Service{Writer: writer},
		},
	}, writer
}

func TestPastePlainTextWritesCurrentTextAndPastes(t *testing.T) {
	model, writer := newPlainPasteTestModel()
	previousTrusted, previousPaste, previousRead, previousWait := inputTrusted, postPaste, readClipboardText, waitModifiersReleased
	t.Cleanup(func() {
		inputTrusted, postPaste, readClipboardText, waitModifiersReleased = previousTrusted, previousPaste, previousRead, previousWait
	})
	read := false
	waitModifiersReleased = func(context.Context) error { return nil }
	readClipboardText = func() string {
		read = true
		return "plain text"
	}
	inputTrusted = func() bool { return true }
	pasted := false
	postPaste = func() error {
		pasted = true
		return nil
	}

	if err := model.PastePlainText(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !read {
		t.Fatal("clipboard text was not read")
	}
	if writer.payload.Text != "plain text" || writer.payload.HTML != "" || writer.payload.RTF != "" || len(writer.payload.PNG) != 0 || len(writer.payload.Files) != 0 {
		t.Fatalf("write payload = %+v, want plain text only", writer.payload)
	}
	if !pasted {
		t.Fatal("paste was not triggered after the plain-text write")
	}
}

func TestPastePlainTextRequiresAccessibilityBeforeTouchingClipboard(t *testing.T) {
	model, writer := newPlainPasteTestModel()
	previousTrusted, previousPaste, previousRead, previousWait := inputTrusted, postPaste, readClipboardText, waitModifiersReleased
	t.Cleanup(func() {
		inputTrusted, postPaste, readClipboardText, waitModifiersReleased = previousTrusted, previousPaste, previousRead, previousWait
	})
	touched := false
	waitModifiersReleased = func(context.Context) error { return nil }
	readClipboardText = func() string {
		touched = true
		return "text"
	}
	inputTrusted = func() bool { return false }
	postPaste = func() error {
		touched = true
		return nil
	}

	err := model.PastePlainText(context.Background())
	if !errors.Is(err, keystroke.ErrPermission) {
		t.Fatalf("error = %v, want %v", err, keystroke.ErrPermission)
	}
	if touched || !emptyPayload(writer.payload) {
		t.Fatalf("denied paste touched clipboard: touched=%v payload=%+v", touched, writer.payload)
	}
}

func TestPastePlainTextReportsEmptyClipboard(t *testing.T) {
	model, writer := newPlainPasteTestModel()
	previousTrusted, previousPaste, previousRead, previousWait := inputTrusted, postPaste, readClipboardText, waitModifiersReleased
	t.Cleanup(func() {
		inputTrusted, postPaste, readClipboardText, waitModifiersReleased = previousTrusted, previousPaste, previousRead, previousWait
	})
	waitModifiersReleased = func(context.Context) error { return nil }
	readClipboardText = func() string { return "" }
	inputTrusted = func() bool { return true }
	pasted := false
	postPaste = func() error {
		pasted = true
		return nil
	}

	err := model.PastePlainText(context.Background())
	if err == nil || err.Error() != i18n.T(i18n.NoticeNoText) {
		t.Fatalf("error = %v, want %q", err, i18n.T(i18n.NoticeNoText))
	}
	if !emptyPayload(writer.payload) || pasted {
		t.Fatalf("empty clipboard wrote or pasted: payload=%+v pasted=%v", writer.payload, pasted)
	}
}

func TestPastePlainTextDoesNotPasteWhenWriteFails(t *testing.T) {
	model, writer := newPlainPasteTestModel()
	previousTrusted, previousPaste, previousRead, previousWait := inputTrusted, postPaste, readClipboardText, waitModifiersReleased
	t.Cleanup(func() {
		inputTrusted, postPaste, readClipboardText, waitModifiersReleased = previousTrusted, previousPaste, previousRead, previousWait
	})
	waitModifiersReleased = func(context.Context) error { return nil }
	readClipboardText = func() string { return "text" }
	inputTrusted = func() bool { return true }
	writeErr := errors.New("write failed")
	writer.err = writeErr
	pasted := false
	postPaste = func() error {
		pasted = true
		return nil
	}

	err := model.PastePlainText(context.Background())
	if !errors.Is(err, writeErr) {
		t.Fatalf("error = %v, want %v", err, writeErr)
	}
	if pasted {
		t.Fatal("paste was triggered after a failed write")
	}
}

func emptyPayload(payload clipboard.WritePayload) bool {
	return payload.Text == "" && payload.HTML == "" && payload.RTF == "" && len(payload.PNG) == 0 && len(payload.Files) == 0
}

func TestPastePlainTextWaitsForModifierReleaseBeforePasting(t *testing.T) {
	model, writer := newPlainPasteTestModel()
	previousTrusted, previousPaste, previousRead, previousWait := inputTrusted, postPaste, readClipboardText, waitModifiersReleased
	t.Cleanup(func() {
		inputTrusted, postPaste, readClipboardText, waitModifiersReleased = previousTrusted, previousPaste, previousRead, previousWait
	})
	readClipboardText = func() string { return "text" }
	inputTrusted = func() bool { return true }
	waited := false
	waitModifiersReleased = func(ctx context.Context) error {
		if !waited && writer.payload.Text != "text" {
			t.Error("waited for modifiers before writing plain text")
		}
		waited = true
		return nil
	}
	pasted := false
	postPaste = func() error {
		if !waited {
			t.Error("pasted before modifiers were released")
		}
		pasted = true
		return nil
	}
	if err := model.PastePlainText(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !waited || !pasted {
		t.Fatalf("waited=%v pasted=%v, want both", waited, pasted)
	}
}
