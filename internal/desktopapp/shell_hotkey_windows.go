//go:build windows

package desktopapp

import "github.com/ayangweb/EcoPaste/internal/settings"

func (s *shell) registerPlatformHotKeys(settings.Shortcuts, string, bool, func(error), map[string]func(string)) bool {
	return false
}
