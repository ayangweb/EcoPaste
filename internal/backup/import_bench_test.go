package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkExtractPayloadResources(b *testing.B) {
	for _, count := range []int{1, 128} {
		b.Run(fmt.Sprintf("files%d", count), func(b *testing.B) {
			var archive bytes.Buffer
			writer := zip.NewWriter(&archive)
			data := bytes.Repeat([]byte("x"), 1024)
			for index := range count {
				entry, err := writer.CreateHeader(&zip.FileHeader{
					Name: fmt.Sprintf("resources/file-%03d.png", index), Method: zip.Store,
				})
				if err != nil {
					b.Fatal(err)
				}
				if _, err := entry.Write(data); err != nil {
					b.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				b.Fatal(err)
			}
			reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
			if err != nil {
				b.Fatal(err)
			}
			target := filepath.Join(b.TempDir(), "extracted")
			ctx := context.Background()
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				if err := os.RemoveAll(target); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				if err := extractPayload(ctx, reader, target); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMergeResources(b *testing.B) {
	for _, count := range []int{1, 128} {
		b.Run(fmt.Sprintf("files%d", count), func(b *testing.B) {
			root := b.TempDir()
			source := filepath.Join(root, "source")
			if err := os.MkdirAll(source, 0o755); err != nil {
				b.Fatal(err)
			}
			data := bytes.Repeat([]byte("x"), 1024)
			for index := range count {
				path := filepath.Join(source, fmt.Sprintf("file-%03d.png", index))
				if err := os.WriteFile(path, data, 0o644); err != nil {
					b.Fatal(err)
				}
			}
			target := filepath.Join(root, "merged")
			ctx := context.Background()
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				if err := os.RemoveAll(target); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				copied, err := mergeResources(ctx, source, target)
				if err != nil || copied != count {
					b.Fatalf("merged resources = %d, want %d; error = %v", copied, count, err)
				}
			}
		})
	}
}
