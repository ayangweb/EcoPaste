package clipboard

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	secretVisibleEdge = 4
	secretMask        = "********"
)

var (
	// PEM / OpenSSH private key blocks.
	privateKeyPattern = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----`)
	// Tokens with a vendor prefix.
	vendorTokenPattern = regexp.MustCompile(`(?i)\b(?:gh[pousr]_[A-Za-z0-9_]{36,}|github_pat_[A-Za-z0-9_]{40,}|sk-[A-Za-z0-9_-]{32,}|sk-proj-[A-Za-z0-9_-]{32,}|xox[baprs]-[A-Za-z0-9-]{20,}|(?:api|access|refresh|secret)[_-]?token_[A-Za-z0-9_-]{24,})\b`)
	// AWS access key IDs. Secret access keys have no stable prefix and are
	// too likely to collide with ordinary text.
	awsAccessKeyPattern = regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)
	// Structurally complete JWTs.
	jwtPattern = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)
	// Labeled secrets in config, JSON and env files.
	labeledSecretPattern = regexp.MustCompile(`(?i)\b(?:api[_-]?key|secret[_-]?key|client[_-]?secret|access[_-]?token|refresh[_-]?token|auth[_-]?token|bearer)\b['"]?\s*[:=]\s*['"]?[A-Za-z0-9][A-Za-z0-9._~+/=-]{23,}['"]?`)
)

// ContainsSecret reports whether text holds a high-confidence credential.
// The rules stay conservative so ordinary prose and long paths do not
// get dropped.
func ContainsSecret(text string) bool {
	value := strings.TrimSpace(text)
	if value == "" {
		return false
	}
	// Required literals let ordinary prose skip unrelated regex scans.
	return privateKeyPattern.MatchString(value) ||
		strings.ContainsAny(value, "_-") && vendorTokenPattern.MatchString(value) ||
		(strings.Contains(value, "AKIA") || strings.Contains(value, "ASIA")) && awsAccessKeyPattern.MatchString(value) ||
		strings.Contains(value, "eyJ") && jwtPattern.MatchString(value) ||
		strings.ContainsAny(value, ":=") && labeledSecretPattern.MatchString(value)
}

// MaskSecret hides the middle of each line while keeping enough edge
// characters for the user to recognize the item.
func MaskSecret(text string) string {
	var masked strings.Builder
	// Each line keeps at most eight UTF-8 runes and eight mask characters.
	const maxLineBytes = secretVisibleEdge*2*utf8.UTFMax + len(secretMask) + 1
	masked.Grow(min(len(text), maxLineBytes*(strings.Count(text, "\n")+1)))
	for {
		line, rest, found := strings.Cut(text, "\n")
		appendMaskedLine(&masked, line)
		if !found {
			return masked.String()
		}
		masked.WriteByte('\n')
		text = rest
	}
}

func appendMaskedLine(masked *strings.Builder, line string) {
	// Only the edges and at most eight hidden characters affect the output.
	// Keep decoding malformed UTF-8 as RuneError, as []rune did previously.
	var prefix [secretVisibleEdge*2 + len(secretMask)]rune
	count := 0
	for _, character := range line {
		prefix[count] = character
		count++
		if count == len(prefix) {
			break
		}
	}
	if count <= secretVisibleEdge*2 {
		masked.WriteString(secretMask[:count])
		return
	}
	for _, character := range prefix[:secretVisibleEdge] {
		masked.WriteRune(character)
	}
	masked.WriteString(secretMask[:min(count-secretVisibleEdge*2, len(secretMask))])
	var suffix [secretVisibleEdge]rune
	for i := len(suffix) - 1; i >= 0; i-- {
		character, size := utf8.DecodeLastRuneInString(line)
		suffix[i] = character
		line = line[:len(line)-size]
	}
	for _, character := range suffix {
		masked.WriteRune(character)
	}
}
