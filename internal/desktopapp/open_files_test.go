//go:build windows || linux

package desktopapp

import (
	"slices"
	"testing"
)

func TestHandleOpenFilesRequestsFirstBackup(t *testing.T) {
	var shown int
	var requested []string
	show := func() { shown++ }
	request := func(path string) { requested = append(requested, path) }

	handleOpenFiles([]string{`C:\notes.txt`, `C:\Backup\history.ECOPASTEBAK`, `C:\Backup\other.ecopastebak`}, show, request)
	if shown != 1 {
		t.Fatalf("shown = %d, want 1", shown)
	}
	if !slices.Equal(requested, []string{`C:\Backup\history.ECOPASTEBAK`}) {
		t.Fatalf("requested = %q", requested)
	}

	handleOpenFiles([]string{`C:\notes.txt`, `C:\README.md`}, show, request)
	if shown != 1 || len(requested) != 1 {
		t.Fatalf("non-backup files triggered request: shown=%d requested=%q", shown, requested)
	}
}
