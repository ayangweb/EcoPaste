package i18n

import (
	"testing"
)

func BenchmarkT(b *testing.B) {
	SetLanguage(string(LanguageZhCN))
	b.ReportAllocs()
	for b.Loop() {
		if T(CommonCancel) == "" {
			b.Fatal("empty translation")
		}
	}
}

func BenchmarkTf(b *testing.B) {
	SetLanguage(string(LanguageZhCN))
	b.ReportAllocs()
	for b.Loop() {
		if Tf(Key("backup.exported.body"), "2026-12-08", 12, "12 MB") == "" {
			b.Fatal("empty translation")
		}
	}
}
