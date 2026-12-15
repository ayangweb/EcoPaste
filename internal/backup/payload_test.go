package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWritePayloadPreservesEntries(t *testing.T) {
	root := t.TempDir()
	modified := time.Date(2026, time.January, 2, 3, 4, 6, 0, time.UTC)
	files := []struct {
		name string
		data []byte
	}{
		{"db/clipboard.db", bytes.Repeat([]byte("database"), 9*1024)},
		{"resources/a.txt", bytes.Repeat([]byte("first resource"), 5*1024)},
		{"resources/a/z.dat", bytes.Repeat([]byte("nested resource"), 3*1024)},
		{"resources/b.dat", []byte("b")},
		{"resources/empty.dat", nil},
		{"config/settings.json", []byte(`{"general":{"trayIcon":true}}`)},
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, file.data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".DS_Store", ".tmp-export", "ignored.tmp", "ignored.temp"} {
		if err := os.WriteFile(filepath.Join(root, "resources", name), []byte("skip"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := payloadSource{
		Database:  filepath.Join(root, "db", "clipboard.db"),
		Resources: filepath.Join(root, "resources"),
		Settings:  filepath.Join(root, "config", "settings.json"),
		Manifest:  backupManifest{FormatVersion: formatVersion, AppName: "EcoPaste", AppVersion: "2.0.0", ExportedAt: modified},
	}
	manifest, err := json.MarshalIndent(src.Manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := writePayload(context.Background(), &archive, src); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != len(files)+1 {
		t.Fatalf("entry count = %d, want %d", len(reader.File), len(files)+1)
	}
	for index, entry := range reader.File {
		name, content := "manifest.json", manifest
		if index > 0 {
			name, content = files[index-1].name, files[index-1].data
		}
		if entry.Name != name {
			t.Fatalf("entry %d = %q, want %q", index, entry.Name, name)
		}
		if entry.Method != zip.Deflate {
			t.Fatalf("%s compression = %d", name, entry.Method)
		}
		if index > 0 && !entry.Modified.Equal(modified) {
			t.Fatalf("%s modified = %s, want %s", name, entry.Modified, modified)
		}
		input, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, readErr := io.ReadAll(input)
		closeErr := input.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		if !bytes.Equal(got, content) {
			t.Fatalf("%s content changed", name)
		}
		raw, err := entry.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		compressed, err := io.ReadAll(raw)
		if err != nil {
			t.Fatal(err)
		}
		if want := deflateWithFreshCopyBuffer(t, content); !bytes.Equal(compressed, want) {
			t.Fatalf("%s compressed bytes changed", name)
		}
	}
}

func deflateWithFreshCopyBuffer(t *testing.T, content []byte) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: "entry", Method: zip.Deflate})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(entry, contextReader{ctx: context.Background(), source: bytes.NewReader(content)}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := reader.File[0].OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	compressed, err := io.ReadAll(raw)
	if err != nil {
		t.Fatal(err)
	}
	return compressed
}
