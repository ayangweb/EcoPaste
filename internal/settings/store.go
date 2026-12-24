package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

const FileName = "settings.json"

// Store keeps the current settings in memory and writes every change
// atomically to config/settings.json.
type Store struct {
	mu      sync.RWMutex
	path    string
	current Settings
	subs    map[chan struct{}]struct{}
}

// Open loads the settings file, creating it with defaults on first run.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create settings dir: %w", err)
	}
	current, exists, err := load(path)
	if err != nil {
		return nil, err
	}
	s := &Store{path: path, current: current}
	if !exists {
		if err := s.write(current); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Path returns the settings file's location.
func (s *Store) Path() string { return s.path }

// Changes returns a channel notified after each successful change, plus a
// function that stops the subscription. Notifications coalesce: one pending
// signal is enough for a consumer to read the latest snapshot, so a burst of
// updates never queues up behind a slow reader.
func (s *Store) Changes() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.subs == nil {
		s.subs = map[chan struct{}]struct{}{}
	}
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}
}

// notifyLocked wakes every subscriber. The caller holds s.mu.
func (s *Store) notifyLocked() {
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Snapshot returns a copy of the current settings.
func (s *Store) Snapshot() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// Update deep-merges a JSON object patch into the current settings,
// validates the result and persists it. Objects merge recursively;
// arrays and scalars replace the previous value.
func (s *Store) Update(patch map[string]any) (Settings, error) {
	if patch == nil {
		return Settings{}, errors.New("settings patch must be a JSON object")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	merged, err := merge(s.current, patch)
	if err != nil {
		return Settings{}, err
	}
	pruneShortcutOverrides(&merged)
	if err := validate(merged); err != nil {
		return Settings{}, err
	}
	if reflect.DeepEqual(merged, s.current) {
		return s.current, nil
	}
	if err := s.write(merged); err != nil {
		return Settings{}, err
	}
	s.current = merged
	s.notifyLocked()
	return merged, nil
}

// Replace swaps the whole settings for next, validating and persisting
// it. It is used by backup imports.
func (s *Store) Replace(next Settings) error {
	pruneShortcutOverrides(&next)
	if err := validate(next); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(next); err != nil {
		return err
	}
	s.current = next
	s.notifyLocked()
	return nil
}

// Rebase points the store at another settings file and adopts its contents.
// It is used when the data root changes in-process.
func (s *Store) Rebase(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	current, exists, err := load(path)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !exists {
		if err := s.write(current); err != nil {
			return err
		}
	}
	s.path = path
	s.current = current
	s.notifyLocked()
	return nil
}

// Reload rereads the current settings file after it was replaced on disk.
func (s *Store) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, _, err := load(s.path)
	if err != nil {
		return err
	}
	s.current = current
	s.notifyLocked()
	return nil
}

// Reset restores the published defaults.
func (s *Store) Reset() (Settings, error) {
	next := Default()
	if err := s.Replace(next); err != nil {
		return Settings{}, err
	}
	return next, nil
}

func (s *Store) write(next Settings) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := atomicfile.WriteFile(s.path, data, 0o644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

func load(path string) (Settings, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), false, nil
	}
	if err != nil {
		return Settings{}, false, fmt.Errorf("read settings: %w", err)
	}
	next := Default()
	if err := json.Unmarshal(data, &next); err != nil {
		slog.Error("settings file is unreadable; using defaults", "module", "settings", "path", path, "error", err)
		return Default(), true, nil
	}
	if err := validateDecoded(next); err != nil {
		slog.Error("settings file has invalid values; using defaults", "module", "settings", "path", path, "error", err)
		return Default(), true, nil
	}
	return next, true, nil
}

func merge(current Settings, patch map[string]any) (Settings, error) {
	data, err := json.Marshal(current)
	if err != nil {
		return Settings{}, fmt.Errorf("encode current settings: %w", err)
	}
	var base map[string]any
	if err := json.Unmarshal(data, &base); err != nil {
		return Settings{}, fmt.Errorf("decode current settings: %w", err)
	}
	deepMerge(base, patch)

	merged, err := json.Marshal(base)
	if err != nil {
		return Settings{}, fmt.Errorf("encode merged settings: %w", err)
	}
	next := Default()
	if err := json.Unmarshal(merged, &next); err != nil {
		return Settings{}, fmt.Errorf("invalid settings patch: %w", err)
	}
	return next, nil
}

func deepMerge(base, patch map[string]any) {
	for key, value := range patch {
		if existing, ok := base[key]; ok {
			if existingMap, ok := existing.(map[string]any); ok {
				if patchMap, ok := value.(map[string]any); ok {
					deepMerge(existingMap, patchMap)
					continue
				}
			}
		}
		base[key] = value
	}
}

func validate(s Settings) error {
	if err := validateDecoded(s); err != nil {
		return err
	}
	for id := range s.Shortcuts.GlobalDisabled {
		if _, ok := shortcut.GlobalActionByID(id); !ok {
			return fmt.Errorf("shortcuts.globalDisabled.%s is unknown", id)
		}
	}
	active := s.Shortcuts.ActiveGlobals()
	for i := 0; i < len(active); i++ {
		for j := i + 1; j < len(active); j++ {
			if shortcut.Equal(active[i], active[j]) {
				return errors.New("global shortcuts must be unique")
			}
		}
	}
	return validateAppShortcuts(s)
}

// pruneShortcutOverrides drops zero in-app overrides, false global disabled
// flags and empty maps so resetting leaves no trace in settings.json.
func pruneShortcutOverrides(s *Settings) {
	for id, override := range s.Shortcuts.App {
		if override == (shortcut.Override{}) {
			delete(s.Shortcuts.App, id)
		}
	}
	if len(s.Shortcuts.App) == 0 {
		s.Shortcuts.App = nil
	}
	for id, disabled := range s.Shortcuts.GlobalDisabled {
		if !disabled {
			delete(s.Shortcuts.GlobalDisabled, id)
		}
	}
	if len(s.Shortcuts.GlobalDisabled) == 0 {
		s.Shortcuts.GlobalDisabled = nil
	}
}

// validateAppShortcuts checks every stored in-app shortcut override and makes
// sure no two enabled actions, or an action and a global shortcut, share a
// key combination.
func validateAppShortcuts(s Settings) error {
	for id, override := range s.Shortcuts.App {
		action, ok := shortcut.ActionByID(id)
		if !ok || action.Scope != shortcut.ScopeApp {
			return fmt.Errorf("shortcuts.app.%s is unknown", id)
		}
		if err := shortcut.ValidateOverride(action, override); err != nil {
			return fmt.Errorf("shortcuts.app.%s: %w", id, err)
		}
	}
	mac := runtime.GOOS == "darwin"
	if id, conflict := shortcut.AppBindingConflict(s.Shortcuts.App, mac); conflict {
		return fmt.Errorf("shortcuts.app.%s conflicts with another shortcut", id)
	}
	global := s.Shortcuts.ActiveGlobals()
	for id, binding := range shortcut.AppBindings(s.Shortcuts.App, mac) {
		if binding == "" {
			continue
		}
		for _, hotkey := range global {
			if shortcut.ActionMatches(id, binding, hotkey) {
				return fmt.Errorf("shortcuts.app.%s conflicts with a global shortcut", id)
			}
		}
	}
	return nil
}

func validateDecoded(s Settings) error {
	for _, validate := range []func(Settings) error{
		validateAppearance,
		validateCapture,
		validateContent,
		validateSounds,
		validateDisplay,
		validateSensitive,
		validateHistory,
		validateWindow,
	} {
		if err := validate(s); err != nil {
			return err
		}
	}
	return nil
}

func validateAppearance(s Settings) error {
	if err := validateOneOf("appearance.theme", s.Appearance.Theme, ThemeAuto, ThemeLight, ThemeDark); err != nil {
		return err
	}
	return validateOneOf("appearance.language", s.Appearance.Language, LanguageAuto, LanguageZhCN, LanguageEnUS)
}

func validateCapture(s Settings) error {
	if s.Clipboard.Capture.MaxTextMB > 1024 {
		return fmt.Errorf("clipboard.capture.maxTextMb is out of range: %d", s.Clipboard.Capture.MaxTextMB)
	}
	if s.Clipboard.Capture.MaxImageMB > 1024 {
		return fmt.Errorf("clipboard.capture.maxImageMb is out of range: %d", s.Clipboard.Capture.MaxImageMB)
	}
	return nil
}

func validateContent(s Settings) error {
	if err := validateOneOf("clipboard.content.autoPaste", s.Clipboard.Content.AutoPaste,
		AutoPasteDisabled, AutoPasteSingleClickPaste, AutoPasteDoubleClickPaste,
		AutoPasteSingleClickCopy, AutoPasteDoubleClickCopy); err != nil {
		return err
	}
	return validateOneOf("clipboard.content.sort", s.Clipboard.Content.Sort,
		SortCreatedAt, SortUpdatedAt, SortUseCount)
}

func validateSounds(s Settings) error {
	if err := validateSound("clipboard.sounds.copy", s.Clipboard.Sounds.Copy); err != nil {
		return err
	}
	return validateSound("clipboard.sounds.paste", s.Clipboard.Sounds.Paste)
}

func validateSound(field string, sound Sound) error {
	if err := validateOneOf(field+".effect", sound.Effect, SoundTap, SoundDrop, SoundChime, SoundCustom); err != nil {
		return err
	}
	if sound.Effect != SoundCustom && sound.CustomHash == "" && sound.CustomName == "" {
		return nil
	}
	if !ValidSoundHash(sound.CustomHash) {
		return fmt.Errorf("%s.customHash is invalid", field)
	}
	name := sound.CustomName
	if strings.TrimSpace(name) == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00\r\n") {
		return fmt.Errorf("%s.customName must be a file name", field)
	}
	return nil
}

// ValidSoundHash accepts the canonical lowercase BLAKE3 digest used as the file name.
func ValidSoundHash(hash string) bool {
	return len(hash) == 64 && strings.Trim(hash, "0123456789abcdef") == ""
}

func validateDisplay(s Settings) error {
	return validateOneOf("clipboard.display.density", s.Clipboard.Display.Density,
		DensityCompact, DensityStandard, DensityComfortable)
}

func validateSensitive(s Settings) error {
	return validateOneOf("clipboard.sensitive.handling", s.Clipboard.Sensitive.Handling,
		SecretHandlingSkip, SecretHandlingMask, SecretHandlingShow)
}

func validateHistory(s Settings) error {
	if err := validateOneOf("clipboard.history.retention.unit", s.Clipboard.History.Retention.Unit,
		RetentionHours, RetentionDays, RetentionWeeks, RetentionMonths, RetentionForever); err != nil {
		return err
	}
	if s.Clipboard.History.MaxStorageMB > 1024*1024 {
		return fmt.Errorf("clipboard.history.maxStorageMb is out of range: %d", s.Clipboard.History.MaxStorageMB)
	}
	return nil
}

func validateWindow(s Settings) error {
	return validateOneOf("clipboard.window.position", s.Clipboard.Window.Position,
		PositionRemember, PositionFollowCursor, PositionCenter)
}

func validateOneOf[T comparable](field string, value T, allowed ...T) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return fmt.Errorf("%s is invalid: %v", field, value)
}
