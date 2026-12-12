package logging

import (
	"strings"
	"testing"
)

func redactReference(text string) string {
	text = privateKeyPattern.ReplaceAllString(text, "[private key]")
	text = labeledSecret.ReplaceAllString(text, `${1}***`)
	text = urlCredentials.ReplaceAllString(text, `${1}***@`)
	return tokenValue.ReplaceAllString(text, "***")
}

type redactCase struct {
	name string
	text string
}

func redactCases() []redactCase {
	keyType := strings.Join([]string{"RSA", "PRIVATE", "KEY"}, " ")
	marker := strings.Repeat("-", 5)
	privateKey := marker + "BEGIN " + keyType + marker + "\n" + strings.Repeat("synthetic", 8) + "\n" + marker + "END " + keyType + marker
	label := "PaSsWoRd = " + strings.Repeat("x", 24)
	credentials := "HTTPS://example:" + strings.Repeat("x", 24) + "@example.invalid/path"
	token := "ghp_" + strings.Repeat("A", 40)
	mixed := strings.Join([]string{privateKey, label, credentials, token}, "\n")
	return []redactCase{
		{"empty", ""},
		{"ordinary-json", `{"time":"2026-11-30T12:00:00Z","level":"INFO","msg":"panel opened","module":"history"}`},
		{"ordinary-64KiB", strings.Repeat("ordinary message. ", 3641)[:64*1024]},
		{"private-key", privateKey},
		{"labeled-secret", label},
		{"url-credentials", credentials},
		{"token", token},
		{"mixed-repeated", strings.Repeat(mixed+"\n", 3)},
		{"labels", `api_key="synthetic", client-secret: 'synthetic'; access_token=synthetic refresh-token=synthetic authorization: synthetic`},
		{"token-variants", strings.Join([]string{
			"github_pat_" + strings.Repeat("A", 40),
			"sk-" + strings.Repeat("a", 24),
			"AKIA" + strings.Repeat("A", 16),
			"eyJ" + strings.Repeat("a", 8) + "." + strings.Repeat("b", 8) + "." + strings.Repeat("c", 8),
		}, " ")},
		{"unicode-case", "剪贴板🙂 " + label + "\napi_Key=synthetic\n" + credentials + "\n正常文字"},
		{"invalid-utf8", string([]byte{0xff, 0xfe, 0x00}) + " " + mixed + string([]byte{0x80, 0xc0, 0xaf})},
		{"near-matches", "private key api_key token https://example.invalid/path ghp_short sk-short PASSWORD without separator"},
	}
}

func TestRedactMatchesReference(t *testing.T) {
	for _, test := range redactCases() {
		t.Run(test.name, func(t *testing.T) {
			got, want := Redact(test.text), redactReference(test.text)
			switch test.name {
			case "private-key", "labeled-secret", "url-credentials", "token":
				if want == test.text {
					t.Fatalf("synthetic case %s did not exercise redaction: input length %d", test.name, len(test.text))
				}
			}
			if got != want {
				t.Fatalf("redaction changed for %s: input length %d, output lengths %d and %d", test.name, len(test.text), len(got), len(want))
			}
		})
	}
}

func FuzzRedactMatchesReference(f *testing.F) {
	for _, test := range redactCases() {
		f.Add(test.text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got, want := Redact(text), redactReference(text)
		if got != want {
			t.Fatalf("redaction changed: input length %d, output lengths %d and %d", len(text), len(got), len(want))
		}
	})
}

var redactedBenchmarkText string

func BenchmarkRedact(b *testing.B) {
	for _, test := range redactCases() {
		switch test.name {
		case "ordinary-json", "ordinary-64KiB", "labeled-secret", "mixed-repeated":
		default:
			continue
		}
		b.Run(test.name, func(b *testing.B) {
			for _, implementation := range []struct {
				name   string
				redact func(string) string
			}{
				{"reference", redactReference},
				{"current", Redact},
			} {
				b.Run(implementation.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						redactedBenchmarkText = implementation.redact(test.text)
					}
				})
			}
		})
	}
}
