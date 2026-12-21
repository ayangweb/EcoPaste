// Package i18n resolves user-facing text from the published language setting.
// It is a leaf package so native views and app wiring can share one catalog.
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"
	nsgoi18n "github.com/nsgo-dev/nsgo/i18n"
)

// Language is the published appearance.language value. Auto follows the
// system language and is resolved before translation.
type Language string

const (
	LanguageAuto Language = "auto"
	LanguageZhCN Language = "zh-CN"
	LanguageEnUS Language = "en-US"
)

// DefaultLanguage is the published fallback when a locale cannot be matched.
const DefaultLanguage = LanguageZhCN

// Key identifies a translated string.
type Key string

//go:embed locales/*.json
var localeFS embed.FS

var (
	catalogsOnce sync.Once
	catalogs     map[Language]map[Key]string
	catalog      = nsgoi18n.NewCatalog(string(LanguageZhCN), string(LanguageEnUS))

	current atomic.Value

	// activeCatalog points at the map for the current language so T avoids
	// repeated language lookups on every translated label.
	activeCatalog atomic.Pointer[map[Key]string]

	languageSignal *core.Signal[Language]
)

func init() {
	// NSGo components such as the built-in updater resolve their catalogs
	// against the app language, so register EcoPaste's catalog with NSGo.
	nsgoi18n.SetApp(catalog)
	current.Store(DefaultLanguage)
	texts := loadCatalogs()[DefaultLanguage]
	activeCatalog.Store(&texts)
}

// Supported reports whether language is a selectable catalog language,
// including auto.
func Supported(language Language) bool {
	switch language {
	case LanguageAuto, LanguageZhCN, LanguageEnUS:
		return true
	}
	return false
}

// MatchLocale maps a BCP 47 locale to the closest catalog language.
func MatchLocale(locale string) Language {
	return Language(catalog.Match(locale))
}

// ResolveLanguage turns a stored setting into the language to show. Auto and
// empty settings follow system; unknown values keep the published default.
func ResolveLanguage(requested, system string) Language {
	switch Language(requested) {
	case LanguageAuto:
		return MatchLocale(system)
	case LanguageZhCN:
		return LanguageZhCN
	case LanguageEnUS:
		return LanguageEnUS
	case "":
		return DefaultLanguage
	}
	return DefaultLanguage
}

// SetLanguage selects the catalog used by T and Tf. Unknown values fall back
// to Simplified Chinese, matching the published default.
func SetLanguage(language string) {
	resolved := ResolveLanguage(language, "")
	current.Store(resolved)
	texts := loadCatalogs()[resolved]
	activeCatalog.Store(&texts)
}

// Current reports the active language.
func Current() Language {
	return current.Load().(Language)
}

// Bind attaches the reactive language signal to the app graph. It must run on
// the graph's goroutine before any component reads Watch.
func Bind(cx *core.Scope) {
	if languageSignal == nil {
		languageSignal = core.NewSignalFunc(cx, Current(), func(a, b Language) bool { return a == b })
	}
}

// Publish makes language current and notifies components that read Watch. It
// must run on the graph's goroutine.
func Publish(language Language) {
	if language == LanguageAuto || !Supported(language) {
		language = DefaultLanguage
	}
	if language == Current() {
		return
	}
	SetLanguage(string(language))
	if languageSignal != nil {
		languageSignal.Set(language)
	}
}

// Watch returns the active language and subscribes the running computation
// when the app graph is bound, so translated props update on language change.
func Watch(cx *core.Scope) Language {
	if languageSignal != nil {
		return languageSignal.Get()
	}
	return Current()
}

// T returns the text for key in the active language. Missing translations fall
// back to Simplified Chinese, then to the key itself.
func T(key Key) string {
	if text := (*activeCatalog.Load())[key]; text != "" {
		return text
	}
	if text := loadCatalogs()[DefaultLanguage][key]; text != "" {
		return text
	}
	return string(key)
}

func catalogText(catalogs map[Language]map[Key]string, language Language, key Key) string {
	if text := catalogs[language][key]; text != "" {
		return text
	}
	if text := catalogs[DefaultLanguage][key]; text != "" {
		return text
	}
	return string(key)
}

// Error returns an error whose message is the text for key, for user-facing
// failures that carry no technical detail.
func Error(key Key) error {
	return errors.New(T(key))
}

// Tf is T with fmt.Sprintf arguments. Catalog values are format strings used
// by both Tf and the translated error keys, so every locale of a key must
// carry the same verbs; TestCatalogFormatVerbsMatchAcrossLocales guards that.
func Tf(key Key, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}

func loadCatalogs() map[Language]map[Key]string {
	catalogsOnce.Do(func() {
		catalogs = make(map[Language]map[Key]string, 2)
		for _, lang := range []Language{LanguageZhCN, LanguageEnUS} {
			data, err := localeFS.ReadFile("locales/" + string(lang) + ".json")
			if err != nil {
				panic(fmt.Errorf("i18n: read %s catalog: %w", lang, err))
			}
			texts, err := parseCatalog(data)
			if err != nil {
				panic(fmt.Errorf("i18n: parse %s catalog: %w", lang, err))
			}
			catalogs[lang] = texts
		}
	})
	return catalogs
}

func parseCatalog(data []byte) (map[Key]string, error) {
	var values map[string]any
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, errors.New("catalog must be an object")
	}
	texts := make(map[Key]string)
	var flatten func(string, map[string]any) error
	flatten = func(prefix string, values map[string]any) error {
		for name, value := range values {
			key := prefix + name
			switch value := value.(type) {
			case string:
				texts[Key(key)] = value
			case map[string]any:
				if err := flatten(key+".", value); err != nil {
					return err
				}
			default:
				return fmt.Errorf("message %q must be a string or namespace", key)
			}
		}
		return nil
	}
	if err := flatten("", values); err != nil {
		return nil, err
	}
	return texts, nil
}
