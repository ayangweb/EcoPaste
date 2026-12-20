package desktopui

import "testing"

func TestTruncateGroupLabelByWidth(t *testing.T) {
	measure := func(runeWidth float64) func(string) float64 {
		return func(label string) float64 {
			return float64(len([]rune(label))) * runeWidth
		}
	}
	for _, test := range []struct {
		name  string
		in    string
		width float64
		want  string
	}{
		{name: "fits ascii", in: "1234567890123456", width: 8, want: "1234567890123456"},
		{name: "truncated ascii", in: "12345678901234567", width: 8, want: "123456789012345…"},
		{name: "truncated unicode", in: "一二三四五六七八九十十一十二十三", width: 10, want: "一二三四五六七八九十十一…"},
		{name: "blank", in: "", width: 10, want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := truncateLabelToWidth(test.in, groupCapsuleLabelMaxWidth, measure(test.width)); got != test.want {
				t.Fatalf("truncateLabelToWidth(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}
