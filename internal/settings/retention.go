package settings

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrInvalidRetention     = errors.New("invalid retention")
	ErrInvalidRetentionUnit = errors.New("invalid retention unit")
)

// FormatRetention encodes a retention policy as the compact settings.json value.
func FormatRetention(r Retention) string {
	if r.Unit == RetentionForever || r.Value == 0 {
		return "forever"
	}
	unit := "d"
	switch r.Unit {
	case RetentionHours:
		unit = "h"
	case RetentionWeeks:
		unit = "w"
	case RetentionMonths:
		unit = "mo"
	}
	return strconv.FormatUint(uint64(r.Value), 10) + unit
}

// ParseRetention decodes a compact retention value such as "7d", "1mo" or "forever".
func ParseRetention(text string) (Retention, error) {
	if text == "forever" {
		return Retention{Unit: RetentionForever}, nil
	}
	if strings.HasSuffix(text, "mo") {
		value, err := strconv.ParseUint(strings.TrimSuffix(text, "mo"), 10, 32)
		if err != nil {
			return Retention{}, fmt.Errorf("%w: %q", ErrInvalidRetention, text)
		}
		return Retention{Value: uint32(value), Unit: RetentionMonths}, nil
	}
	if len(text) < 2 {
		return Retention{}, fmt.Errorf("%w: %q", ErrInvalidRetention, text)
	}
	value, err := strconv.ParseUint(text[:len(text)-1], 10, 32)
	if err != nil {
		return Retention{}, fmt.Errorf("%w: %q", ErrInvalidRetention, text)
	}
	var unit RetentionUnit
	switch text[len(text)-1:] {
	case "h":
		unit = RetentionHours
	case "d":
		unit = RetentionDays
	case "w":
		unit = RetentionWeeks
	default:
		return Retention{}, fmt.Errorf("%w: %q", ErrInvalidRetentionUnit, text)
	}
	return Retention{Value: uint32(value), Unit: unit}, nil
}
