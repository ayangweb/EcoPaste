package clipboard

import (
	"regexp"
	"strings"
	"testing"
)

var referenceSecretPatterns = []*regexp.Regexp{
	privateKeyPattern, vendorTokenPattern, awsAccessKeyPattern, jwtPattern, labeledSecretPattern,
}

func containsSecretReference(text string) bool {
	value := strings.TrimSpace(text)
	if value == "" {
		return false
	}
	for _, pattern := range referenceSecretPatterns {
		if pattern.MatchString(value) {
			return true
		}
	}
	return false
}

func secretTestTokens() []struct{ name, text string } {
	return []struct{ name, text string }{
		{"github", "ghp_" + strings.Repeat("a", 36)},
		{"github-pat", "github_pat_" + strings.Repeat("b", 40)},
		{"openai", "sk-" + strings.Repeat("c", 32)},
		{"openai-project", "sk-proj-" + strings.Repeat("d", 32)},
		{"slack", "xoxb-" + strings.Repeat("e", 20)},
		{"api-token", "api_token_" + strings.Repeat("f", 24)},
		{"aws-akia", "AKIA" + strings.Repeat("G", 16)},
		{"aws-asia", "ASIA" + strings.Repeat("H", 16)},
		{"jwt", "eyJ" + strings.Repeat("i", 8) + "." + strings.Repeat("j", 8) + "." + strings.Repeat("k", 8)},
		{"private-key", "-----BEGIN OPENSSH PRIVATE KEY-----\nsynthetic test body"},
		{"labeled", `{"api_key": "` + strings.Repeat("m", 24) + `"}`},
	}
}

func TestContainsSecretMatchesPatterns(t *testing.T) {
	prose := strings.Repeat("Ordinary clipboard text about notes and planning.\n", 4096)
	seeds := []string{
		prose,
		strings.Repeat("普通文字与英文text混合\n", 8192),
		strings.Repeat("func_name := fn_call(value_key, index + 1); // no credentials\n", 4096),
		strings.Repeat("AKIA ASIA eyJ ordinary_value := plain-text; // api_key=short\n", 4096),
	}
	for _, token := range secretTestTokens() {
		seeds = append(seeds,
			token.text, strings.ToUpper(token.text), strings.ToLower(token.text), "\xff"+token.text+"\xfe",
			token.text+"\n"+prose, prose+"\n"+token.text,
		)
	}
	seeds = append(seeds,
		"sK-"+strings.Repeat("c", 32),
		"ghſ_"+strings.Repeat("a", 36),
		"api_toKen_"+strings.Repeat("f", 24),
		"api_Key="+strings.Repeat("m", 24),
		"client_ſecret: "+strings.Repeat("m", 24),
		"aſecret_key="+strings.Repeat("m", 24),
		"AKIA"+strings.Repeat("G", 16),
		"ASıA"+strings.Repeat("G", 16),
		"api_key："+strings.Repeat("m", 24),
		"api_key＝"+strings.Repeat("m", 24),
		"sk－"+strings.Repeat("c", 32),
		"ghp＿"+strings.Repeat("a", 36),
		"", "ordinary text", "你好世界", "\xff\xfe\x00eyJ", "\u017f\u212a",
	)
	for index, seed := range seeds {
		if got, want := ContainsSecret(seed), containsSecretReference(seed); got != want {
			t.Fatalf("case %d differs for %d bytes: got %t, want %t", index, len(seed), got, want)
		}
	}
}

func FuzzContainsSecret(f *testing.F) {
	tokens := secretTestTokens()
	seeds := []string{"", "ordinary text", "你好\n世界", "a_b := c-d; AKIA ASIA eyJ", "\xff\xfe\x00", "sK-", "ghſ_", "api_Key", "client_ſecret", "api_key：", "sk－", "\u017f\u212a"}
	for index, seed := range seeds {
		f.Add(seed, uint8(index), uint16(index))
	}
	for index, token := range tokens {
		f.Add(token.text, uint8(index), uint16(index))
	}
	f.Fuzz(func(t *testing.T, text string, variant uint8, at uint16) {
		if got, want := ContainsSecret(text), containsSecretReference(text); got != want {
			t.Fatalf("plain comparison differs for %d bytes", len(text))
		}
		position := int(at) % (len(text) + 1)
		inserted := text[:position] + tokens[int(variant)%len(tokens)].text + text[position:]
		if got, want := ContainsSecret(inserted), containsSecretReference(inserted); got != want {
			t.Fatalf("structured comparison differs for %d bytes, variant %d", len(text), int(variant)%len(tokens))
		}
	})
}
