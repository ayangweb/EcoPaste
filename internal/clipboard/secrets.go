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

	vendorTokenPrefixes = newFoldPrefixDelimiterGroups(
		"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_",
		"sk-",
		"xoxb-", "xoxa-", "xoxp-", "xoxr-", "xoxs-",
		"token_",
	)
	labeledSecretPrefixes = newFoldPrefixEndGroups(
		"api_key", "apikey", "api-key",
		"secret_key", "secretkey", "secret-key",
		"client_secret", "clientsecret", "client-secret",
		"access_token", "accesstoken", "access-token",
		"refresh_token", "refreshtoken", "refresh-token",
		"auth_token", "authtoken", "auth-token",
		"bearer",
	)
)

// ContainsSecret reports whether text holds a high-confidence credential.
// The rules stay conservative so ordinary prose and long paths do not
// get dropped.
func ContainsSecret(text string) bool {
	value := strings.TrimSpace(text)
	if value == "" {
		return false
	}
	// Cheap literal and delimiter probes reject ordinary prose and long code
	// text before running a regexp; vectorized byte searches keep large
	// clipboard payloads linear without scanning every byte in Go.
	if strings.Contains(value, "PRIVATE KEY-----") &&
		strings.Contains(value, "-----BEGIN ") &&
		privateKeyPattern.MatchString(value) {
		return true
	}
	if hasVendorTokenPrefix(value) && vendorTokenPattern.MatchString(value) {
		return true
	}
	if (strings.Contains(value, "AKIA") || strings.Contains(value, "ASIA")) &&
		awsAccessKeyPattern.MatchString(value) {
		return true
	}
	if containsJWTStart(value) && jwtPattern.MatchString(value) {
		return true
	}
	return containsLabeledSecretCandidate(value) && labeledSecretPattern.MatchString(value)
}

// containsJWTStart reports whether value contains "eyJ". Searching the rare
// trailing byte avoids the repeated first-byte false hits on ordinary prose.
func containsJWTStart(value string) bool {
	for offset := 0; offset < len(value); {
		position := strings.IndexByte(value[offset:], 'J')
		if position < 0 {
			return false
		}
		index := offset + position
		if index >= 2 && value[index-2] == 'e' && value[index-1] == 'y' {
			return true
		}
		offset = index + 1
	}
	return false
}

// hasVendorTokenPrefix reports whether value contains a vendor token prefix,
// probing delimiter bytes with vectorized string searches.
func hasVendorTokenPrefix(value string) bool {
	return hasVendorTokenPrefixAtDelimiter(value, '_') || hasVendorTokenPrefixAtDelimiter(value, '-')
}

func hasVendorTokenPrefixAtDelimiter(value string, delimiter byte) bool {
	for offset := 0; offset < len(value); {
		position := strings.IndexByte(value[offset:], delimiter)
		if position < 0 {
			return false
		}
		end := offset + position + 1
		if end < 2 || (value[end-2] < utf8.RuneSelf && !isVendorTokenPrefixLetter(value[end-2])) {
			offset = end
			continue
		}
		if vendorTokenPrefixes.endsWith(value, end) {
			return true
		}
		offset = end
	}
	return false
}

// isVendorTokenPrefixLetter reports whether c can precede a vendor token
// delimiter; folded ASCII letters that end no known prefix are skipped
// without the full prefix lookup.
func isVendorTokenPrefixLetter(c byte) bool {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	switch c {
	case 'a', 'b', 'k', 'n', 'o', 'p', 'r', 's', 't', 'u':
		return true
	default:
		return false
	}
}

// containsLabeledSecretCandidate checks the literal label and value shape
// labeledSecretPattern requires before running the full regexp over a large
// clipboard text. It returns true for every possible regexp match.
func containsLabeledSecretCandidate(value string) bool {
	return containsLabeledSecretAtDelimiter(value, ':') || containsLabeledSecretAtDelimiter(value, '=')
}

func containsLabeledSecretAtDelimiter(value string, delimiter byte) bool {
	for offset := 0; offset < len(value); {
		position := strings.IndexByte(value[offset:], delimiter)
		if position < 0 {
			return false
		}
		index := offset + position
		if hasLabeledSecretLabel(value, index) && hasLabeledSecretValue(value, index) {
			return true
		}
		offset = index + 1
	}
	return false
}

// hasLabeledSecretLabel reports whether a secret keyword ends just before the
// delimiter, allowing the optional quote and whitespace the regexp accepts.
func hasLabeledSecretLabel(value string, delimiter int) bool {
	end := delimiter
	for end > 0 && isRegexSpace(value[end-1]) {
		end--
	}
	if end > 0 && (value[end-1] == '\'' || value[end-1] == '"') {
		end--
	}
	if end > 0 && value[end-1] < utf8.RuneSelf && !isLabeledSecretLabelEnd(value[end-1]) {
		return false
	}
	start, ok := labeledSecretPrefixes.endsWith(value, end)
	if !ok {
		return false
	}
	if start == 0 || value[start] >= utf8.RuneSelf {
		// A folded non-ASCII rune counts as a non-word character for \b, so
		// only an ASCII-leading label can be rejected by a word prefix here.
		return true
	}
	before := value[start-1]
	return !isTokenStart(before) && before != '_'
}

func isLabeledSecretLabelEnd(c byte) bool {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	switch c {
	case 'n', 'r', 't', 'y':
		return true
	default:
		return false
	}
}

// hasLabeledSecretValue checks the token shape following delimiter against
// the regexp's optional quote, whitespace and minimum token length.
func hasLabeledSecretValue(value string, delimiter int) bool {
	offset := delimiter + 1
	for offset < len(value) && isRegexSpace(value[offset]) {
		offset++
	}
	if offset < len(value) && (value[offset] == '\'' || value[offset] == '"') {
		offset++
	}
	if offset >= len(value) || !isTokenStart(value[offset]) {
		return false
	}
	count := 0
	for offset < len(value) && isLabeledSecretTokenByte(value[offset]) {
		count++
		offset++
	}
	return count >= 24
}

func isRegexSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func isTokenStart(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func isLabeledSecretTokenByte(c byte) bool {
	if isTokenStart(c) {
		return true
	}
	switch c {
	case '.', '_', '~', '+', '/', '=', '-':
		return true
	default:
		return false
	}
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
