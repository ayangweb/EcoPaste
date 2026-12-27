//go:build windows

package windows

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	// LegacyRunValueName is the Run value name written by EcoPaste 1.x.
	LegacyRunValueName = "EcoPaste"

	runKeyPath            = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupApprovedRunKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// DeleteLegacyRunEntries removes Run values left by EcoPaste 1.x so a Windows
// sign-in does not start an old copy beside the 2.x login entry. The per-user
// value is authoritative; a machine-wide value is best effort because removing
// it requires administrator rights.
func DeleteLegacyRunEntries(executable string) error {
	name := strings.TrimSpace(filepath.Base(strings.TrimSpace(executable)))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return nil
	}
	removed, err := deleteLegacyRunValue(registry.CURRENT_USER, runKeyPath, name)
	if err != nil {
		return fmt.Errorf("remove legacy per-user login entry: %w", err)
	}
	if removed {
		deleteStartupApprovedValue(registry.CURRENT_USER, startupApprovedRunKey)
	}
	removed, err = deleteLegacyRunValue(registry.LOCAL_MACHINE, runKeyPath, name)
	if err == nil && removed {
		deleteStartupApprovedValue(registry.LOCAL_MACHINE, startupApprovedRunKey)
	}
	return nil
}

func deleteLegacyRunValue(root registry.Key, runPath, executableName string) (bool, error) {
	key, err := registry.OpenKey(root, runPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	command, _, valueErr := key.GetStringValue(LegacyRunValueName)
	key.Close()
	if valueErr != nil {
		if errors.Is(valueErr, registry.ErrNotExist) || errors.Is(valueErr, registry.ErrUnexpectedType) {
			return false, nil
		}
		return false, valueErr
	}
	if !legacyRunValueMatches(command, executableName) {
		return false, nil
	}
	key, err = registry.OpenKey(root, runPath, registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	if err := key.DeleteValue(LegacyRunValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	return true, nil
}

func deleteStartupApprovedValue(root registry.Key, approvedPath string) {
	key, err := registry.OpenKey(root, approvedPath, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.DeleteValue(LegacyRunValueName)
}

// legacyRunValueMatches reports whether a quoted or unquoted Run command
// launches the given executable name. Older entries sometimes omitted quotes
// around paths containing spaces, so matching checks path boundaries around
// the executable name instead of parsing the whole command as one path.
func legacyRunValueMatches(command, executableName string) bool {
	command = strings.TrimSpace(command)
	executableName = strings.TrimSpace(executableName)
	if command == "" || executableName == "" {
		return false
	}
	lowerCommand := strings.ToLower(command)
	lowerName := strings.ToLower(executableName)
	for offset := 0; offset < len(lowerCommand); {
		index := strings.Index(lowerCommand[offset:], lowerName)
		if index < 0 {
			return false
		}
		start := offset + index
		end := start + len(lowerName)
		beforeOK := start == 0 || command[start-1] == '\\' || command[start-1] == '/' || command[start-1] == '"' || command[start-1] == ' '
		afterOK := end == len(command) || command[end] == '"' || command[end] == ' '
		if beforeOK && afterOK {
			return true
		}
		offset = start + 1
	}
	return false
}
