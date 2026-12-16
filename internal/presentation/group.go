package presentation

import (
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// GroupNameMaxChars is the longest group name accepted from the panel.
const GroupNameMaxChars = 32

// NormalizeGroupName trims a user-supplied group name and validates its length.
func NormalizeGroupName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", i18n.Error(i18n.ErrorGroupNameEmpty)
	}
	if runes := []rune(name); len(runes) > GroupNameMaxChars {
		return "", fmt.Errorf(i18n.T(i18n.ErrorGroupNameLong), GroupNameMaxChars)
	}
	return name, nil
}
