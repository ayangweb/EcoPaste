package capture

import (
	"slices"
	"testing"
)

func TestNormalizeOrder(t *testing.T) {
	for _, test := range []struct {
		name  string
		order []Kind
		want  []Kind
	}{
		{"empty", nil, DefaultOrder()},
		{"default", DefaultOrder(), DefaultOrder()},
		{"custom", []Kind{Text, RTF, HTML, Image, Files},
			[]Kind{Text, RTF, HTML, Image, Files}},
		{"partial", []Kind{RTF, Image},
			[]Kind{RTF, Image, Files, HTML, Text}},
		{"duplicates and invalid", []Kind{"unknown", Text, Text, "", HTML},
			[]Kind{Text, HTML, Files, Image, RTF}},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := slices.Clone(test.order)
			got := NormalizeOrder(test.order)
			if !slices.Equal(got, test.want) {
				t.Fatalf("order = %v, want %v", got, test.want)
			}
			if next := NormalizeOrder(got); !slices.Equal(got, next) {
				t.Fatalf("normalizing twice changed order: %v -> %v", got, next)
			}
			got[0] = "changed"
			if !slices.Equal(test.order, original) {
				t.Fatal("normalization modified or aliased the configured order")
			}
		})
	}
}

func TestCaptureKindsAndDefaultsHaveIndependentStorage(t *testing.T) {
	defaults := DefaultOrder()
	for _, kind := range defaults {
		if !IsKind(kind) {
			t.Errorf("default kind %q is unsupported", kind)
		}
	}
	for _, kind := range []Kind{"", "unknown", "TEXT"} {
		if IsKind(kind) {
			t.Errorf("unsupported kind %q accepted", kind)
		}
	}
	defaults[0] = Text
	if next := DefaultOrder(); next[0] != Files {
		t.Fatal("caller mutation changed the defaults")
	}
}
