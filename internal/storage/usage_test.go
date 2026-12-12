package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestMeasureUsageSumsParts(t *testing.T) {
	paths, err := Resolve(t.TempDir(), Dev)
	if err != nil {
		t.Fatal(err)
	}
	writeSized := func(path string, size int) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSized(filepath.Join(paths.DB, "clipboard.db"), 100)
	writeSized(filepath.Join(paths.Resources, "clipboard-images", "origin", "aa", "a.png"), 40)
	writeSized(filepath.Join(paths.Config, "settings.json"), 10)
	writeSized(filepath.Join(paths.Root, "database-backup", "other.db"), 20)

	usage, err := MeasureUsage(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	if usage.Database != 100 || usage.Resource != 40 || usage.Config != 10 ||
		usage.Total < usage.Database+usage.Resource+usage.Config {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestMeasureUsageSkipsMissingDirs(t *testing.T) {
	paths, err := Resolve(t.TempDir(), Dev)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := MeasureUsage(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	if usage.Database != 0 || usage.Resource != 0 || usage.Config != 0 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestMeasureUsageStopsWhenContextCancels(t *testing.T) {
	paths, err := Resolve(t.TempDir(), Dev)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := MeasureUsage(ctx, paths); !errors.Is(err, context.Canceled) {
		t.Fatalf("MeasureUsage error = %v, want context.Canceled", err)
	}
}

func BenchmarkMeasureUsage(b *testing.B) {
	paths, err := Resolve(b.TempDir(), Dev)
	if err != nil {
		b.Fatal(err)
	}
	resources := filepath.Join(paths.Resources, "clipboard-images", "origin", "aa")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		b.Fatal(err)
	}
	for index := range 1000 {
		path := filepath.Join(resources, strconv.Itoa(index)+".png")
		if err := os.WriteFile(path, make([]byte, 1024), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for range b.N {
		if _, err := MeasureUsage(context.Background(), paths); err != nil {
			b.Fatal(err)
		}
	}
}
