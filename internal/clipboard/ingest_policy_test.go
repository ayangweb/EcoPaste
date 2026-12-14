package clipboard

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/capture"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestCapturePolicyUsesConfiguredLimits(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Capture.MaxTextMB = 8
	cfg.Capture.MaxImageMB = 200
	policy := capturePolicyFor(cfg)
	if policy.maxTextBytes != 8<<20 || policy.maxImageBytes != 200<<20 {
		t.Errorf("capture limits = %d, %d", policy.maxTextBytes, policy.maxImageBytes)
	}
}

func TestCapturePolicyUsesConfiguredOrder(t *testing.T) {
	cfg := settings.Default().Clipboard
	cfg.Capture.Order = []capture.Kind{capture.Text, capture.Files}
	policy := capturePolicyFor(cfg)
	want := capture.NormalizeOrder(cfg.Capture.Order)
	if !reflect.DeepEqual(policy.order, want) {
		t.Fatalf("policy order = %v, want %v", policy.order, want)
	}

	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := &Service{Images: storage.NewImageStore(t.TempDir())}
	item, err := service.buildItem(Payload{Text: "plain", Files: []string{file}}, SourceApp{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if item == nil || item.Kind != database.KindText {
		t.Fatalf("configured text-first order selected %+v", item)
	}
}

func TestBuildItemSecretPolicyAcrossRepresentations(t *testing.T) {
	pngBytes := ingestFixturePNG(t)
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := "sk-" + strings.Repeat("z", 32)
	for _, representation := range []struct {
		name    string
		payload Payload
		order   []capture.Kind
		kind    database.Kind
		subKind database.SubKind
	}{
		{name: "plain", kind: database.KindText},
		{name: "html", payload: Payload{HTML: "<b>content</b>"}, kind: database.KindText, subKind: database.SubHTML},
		{name: "rtf", payload: Payload{RTF: "{\\rtf1 content}"}, kind: database.KindText, subKind: database.SubRTF},
		{name: "files", payload: Payload{Files: []string{file}, HTML: "<b>content</b>", PNG: pngBytes}, kind: database.KindFiles},
		{name: "image", payload: Payload{PNG: pngBytes, HTML: "<b>content</b>"}, kind: database.KindImage},
		{name: "text first", payload: Payload{Files: []string{file}, PNG: pngBytes, HTML: "<b>content</b>"},
			order: []capture.Kind{capture.Text}, kind: database.KindText},
		{name: "rtf first", payload: Payload{HTML: "<b>content</b>", RTF: "{\\rtf1 content}", PNG: pngBytes},
			order: []capture.Kind{capture.RTF}, kind: database.KindText, subKind: database.SubRTF},
	} {
		for _, policy := range []struct {
			name     string
			handling settings.SecretHandling
			mode     sourceapp.Mode
			collect  bool
		}{
			{"global skip", settings.SecretHandlingSkip, sourceapp.ModeAllowed, false},
			{"global mask", settings.SecretHandlingMask, sourceapp.ModeAllowed, true},
			{"skip overrides mask", settings.SecretHandlingMask, sourceapp.ModeSkipSensitive, false},
			{"skip overrides show", settings.SecretHandlingShow, sourceapp.ModeSkipSensitive | sourceapp.ModeBlockWake | sourceapp.ModePastePlain, false},
		} {
			for _, sensitive := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/secret=%t", representation.name, policy.name, sensitive), func(t *testing.T) {
					cfg := settings.Default().Clipboard
					cfg.Sensitive.Handling = policy.handling
					source := SourceApp{ID: "com.example.editor"}
					resources := t.TempDir()
					service := &Service{Images: storage.NewImageStore(resources), SourceApps: sourceapp.NewPolicy()}
					service.SourceApps.Apply(sourceapp.Permission{AppID: source.ID, Mode: policy.mode, Origin: sourceapp.OriginUser})
					service.policy.order = representation.order
					payload := representation.payload
					payload.Text = " ordinary text "
					if sensitive {
						payload.Text = " \n" + secret + "\n "
					}
					item, err := service.buildItem(payload, source, cfg)
					if err != nil {
						t.Fatal(err)
					}
					if sensitive && !policy.collect {
						if item != nil {
							t.Fatal("blocked secret produced an item")
						}
						entries, err := os.ReadDir(resources)
						if err != nil || len(entries) != 0 {
							t.Fatalf("blocked payload wrote image resources: entries=%d err=%v", len(entries), err)
						}
						return
					}
					if item == nil || item.Kind != representation.kind {
						t.Fatalf("selected item does not have kind %q", representation.kind)
					}
					if representation.subKind == "" {
						if item.SubKind != nil {
							t.Fatal("unexpected text subtype")
						}
					} else if item.SubKind == nil || *item.SubKind != representation.subKind {
						t.Fatalf("selected item does not have subtype %q", representation.subKind)
					}
					if item.IsSensitive != (sensitive && representation.kind == database.KindText) {
						t.Fatal("selected representation has an incorrect sensitivity flag")
					}
					if item.SourceAppID == nil || *item.SourceAppID != source.ID {
						t.Fatal("selected representation lost its source")
					}
					if item.Kind == database.KindText && (item.SearchText == nil || *item.SearchText != strings.TrimSpace(payload.Text)) {
						t.Fatal("text representation lost its trimmed plain fallback")
					}
				})
			}
		}
	}
}

func TestBuildItemCopyPlainSourceDropsRichText(t *testing.T) {
	cfg := settings.Default().Clipboard
	policy := sourceapp.NewPolicy()
	source := SourceApp{ID: "com.example.editor"}
	service := &Service{Images: storage.NewImageStore(t.TempDir()), SourceApps: policy}
	payload := Payload{Text: "plain body", HTML: "<b>plain body</b>", RTF: "{\\rtf1 plain body}"}

	for _, mode := range []sourceapp.Mode{
		sourceapp.ModeCopyPlain,
		sourceapp.ModeCopyPlain | sourceapp.ModePastePlain | sourceapp.ModeBlockWake | sourceapp.ModeSkipSensitive,
	} {
		policy.Apply(sourceapp.Permission{AppID: source.ID, Mode: mode, Origin: sourceapp.OriginUser})
		item, err := service.buildItem(payload, source, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if item == nil || item.Kind != database.KindText || item.Content != payload.Text || item.SubKind != nil {
			t.Errorf("mode %v did not keep only the plain text", mode)
		}
	}

	item, err := service.buildItem(payload, SourceApp{ID: "com.example.other"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if item == nil || item.SubKind == nil || *item.SubKind != database.SubHTML {
		t.Fatalf("unrestricted item = %+v", item)
	}

	payload.PNG = ingestFixturePNG(t)
	image, err := service.buildItem(payload, source, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if image == nil || image.Kind != database.KindImage {
		t.Fatalf("copy-plain image item = %+v", image)
	}
	payload.Files = []string{t.TempDir()}
	files, err := service.buildItem(payload, source, cfg)
	if err != nil || files == nil || files.Kind != database.KindFiles {
		t.Fatalf("copy-plain changed file priority, err=%v", err)
	}
}

func TestBuildItemSecretPolicyPrecedesImageErrors(t *testing.T) {
	secret := "sk-" + strings.Repeat("z", 32)
	for _, collect := range []bool{false, true} {
		t.Run(fmt.Sprintf("collect=%t", collect), func(t *testing.T) {
			cfg := settings.Default().Clipboard
			if collect {
				cfg.Sensitive.Handling = settings.SecretHandlingMask
			} else {
				cfg.Sensitive.Handling = settings.SecretHandlingSkip
			}
			service := &Service{Images: storage.NewImageStore(t.TempDir())}
			item, err := service.buildItem(Payload{Text: secret, PNG: []byte("invalid PNG")}, SourceApp{}, cfg)
			if item != nil {
				t.Fatal("invalid PNG produced an item")
			}
			if collect && err == nil {
				t.Fatal("allowed image lost its decode error")
			}
			if !collect && err != nil {
				t.Fatal("blocked secret reached image decoding")
			}
		})
	}
}

func TestBuildItemTextLimitsPreserveRepresentationChoice(t *testing.T) {
	large := strings.Repeat("a", 1024*1024+1)
	secret := "sk-" + strings.Repeat("z", 32)
	for _, test := range []struct {
		name     string
		payload  Payload
		wantItem bool
	}{
		{name: "oversized plain", payload: Payload{Text: large}},
		{name: "oversized html does not fall through", payload: Payload{Text: "plain", HTML: large}},
		{name: "oversized rtf does not fall through", payload: Payload{Text: "plain", RTF: large}},
		{name: "html limits use content", payload: Payload{Text: large + " " + secret, HTML: "<b>content</b>"}, wantItem: true},
		{name: "rtf limits use content", payload: Payload{Text: large + " " + secret, RTF: "{\\rtf1 content}"}, wantItem: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := settings.Default().Clipboard
			service := &Service{}
			service.policy.maxTextBytes = 1 << 20
			item, err := service.buildItem(test.payload, SourceApp{}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if (item != nil) != test.wantItem {
				t.Fatalf("item present=%t, want %t", item != nil, test.wantItem)
			}
			if item != nil && !item.IsSensitive {
				t.Fatal("large plain fallback lost its sensitivity flag")
			}
		})
	}
}

func ingestFixturePNG(tb testing.TB) []byte {
	tb.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		tb.Fatal(err)
	}
	return data.Bytes()
}
