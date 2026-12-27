//go:build windows

package clipboard

import "github.com/ayangweb/EcoPaste/internal/presentation"

// isExistingQuotedPathPlatform recognizes Windows Explorer's "Copy as path",
// which wraps the absolute path in double quotes.
func isExistingQuotedPathPlatform(value string) bool {
	if len(value) < 3 || value[0] != '"' || value[len(value)-1] != '"' {
		return false
	}
	inner := presentation.PathValue(value)
	return inner != value && isExistingAbsolutePath(inner)
}
