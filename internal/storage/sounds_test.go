package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReadSoundFileChecksExtensionAndSize(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	for _, name := range []string{"tap.WAV", "tap.aif", "tap.AIFF", "tap.m4a", "tap.Mp3", "tap.flac"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadSoundFile(ctx, path); err != nil || string(got) != name {
			t.Errorf("read %s: %v", name, err)
		}
	}
	for _, name := range []string{"empty.wav", "unsupported.txt"} {
		path := filepath.Join(dir, name)
		data := []byte(nil)
		if name == "unsupported.txt" {
			data = []byte("unsupported")
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSoundFile(ctx, path); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	path := filepath.Join(dir, "large.wav")
	data := make([]byte, MaxSoundBytes+1)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSoundFile(ctx, path); !errors.Is(err, ErrSoundSize) {
		t.Fatalf("oversize import = %v", err)
	}
	if _, err := SaveSound(ctx, dir, data); !errors.Is(err, ErrSoundSize) {
		t.Fatalf("oversize save = %v", err)
	}
	if err := os.Truncate(path, MaxSoundBytes); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadSoundFile(ctx, path); err != nil || len(got) != MaxSoundBytes {
		t.Fatalf("at limit: read %d bytes, err = %v", len(got), err)
	}
}

func TestStoredSoundRepairsCorruptionAndHandlesRemoval(t *testing.T) {
	ctx := t.Context()
	resources := filepath.Join(t.TempDir(), "resources")
	data := []byte("abc")
	hash, err := SaveSound(ctx, resources, data)
	if err != nil {
		t.Fatal(err)
	}
	if hash != "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85" {
		t.Fatalf("BLAKE3 = %s", hash)
	}
	path := filepath.Join(resources, "sounds", hash)
	info, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("stored file = %v, err = %v", info, err)
	}
	if err := os.WriteFile(path, []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSound(ctx, resources, hash); err == nil {
		t.Fatal("accepted damaged sound")
	}
	if got, err := SaveSound(ctx, resources, data); err != nil || got != hash {
		t.Fatalf("reimport = %s, %v", got, err)
	}
	if got, err := ReadSound(ctx, resources, hash); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read after reimport: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := RemoveSound(canceled, resources, hash); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled removal = %v", err)
	}
	if err := RemoveSound(ctx, resources, "../sounds/"+hash); err == nil {
		t.Fatal("accepted a path in place of the hash")
	}
	for range 2 {
		if err := RemoveSound(ctx, resources, hash); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSound(ctx, resources, hash); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("read after removal = %v", err)
		}
	}
}
