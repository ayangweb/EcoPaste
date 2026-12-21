//go:build windows

package storage

import (
	"path/filepath"
	"testing"
)

func TestDefaultBaseUsesLocalAppDataOnWindows(t *testing.T) {
	local := `C:\Users\tester\AppData\Local`
	t.Setenv("ECOPASTE_HOME", "")
	t.Setenv("LOCALAPPDATA", local)

	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(local, ReleaseBundleID)
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}

func TestDefaultBaseHomeOverridesPlatformLocation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ECOPASTE_HOME", home)
	t.Setenv("LOCALAPPDATA", `C:\Users\tester\AppData\Local`)

	base, err := DefaultBase()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(home)
	if err != nil {
		t.Fatal(err)
	}
	if base != want {
		t.Fatalf("DefaultBase() = %q, want %q", base, want)
	}
}
