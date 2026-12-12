//go:build darwin

package macos

import (
	"strings"
	"testing"
)

var benchmarkHighlightRanges []NSRange

func BenchmarkHighlightRanges(b *testing.B) {
	for _, test := range []struct {
		name  string
		text  string
		token string
	}{
		{"summary", strings.Repeat("clipboard text ", 16), "text"},
		{"repeated_prefix", strings.Repeat("a", 32*1024), strings.Repeat("a", 1024) + "b"},
		{"overlapping", strings.Repeat("a", 32*1024), strings.Repeat("a", 1024)},
	} {
		b.Run(test.name, func(b *testing.B) {
			tokens := []string{test.token}
			b.ReportAllocs()
			for b.Loop() {
				benchmarkHighlightRanges = highlightRanges(test.text, tokens)
			}
		})
	}
}
