package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type cancelAfterWrite struct {
	cancel context.CancelFunc
	bytes  int
}

func (w *cancelAfterWrite) Write(data []byte) (int, error) {
	w.bytes += len(data)
	w.cancel()
	return len(data), nil
}

func TestCopyStopsAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	writer := &cancelAfterWrite{cancel: cancel}
	const total = 1024 * 1024
	_, err := io.Copy(writer, contextReader{ctx: ctx, source: bytes.NewReader(make([]byte, total))})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v, want cancellation", err)
	}
	if writer.bytes > 32*1024 {
		t.Fatalf("copy continued after cancellation: %d bytes", writer.bytes)
	}
}

func TestCanceledBackupLeavesTargetsUntouched(t *testing.T) {
	source, root := testSource(t)
	target := filepath.Join(root, "existing.ecopastebak")
	if err := os.WriteFile(target, []byte("existing backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, mode := range []Mode{ModePlain, ModeEncrypted} {
		if _, err := Export(ctx, source, target, ExportOptions{Mode: mode, Password: "test password"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("export %s error = %v", mode, err)
		}
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "existing backup" {
		t.Fatalf("canceled export changed target: %v", err)
	}
	state := filepath.Join(root, "new-state")
	if _, err := StageImport(ctx, target, "", state); !errors.Is(err, context.Canceled) {
		t.Fatalf("stage error = %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("canceled import created state directory: %v", err)
	}
	before, err := source.Database.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Merge(ctx, target, "", source.Database, source.Resources); !errors.Is(err, context.Canceled) {
		t.Fatalf("merge error = %v", err)
	}
	after, err := source.Database.Counts(context.Background())
	if err != nil || before != after {
		t.Fatalf("canceled merge changed counts: %v", err)
	}
}

func TestPayloadStopsDuringCompression(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source")
	data := make([]byte, 1024*1024)
	for i := range data {
		data[i] = byte(i)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	writer := &cancelAfterWrite{cancel: cancel}
	if err := writePayload(ctx, writer, payloadSource{Database: path}); !errors.Is(err, context.Canceled) {
		t.Fatalf("payload error = %v, want cancellation", err)
	}
}

func TestCanceledExtractionCreatesNoEntries(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, err := writer.Create("resources/test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("test resource")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := extractPayload(ctx, reader, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("extract error = %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("canceled extraction created entries: %v", err)
	}
}
