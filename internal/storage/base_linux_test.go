//go:build linux

package storage

import (
	"path/filepath"
	"testing"
)

func TestDefaultBaseUsesXDGDataHomeOnLinux(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("ECOPASTE_HOME", "")
	t.Setenv("XDG_DATA_HOME", dataHome)
	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dataHome, ReleaseBundleID)
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}

func TestDefaultBaseFallsBackToLocalShareOnLinux(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ECOPASTE_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", home)
	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".local", "share", ReleaseBundleID)
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}

func TestDefaultBaseHomeOverridesXDGOnLinux(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ECOPASTE_HOME", home)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	if base != home {
		t.Fatalf("DefaultBase() = %q, want %q", base, home)
	}
}
