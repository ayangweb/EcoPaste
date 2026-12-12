package capture

import (
	"slices"
	"testing"
)

func BenchmarkNormalizeOrder(b *testing.B) {
	for _, test := range []struct {
		name  string
		order []Kind
	}{
		{"default", DefaultOrder()},
		{"empty", nil},
		{"custom", []Kind{Text, RTF, HTML, Image, Files}},
		{"duplicates", slices.Repeat([]Kind{Text, "unknown", Text, HTML}, 64)},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				NormalizeOrder(test.order)
			}
		})
	}
}
