//go:build windows

package desktopapp

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

type windowsDiagnosticReport = diagnosticReport

// windowsDiagnostics builds the diagnostics report without clipboard content
// or absolute storage paths.
func windowsDiagnostics(paths *storage.Paths, store *settings.Store, db *database.DB, now time.Time) string {
	osVersion, osBuild := windows.SystemVersion()
	system := diagnosticSystem{OS: "Windows", Version: osVersion, Build: osBuild}
	return buildDiagnostics(paths, store, db, now, system)
}
