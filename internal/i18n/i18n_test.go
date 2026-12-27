package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestCatalogsShareEveryKey(t *testing.T) {
	zh := readCatalog(t, LanguageZhCN)
	en := readCatalog(t, LanguageEnUS)
	for key := range zh {
		if _, ok := en[key]; !ok {
			t.Errorf("missing en-US translation for %q", key)
		}
	}
	for key := range en {
		if _, ok := zh[key]; !ok {
			t.Errorf("missing zh-CN translation for %q", key)
		}
	}
}

func TestCatalogCoversEveryDeclaredKey(t *testing.T) {
	declared := declaredKeys(t)
	zh := readCatalog(t, LanguageZhCN)
	en := readCatalog(t, LanguageEnUS)
	for key := range declared {
		if _, ok := zh[key]; !ok {
			t.Errorf("zh-CN is missing the declared key %q", key)
		}
		if _, ok := en[key]; !ok {
			t.Errorf("en-US is missing the declared key %q", key)
		}
	}
	for key := range zh {
		if !declared[key] {
			t.Errorf("catalog key %q has no Key constant", key)
		}
	}
}

// declaredKeys reads the compile-time Key constants from keys.go so a UI
// string cannot ship without its translation.
func declaredKeys(t *testing.T) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "keys.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		value, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for index, name := range value.Names {
			if index >= len(value.Values) {
				continue
			}
			call, ok := value.Values[index].(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				continue
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			key, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatalf("%s has an invalid key literal: %v", name.Name, err)
			}
			declared[key] = true
		}
		return true
	})
	if len(declared) == 0 {
		t.Fatal("no i18n keys were declared in keys.go")
	}
	return declared
}

func TestCatalogFilesUseNestedObjects(t *testing.T) {
	var check func(lang, prefix string, values map[string]any)
	check = func(lang, prefix string, values map[string]any) {
		for key, value := range values {
			path := prefix + "." + key
			if prefix == "" {
				path = key
			}
			if strings.Contains(key, ".") {
				t.Errorf("%s has a flat key segment %q", lang, path)
			}
			switch node := value.(type) {
			case map[string]any:
				check(lang, path, node)
			case string:
			default:
				t.Errorf("%s key %q is not a string or namespace", lang, path)
			}
		}
	}
	for _, lang := range []Language{LanguageZhCN, LanguageEnUS} {
		data, err := localeFS.ReadFile("locales/" + string(lang) + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var catalog map[string]any
		if err := json.Unmarshal(data, &catalog); err != nil {
			t.Fatal(err)
		}
		check(string(lang), "", catalog)
	}
}

func TestSetLanguageSelectsCatalog(t *testing.T) {
	t.Cleanup(func() { SetLanguage(string(LanguageZhCN)) })

	SetLanguage("en-US")
	if got := T(TrayQuit); got != "Quit" {
		t.Fatalf("en-US quit label = %q", got)
	}
	if got := T(PreviewTitleText); got != "Text Preview" {
		t.Fatalf("en-US text preview title = %q", got)
	}
	SetLanguage("zh-CN")
	if got := T(TrayQuit); got != "退出" {
		t.Fatalf("zh-CN quit label = %q", got)
	}
	if got := T(PreviewTitleText); got != "文本预览" {
		t.Fatalf("zh-CN text preview title = %q", got)
	}
}

func TestSetLanguageFallsBackToChinese(t *testing.T) {
	t.Cleanup(func() { SetLanguage(string(LanguageZhCN)) })

	SetLanguage("fr-FR")
	if Current() != LanguageZhCN {
		t.Fatalf("current language = %q", Current())
	}
}

func TestResolveLanguageUsesSystemForAuto(t *testing.T) {
	if got := ResolveLanguage("auto", "en-GB"); got != LanguageEnUS {
		t.Fatalf("auto en-GB = %q", got)
	}
	if got := ResolveLanguage("auto", "zh-Hant-TW"); got != LanguageZhCN {
		t.Fatalf("auto zh-Hant-TW = %q", got)
	}
	if got := ResolveLanguage("auto", "fr-FR"); got != DefaultLanguage {
		t.Fatalf("auto fr-FR = %q", got)
	}
	if got := ResolveLanguage("en-US", "zh-CN"); got != LanguageEnUS {
		t.Fatalf("explicit en-US = %q", got)
	}
}

func TestMissingTranslationFallsBackToDefault(t *testing.T) {
	catalogs := map[Language]map[Key]string{
		LanguageZhCN: {"translated": "默认语言回退", "missing": "仅默认语言", "empty": "空译文回退"},
		LanguageEnUS: {"translated": "Translation", "empty": ""},
	}
	for _, test := range []struct {
		language Language
		key      Key
		want     string
	}{
		{LanguageEnUS, "translated", "Translation"},
		{LanguageEnUS, "missing", "仅默认语言"},
		{LanguageEnUS, "empty", "空译文回退"},
		{LanguageZhCN, "unknown", "unknown"},
		{Language("fr-FR"), "translated", "默认语言回退"},
	} {
		if got := catalogText(catalogs, test.language, test.key); got != test.want {
			t.Errorf("%s %s = %q, want %q", test.language, test.key, got, test.want)
		}
	}
}

func TestParseCatalogRejectsInvalidValues(t *testing.T) {
	for _, data := range []string{
		`null`,
		`[]`,
		`{"message": null}`,
		`{"message": 1}`,
		`{"message": true}`,
		`{"message": []}`,
		`{"message":`,
	} {
		if _, err := parseCatalog([]byte(data)); err == nil {
			t.Errorf("accepted invalid catalog %s", data)
		}
	}
}

func TestTranslationsSupportConcurrentLanguageChanges(t *testing.T) {
	t.Cleanup(func() { SetLanguage(string(LanguageZhCN)) })
	var readers sync.WaitGroup
	for range 8 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for range 200 {
				if got := T(TrayQuit); got != "Quit" && got != "退出" {
					t.Errorf("concurrent translation = %q", got)
					return
				}
			}
		}()
	}
	for range 200 {
		SetLanguage(string(LanguageEnUS))
		SetLanguage(string(LanguageZhCN))
	}
	readers.Wait()
}

// TestUserFacingCatalogsReserveThisAppForAppRules keeps app references
// unambiguous: copy about EcoPaste itself names EcoPaste, while 此应用 /
// this app only names the third-party app selected in source app rules, and
// 当前应用 / current app is never used for either.
func TestUserFacingCatalogsReserveThisAppForAppRules(t *testing.T) {
	thisApp := []struct {
		lang Language
		term string
	}{
		{LanguageZhCN, "此应用"},
		{LanguageEnUS, "this app"},
	}
	for _, check := range thisApp {
		for key, text := range readCatalog(t, check.lang) {
			if !strings.Contains(strings.ToLower(text), check.term) {
				continue
			}
			if !strings.HasPrefix(key, "settings.apps.") {
				t.Errorf("%s %s should name EcoPaste instead of %s: %q", check.lang, key, check.term, text)
			}
		}
	}
	for _, check := range []struct {
		lang Language
		term string
	}{
		{LanguageZhCN, "当前应用"},
		{LanguageEnUS, "current app"},
	} {
		for key, text := range readCatalog(t, check.lang) {
			if strings.Contains(strings.ToLower(text), check.term) {
				t.Errorf("%s %s should not say %s: %q", check.lang, key, check.term, text)
			}
		}
	}
}

func TestUnknownKeyReturnsItsName(t *testing.T) {
	if got := T(Key("missing.key")); got != "missing.key" {
		t.Fatalf("unknown key = %q", got)
	}
}

func TestTfFormatsArguments(t *testing.T) {
	SetLanguage("en-US")
	t.Cleanup(func() { SetLanguage(string(LanguageZhCN)) })

	if got := Tf(TimeDaysAgo, 3); got != "3 days ago" {
		t.Fatalf("days label = %q", got)
	}
}

// Catalog values reach fmt.Sprintf through Tf and fmt.Errorf through the
// translated error keys, so both locales of one key must read as the same
// format string: the same verbs in the same order, and no literal percent
// that fmt would reject at runtime.
func TestCatalogFormatVerbsMatchAcrossLocales(t *testing.T) {
	zh := readCatalog(t, LanguageZhCN)
	en := readCatalog(t, LanguageEnUS)
	for key, text := range zh {
		verbs, stray := scanFormat(text)
		if stray {
			t.Errorf("zh-CN %s has a literal percent outside a verb: %q", key, text)
		}
		enText, ok := en[key]
		if !ok {
			continue
		}
		enVerbs, enStray := scanFormat(enText)
		if enStray {
			t.Errorf("en-US %s has a literal percent outside a verb: %q", key, enText)
		}
		if !slices.Equal(verbs, enVerbs) {
			t.Errorf("%s format verbs differ: zh-CN %q uses %v, en-US %q uses %v", key, text, verbs, enText, enVerbs)
		}
	}
}

// TestScanFormatClassifiesVerbsAndStrays pins the scanner the catalog guard
// relies on, including the shapes real copy uses.
func TestScanFormatClassifiesVerbsAndStrays(t *testing.T) {
	for _, test := range []struct {
		text  string
		verbs []string
		stray bool
	}{
		{text: "已复制 %d 项", verbs: []string{"%d"}},
		{text: "版本 %s（%d）", verbs: []string{"%s", "%d"}},
		{text: "%.1f MB", verbs: []string{"%.1f"}},
		{text: "%w", verbs: []string{"%w"}},
		{text: "完成 100%%", verbs: nil},
		{text: "完成 100%", stray: true},
		{text: "[%s] %[2]d", verbs: []string{"%s", "%[2]d"}},
	} {
		verbs, stray := scanFormat(test.text)
		if stray != test.stray {
			t.Errorf("%q stray = %v, want %v", test.text, stray, test.stray)
		}
		if !slices.Equal(verbs, test.verbs) {
			t.Errorf("%q verbs = %v, want %v", test.text, verbs, test.verbs)
		}
	}
}

// scanFormat lists the conversion specifications in text and reports a
// percent sign that starts neither one of them nor an escaped percent.
func scanFormat(text string) (verbs []string, stray bool) {
	for index := 0; index < len(text); index++ {
		if text[index] != '%' {
			continue
		}
		if index+1 < len(text) && text[index+1] == '%' {
			index++
			continue
		}
		start := index
		index++
		if index < len(text) && text[index] == '[' {
			for index < len(text) && text[index] != ']' {
				index++
			}
			index++
		}
		for index < len(text) && strings.ContainsRune("+#- 0", rune(text[index])) {
			index++
		}
		for index < len(text) && text[index] >= '0' && text[index] <= '9' {
			index++
		}
		if index < len(text) && text[index] == '.' {
			index++
			for index < len(text) && text[index] >= '0' && text[index] <= '9' {
				index++
			}
		}
		if index < len(text) && strings.ContainsRune("bcdoOqxXUeEfFgGstvwT", rune(text[index])) {
			verbs = append(verbs, text[start:index+1])
			continue
		}
		stray = true
		index--
	}
	return verbs, stray
}

func readCatalog(t *testing.T, lang Language) map[string]string {
	t.Helper()
	data, err := localeFS.ReadFile("locales/" + string(lang) + ".json")
	if err != nil {
		t.Fatal(err)
	}
	texts, err := parseCatalog(data)
	if err != nil {
		t.Fatal(err)
	}
	catalog := make(map[string]string, len(texts))
	for key, text := range texts {
		catalog[string(key)] = text
	}
	return catalog
}
