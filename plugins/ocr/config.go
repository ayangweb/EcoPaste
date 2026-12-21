package main

import (
	"strings"
	"time"
)

const (
	defaultLanguages  = "zh-Hans,en-US"
	defaultTimeoutSec = 20
	minTimeoutSec     = 5
	maxTimeoutSec     = 120
)

type ocrConfig struct {
	Provider          string // auto | native | remote
	Languages         string
	Endpoint          string
	Method            string
	BodyFormat        string // json | form | multipart
	Headers           string
	Query             string
	BodyTemplate      string
	ResponseTextPath  string
	ResponseErrorPath string
	APIKey            string
	Timeout           time.Duration
}

func defaultConfig() ocrConfig {
	return ocrConfig{
		Provider:   "auto",
		Languages:  defaultLanguages,
		Method:     "POST",
		BodyFormat: "json",
		Timeout:    defaultTimeoutSec * time.Second,
	}
}

func parseConfig(raw map[string]any) ocrConfig {
	cfg := defaultConfig()
	if raw == nil {
		return cfg
	}
	for key, target := range map[string]*string{
		"provider":          &cfg.Provider,
		"languages":         &cfg.Languages,
		"endpoint":          &cfg.Endpoint,
		"method":            &cfg.Method,
		"bodyFormat":        &cfg.BodyFormat,
		"headers":           &cfg.Headers,
		"query":             &cfg.Query,
		"bodyTemplate":      &cfg.BodyTemplate,
		"responseTextPath":  &cfg.ResponseTextPath,
		"responseErrorPath": &cfg.ResponseErrorPath,
		"apiKey":            &cfg.APIKey,
	} {
		if value, ok := raw[key].(string); ok {
			*target = strings.TrimSpace(value)
		}
	}
	switch cfg.Provider {
	case "auto", "native", "remote":
	default:
		cfg.Provider = "auto"
	}
	cfg.Method = strings.ToUpper(cfg.Method)
	if cfg.Method != "PUT" {
		cfg.Method = "POST"
	}
	switch cfg.BodyFormat {
	case "json", "form", "multipart":
	default:
		cfg.BodyFormat = "json"
	}
	if cfg.Languages == "" {
		cfg.Languages = defaultLanguages
	}
	if value, ok := numberValue(raw["timeoutSec"]); ok {
		seconds := int(value)
		if seconds < minTimeoutSec {
			seconds = minTimeoutSec
		}
		if seconds > maxTimeoutSec {
			seconds = maxTimeoutSec
		}
		cfg.Timeout = time.Duration(seconds) * time.Second
	}
	return cfg
}

func numberValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case int32:
		return float64(typed), true
	default:
		return 0, false
	}
}

// languageList returns the effective recognition languages. Request-level
// languages override the configured list.
func (c ocrConfig) languageList(requested []string) []string {
	source := requested
	if len(source) == 0 {
		source = strings.Split(c.Languages, ",")
	}
	result := make([]string, 0, len(source))
	for _, item := range source {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		result = strings.Split(defaultLanguages, ",")
	}
	return result
}
