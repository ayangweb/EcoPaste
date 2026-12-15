package clipboard

import (
	"strings"
	"testing"
)

var benchmarkMaskedSecret string

func BenchmarkMaskSecret(b *testing.B) {
	for name, text := range map[string]string{
		"long_line":  strings.Repeat("敏感text", 128*1024),
		"many_lines": strings.Repeat("abcdefghijklmnopqrstuvwx\n", 4096),
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkMaskedSecret = MaskSecret(text)
			}
		})
	}
}

var benchmarkContainsSecret bool

func BenchmarkContainsSecret(b *testing.B) {
	prose := strings.Repeat("Ordinary clipboard text about notes and planning.\n", 4096)
	unicode := strings.Repeat("普通文字与英文text混合\n", 8192)
	code := strings.Repeat("func_name := fn_call(value_key, index + 1); // no credentials\n", 4096)
	markers := strings.Repeat("AKIA ASIA eyJ ordinary_value := plain-text; // api_key=short\n", 4096)
	cases := []struct{ name, text string }{
		{"short/plain", "plain clipboard text"},
		{"short/unicode", "这是一段普通文字"},
		{"short/code", "func_name := fn_call(value_key, 1)"},
		{"short/markers", "AKIA ASIA eyJ ordinary_value := plain-text; api_key=short"},
		{"long/prose", prose},
		{"long/unicode", unicode},
		{"long/code", code},
		{"long/markers", markers},
	}
	for _, token := range secretTestTokens() {
		cases = append(cases,
			struct{ name, text string }{"token/" + token.name, token.text},
			struct{ name, text string }{"first/" + token.name, token.text + "\n" + prose},
			struct{ name, text string }{"last/" + token.name, prose + "\n" + token.text},
		)
	}
	for _, fixture := range cases {
		b.Run(fixture.name, func(b *testing.B) {
			for _, algorithm := range []struct {
				name string
				run  func(string) bool
			}{
				{"original", containsSecretReference}, {"prefiltered", ContainsSecret},
			} {
				b.Run(algorithm.name, func(b *testing.B) {
					b.SetBytes(int64(len(fixture.text)))
					b.ReportAllocs()
					for b.Loop() {
						benchmarkContainsSecret = algorithm.run(fixture.text)
					}
				})
			}
		})
	}
}
