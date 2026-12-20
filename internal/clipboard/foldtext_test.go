package clipboard

import (
	"strings"
	"testing"
)

func TestFoldPrefixAtMatchesRegexpCaseFolding(t *testing.T) {
	tests := []struct {
		value  string
		prefix string
		want   bool
	}{
		{"https://example.com", "https://", true},
		{"HTTP://EXAMPLE.COM", "http://", true},
		{"httpſ://example.com", "https://", true},
		{"sK-", "sk-", true},
		{"ghſ_", "ghs_", true},
		{"api_toKen_", "api_token_", true},
		{"client_ſecret", "client_secret", true},
		{"func_name", "sk-", false},
	}
	for _, tt := range tests {
		if got := foldPrefixAt(tt.value, tt.prefix); got != tt.want {
			t.Errorf("foldPrefixAt(%q, %q) = %v, want %v", tt.value, tt.prefix, got, tt.want)
		}
	}
}

func TestContainsLabeledSecretCandidateRejectsShortValue(t *testing.T) {
	if containsLabeledSecretCandidate("api_key=short") {
		t.Fatal("short value should not reach the labeled-secret regexp")
	}
	value := "client_ſecret: '" + strings.Repeat("m", 24) + "'"
	if !containsLabeledSecretCandidate(value) {
		t.Fatal("folded label with a full-length value should match the candidate prefilter")
	}
}

func TestSecretPrefiltersMatchFoldedPrefixesAtEnd(t *testing.T) {
	for _, value := range []string{"xghſ_y", "SK-123", "api_toKen_123", "GITHUB_PAT_x"} {
		if !hasVendorTokenPrefix(value) {
			t.Errorf("hasVendorTokenPrefix(%q) = false, want true", value)
		}
	}
	if hasVendorTokenPrefix("func_name(value_key)") {
		t.Fatal("ordinary identifiers should not pass the vendor prefix prefilter")
	}
	if !containsLabeledSecretCandidate("aſecret_key=" + strings.Repeat("m", 24)) {
		t.Fatal("folded label preceded by a word should still pass the prefilter")
	}
}
