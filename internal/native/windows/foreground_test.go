//go:build windows

package windows

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestProcessImagePathForCurrentProcess(t *testing.T) {
	pid := uint32(syscall.Getpid())
	first := processImagePath(pid)
	second := processImagePath(pid)
	if first == "" || first != second {
		t.Fatalf("processImagePath(%d) = %q, then %q", pid, first, second)
	}
	if !filepath.IsAbs(first) || !strings.HasSuffix(strings.ToLower(first), ".exe") {
		t.Fatalf("unexpected executable path %q", first)
	}
}
