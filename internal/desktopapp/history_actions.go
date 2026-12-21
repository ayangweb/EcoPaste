package desktopapp

import (
	"os"
	"strings"
)

func hasLeadingWww(value string) bool {
	return len(value) >= 4 && strings.EqualFold(value[:4], "www.")
}

func firstExistingPath(paths []string) string {
	var first string
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if first == "" {
			first = path
		}
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return first
}
