//go:build windows

package windows

import (
	"strconv"
	"testing"
)

func TestSystemVersionReportsRunningWindows(t *testing.T) {
	version, build := SystemVersion()
	if version == "" || build == "" {
		t.Fatalf("SystemVersion() = %q, %q", version, build)
	}
	if _, err := strconv.Atoi(build); err != nil {
		t.Fatalf("build = %q, want a number: %v", build, err)
	}
}
