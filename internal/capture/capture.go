// Package capture defines the representations shared by capture policy,
// persisted preferences and native settings views. It has no platform dependencies.
package capture

import "slices"

type Kind string

const (
	Files Kind = "files"
	Image Kind = "image"
	HTML  Kind = "html"
	RTF   Kind = "rtf"
	Text  Kind = "text"
)

// DefaultOrder ranks representations from most specific to plain text.
func DefaultOrder() []Kind {
	return []Kind{Files, Image, HTML, RTF, Text}
}

func IsKind(value Kind) bool {
	switch value {
	case Files, Image, HTML, RTF, Text:
		return true
	}
	return false
}

// NormalizeOrder keeps each supported kind once, then appends missing defaults.
// It returns owned storage without changing the input.
func NormalizeOrder(order []Kind) []Kind {
	defaults := DefaultOrder()
	normalized := make([]Kind, 0, len(defaults))
	for _, kind := range order {
		if IsKind(kind) && !slices.Contains(normalized, kind) {
			normalized = append(normalized, kind)
		}
	}
	for _, kind := range defaults {
		if !slices.Contains(normalized, kind) {
			normalized = append(normalized, kind)
		}
	}
	return normalized
}
