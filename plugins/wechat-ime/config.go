package main

import (
	"strings"
	"time"
)

const (
	defaultDeviceName      = "EcoPaste"
	defaultPollIntervalSec = 4
	minPollIntervalSec     = 2
	maxPollIntervalSec     = 60
)

type pluginConfig struct {
	DeviceName   string
	SyncEnabled  bool
	PollInterval time.Duration
	SyncImages   bool
}

func defaultConfig() pluginConfig {
	return pluginConfig{
		DeviceName:   defaultDeviceName,
		SyncEnabled:  true,
		PollInterval: defaultPollIntervalSec * time.Second,
		SyncImages:   true,
	}
}

// parseConfig applies host-provided config values on top of defaults. Values
// arriving over JSON decode as float64 for numbers and bool/string for the
// rest; unexpected types fall back to the default.
func parseConfig(raw map[string]any) pluginConfig {
	cfg := defaultConfig()
	if raw == nil {
		return cfg
	}
	if value, ok := raw["deviceName"].(string); ok {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			cfg.DeviceName = trimmed
		}
	}
	if value, ok := raw["syncEnabled"].(bool); ok {
		cfg.SyncEnabled = value
	}
	if value, ok := raw["syncImages"].(bool); ok {
		cfg.SyncImages = value
	}
	if value, ok := numberValue(raw["pollIntervalSec"]); ok {
		seconds := int(value)
		if seconds < minPollIntervalSec {
			seconds = minPollIntervalSec
		}
		if seconds > maxPollIntervalSec {
			seconds = maxPollIntervalSec
		}
		cfg.PollInterval = time.Duration(seconds) * time.Second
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
