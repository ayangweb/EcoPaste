//go:build linux

package desktopapp

import (
	"os"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// linuxDiagnostics builds the diagnostics report without clipboard content
// or absolute storage paths.
func linuxDiagnostics(paths *storage.Paths, store *settings.Store, db *database.DB, now time.Time) string {
	return buildDiagnostics(paths, store, db, now, linuxSystemInfo())
}

func linuxSystemInfo() diagnosticSystem {
	version := "unknown"
	if data, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if value, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				version = strings.Trim(strings.TrimSpace(value), `"`)
				break
			}
		}
	}
	build := "unknown"
	if data, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		if value := strings.TrimSpace(string(data)); value != "" {
			build = value
		}
	}
	return diagnosticSystem{OS: "Linux", Version: version, Build: build}
}
