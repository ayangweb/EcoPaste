package logging

import (
	"io"
	"regexp"
	"strings"
)

type redactingWriter struct {
	dst io.Writer
}

func (w *redactingWriter) Write(data []byte) (int, error) {
	clean := Redact(string(data))
	_, _ = io.WriteString(w.dst, clean)
	return len(data), nil
}

var (
	privateKeyPattern = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	labeledSecret     = regexp.MustCompile(`(?i)\b((?:api[_-]?key|secret(?:[_-]?key)?|client[_-]?secret|access[_-]?token|refresh[_-]?token|auth[_-]?token|token|authorization|password|passwd|bearer)\b['"]?\s*[:=]\s*['"]?)([^\s,'";}]+)`)
	urlCredentials    = regexp.MustCompile(`(?i)\b(https?://[^:/\s@]+:)[^@\s/]+@`)
	tokenValue        = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]{36,}|github_pat_[A-Za-z0-9_]{40,}|sk-[A-Za-z0-9_-]{20,}|AKIA[0-9A-Z]{16}|eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})\b`)
)

// Redact masks credentials that should never reach a log file. Callers must
// still avoid recording clipboard content and other sensitive user data.
func Redact(text string) string {
	// Each replacement returns the input untouched when the pattern is
	// absent, so cheap literal checks can skip the expensive regex scan on
	// ordinary log records without changing what gets redacted.
	if strings.Contains(text, "-----BEGIN ") && strings.Contains(text, "PRIVATE KEY-----") {
		text = privateKeyPattern.ReplaceAllString(text, "[private key]")
	}
	if strings.ContainsAny(text, ":=") {
		text = labeledSecret.ReplaceAllString(text, `${1}***`)
	}
	if strings.Contains(text, "://") && strings.Contains(text, "@") {
		text = urlCredentials.ReplaceAllString(text, `${1}***@`)
	}
	if containsTokenPrefix(text) {
		text = tokenValue.ReplaceAllString(text, "***")
	}
	return text
}

func containsTokenPrefix(text string) bool {
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case 'g':
			rest := text[index:]
			if strings.HasPrefix(rest, "ghp_") || strings.HasPrefix(rest, "gho_") ||
				strings.HasPrefix(rest, "ghu_") || strings.HasPrefix(rest, "ghs_") ||
				strings.HasPrefix(rest, "ghr_") || strings.HasPrefix(rest, "github_pat_") {
				return true
			}
		case 's':
			if strings.HasPrefix(text[index:], "sk-") {
				return true
			}
		case 'A':
			if strings.HasPrefix(text[index:], "AKIA") {
				return true
			}
		case 'e':
			if strings.HasPrefix(text[index:], "eyJ") {
				return true
			}
		}
	}
	return false
}
