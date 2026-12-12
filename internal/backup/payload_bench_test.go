package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkWritePayloadResources(b *testing.B) {
	for _, count := range []int{1, 128} {
		b.Run(fmt.Sprintf("files%d", count), func(b *testing.B) {
			root := b.TempDir()
			resources := filepath.Join(root, "resources")
			if err := os.MkdirAll(resources, 0o755); err != nil {
				b.Fatal(err)
			}
			data := bytes.Repeat([]byte("x"), 1024)
			for index := range count {
				path := filepath.Join(resources, fmt.Sprintf("file-%03d.png", index))
				if err := os.WriteFile(path, data, 0o644); err != nil {
					b.Fatal(err)
				}
			}
			database := filepath.Join(root, "clipboard.db")
			config := filepath.Join(root, "settings.json")
			if err := os.WriteFile(database, []byte("database"), 0o644); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(config, []byte("{}"), 0o644); err != nil {
				b.Fatal(err)
			}
			src := payloadSource{Database: database, Resources: resources, Settings: config, Manifest: backupManifest{FormatVersion: formatVersion}}
			ctx := context.Background()
			if err := writePayload(ctx, io.Discard, src); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := writePayload(ctx, io.Discard, src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkExtractPlainBackup(b *testing.B) {
	root := b.TempDir()
	path := filepath.Join(root, "large.ecopastebak")
	file, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	writer := zip.NewWriter(file)
	if err := writeManifest(writer, backupManifest{FormatVersion: formatVersion}); err != nil {
		b.Fatal(err)
	}
	for _, name := range []string{"db/clipboard.db", "config/settings.json", "resources/large"} {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			b.Fatal(err)
		}
		if name == "resources/large" {
			block := make([]byte, 1024*1024)
			for range 32 {
				if _, err := entry.Write(block); err != nil {
					b.Fatal(err)
				}
			}
		}
	}
	if err := writer.Close(); err != nil {
		b.Fatal(err)
	}
	if err := file.Close(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		staged, _, err := extractImport(context.Background(), path, "", root, ".bench-*")
		if err != nil {
			b.Fatal(err)
		}
		if err := os.RemoveAll(staged); err != nil {
			b.Fatal(err)
		}
	}
}
