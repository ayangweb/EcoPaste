package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type importTestFile struct {
	name string
	data []byte
}

func makeImportArchive(t *testing.T, method uint16, files []importTestFile) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, file := range files {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: file.name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestExtractPayloadPreservesResources(t *testing.T) {
	control := filepath.Join(t.TempDir(), "permissions")
	if err := os.WriteFile(control, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	controlInfo, err := os.Stat(control)
	if err != nil {
		t.Fatal(err)
	}
	files := []importTestFile{
		{"manifest.json", []byte(`{"formatVersion":2}`)},
		{"db/clipboard.db", []byte("database")},
		{"config/settings.json", []byte(`{}`)},
		{"resources/large.bin", bytes.Repeat([]byte("resource"), 12*1024+1)},
		{"resources/nested/small.bin", []byte("nested")},
		{"resources/empty.bin", nil},
	}
	for _, method := range []uint16{zip.Store, zip.Deflate} {
		t.Run(map[uint16]string{zip.Store: "store", zip.Deflate: "deflate"}[method], func(t *testing.T) {
			archive := makeImportArchive(t, method, append(files, importTestFile{"ignored/file", []byte("skip")}))
			reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			if err := extractPayload(context.Background(), reader, root); err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				path := filepath.Join(root, filepath.FromSlash(file.name))
				data, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(data, file.data) {
					t.Fatalf("%s content changed: %v", file.name, err)
				}
				if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != controlInfo.Mode().Perm()) {
					t.Fatalf("%s permissions changed: %v", file.name, err)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "ignored")); !os.IsNotExist(err) {
				t.Fatalf("unexpected archive entry extracted: %v", err)
			}
		})
	}
}

func TestExtractPayloadRejectsChecksumError(t *testing.T) {
	archive := makeImportArchive(t, zip.Store, []importTestFile{{"resources/file", bytes.Repeat([]byte("x"), 64*1024)}})
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	offset, err := reader.File[0].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	archive[offset] ^= 0xff
	if err := extractPayload(context.Background(), reader, t.TempDir()); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("extract error = %v, want checksum error", err)
	}
}

func TestMergeResourcesPreservesFiles(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	files := []importTestFile{
		{"large.bin", bytes.Repeat([]byte("resource"), 12*1024+1)},
		{"nested/small.bin", []byte("nested")},
		{"empty.bin", nil},
		{"existing.bin", []byte("backup")},
		{"ignored.tmp", []byte("temporary")},
	}
	for _, file := range files {
		path := filepath.Join(source, filepath.FromSlash(file.name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	existing := filepath.Join(target, "existing.bin")
	if err := os.WriteFile(existing, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	if copied, err := mergeResources(context.Background(), source, target); err != nil || copied != 3 {
		t.Fatalf("copied = %d, want 3; error = %v", copied, err)
	}
	for _, file := range files[:3] {
		path := filepath.Join(target, filepath.FromSlash(file.name))
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, file.data) {
			t.Fatalf("%s content changed: %v", file.name, err)
		}
		if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o644) {
			t.Fatalf("%s permissions changed: %v", file.name, err)
		}
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "local" {
		t.Fatalf("existing resource changed: %v", err)
	}
	if info, err := os.Stat(existing); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("existing resource permissions changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "ignored.tmp")); !os.IsNotExist(err) {
		t.Fatalf("temporary resource copied: %v", err)
	}
	if copied, err := mergeResources(context.Background(), source, target); err != nil || copied != 0 {
		t.Fatalf("repeat merge copied = %d, want 0; error = %v", copied, err)
	}
}

type cancelPayloadReaderAt struct {
	io.ReaderAt
	cancel  context.CancelFunc
	offset  int64
	enabled bool
}

func (r *cancelPayloadReaderAt) ReadAt(data []byte, offset int64) (int, error) {
	n, err := r.ReaderAt.ReadAt(data, offset)
	if r.enabled && offset >= r.offset && n > 0 {
		r.cancel()
	}
	return n, err
}

func TestExtractPayloadStopsDuringCopy(t *testing.T) {
	archive := makeImportArchive(t, zip.Store, []importTestFile{
		{"resources/large", bytes.Repeat([]byte("x"), 128*1024)},
		{"resources/next", []byte("next")},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	source := &cancelPayloadReaderAt{ReaderAt: bytes.NewReader(archive), cancel: cancel}
	reader, err := zip.NewReader(source, int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	source.offset, err = reader.File[0].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	source.enabled = true
	root := t.TempDir()
	if err := extractPayload(ctx, reader, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("extract error = %v, want cancellation", err)
	}
	info, err := os.Stat(filepath.Join(root, "resources", "large"))
	if err != nil || info.Size() == 0 || info.Size() > 32*1024 {
		t.Fatalf("extraction did not stop after first buffer: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "resources", "next")); !os.IsNotExist(err) {
		t.Fatalf("extraction continued to next entry: %v", err)
	}
}

func TestCanceledCopyMissingFilePreservesTarget(t *testing.T) {
	root := t.TempDir()
	source, target := filepath.Join(root, "source"), filepath.Join(root, "target")
	if err := os.WriteFile(source, bytes.Repeat([]byte("x"), 64*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := copyMissingFile(ctx, source, target, make([]byte, 32*1024)); !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v, want cancellation", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "local" {
		t.Fatalf("canceled copy changed target: %v", err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 2 {
		t.Fatalf("canceled copy left temporary files: %v", err)
	}
}

func TestExtractPayloadSkipsDirectoryEntries(t *testing.T) {
	files := []importTestFile{
		{"manifest.json", []byte(`{"formatVersion":2}`)},
		{"db/clipboard.db", []byte("database")},
		{"config/settings.json", []byte(`{}`)},
		{"resources/clipboard-images/origin/a.png", []byte("png")},
		{"resources/nested/small.bin", []byte("nested")},
	}
	entries := append([]importTestFile{
		{"db/", nil},
		{"config/", nil},
		{"resources/", nil},
		{"resources/clipboard-images/", nil},
		{"resources/clipboard-images/origin/", nil},
		{`resources/nested\`, nil},
	}, files...)

	archive := makeImportArchive(t, zip.Deflate, entries)
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := extractPayload(context.Background(), reader, root); err != nil {
		t.Fatalf("extractPayload failed on archive with directory entries: %v", err)
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.name))
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, file.data) {
			t.Fatalf("%s content = %q, err = %v; want %q", file.name, data, err, file.data)
		}
	}

	traversal := makeImportArchive(t, zip.Store, []importTestFile{{"../escape/", nil}})
	reader, err = zip.NewReader(bytes.NewReader(traversal), int64(len(traversal)))
	if err != nil {
		t.Fatal(err)
	}
	if err := extractPayload(context.Background(), reader, t.TempDir()); err == nil {
		t.Fatal("extractPayload accepted traversal directory entry")
	}
}
