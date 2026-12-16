package clipboard

import (
	"context"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// SummaryMaxChars is the list summary's published limit.
const SummaryMaxChars = 256

// capturePolicy is the size limits used when turning a snapshot into one
// history row. Tests may override it through Service.policy.
type capturePolicy struct {
	maxTextBytes  int64
	maxImageBytes int64
}

func capturePolicyFor(cfg settings.Clipboard) capturePolicy {
	return capturePolicy{
		maxTextBytes:  int64(cfg.Capture.MaxTextMB) << 20,
		maxImageBytes: int64(cfg.Capture.MaxImageMB) << 20,
	}
}

// Service turns pasteboard snapshots into history rows.
type Service struct {
	DB             *database.DB
	Images         *storage.ImageStore
	Settings       func() settings.Clipboard
	SourceApps     *sourceapp.Policy
	Guard          *Guard
	Writer         Writer
	CacheFileIcons func(context.Context, []string)

	policy capturePolicy
}

func (s *Service) capturePolicy(cfg settings.Clipboard) capturePolicy {
	policy := capturePolicyFor(cfg)
	if s.policy.maxTextBytes > 0 {
		policy.maxTextBytes = s.policy.maxTextBytes
	}
	if s.policy.maxImageBytes > 0 {
		policy.maxImageBytes = s.policy.maxImageBytes
	}
	return policy
}

// Capture stores one snapshot, or returns changed=false when the settings
// exclude it or its size exceeds a limit.
func (s *Service) Capture(ctx context.Context, payload Payload, source SourceApp) (id string, changed bool, err error) {
	id, changed, _, err = s.CaptureDetailed(ctx, payload, source)
	return id, changed, err
}

// CaptureDetailed also reports whether the snapshot reused an existing row.
func (s *Service) CaptureDetailed(ctx context.Context, payload Payload, source SourceApp) (id string, changed, deduplicated bool, err error) {
	cfg := settings.Default().Clipboard
	if s.Settings != nil {
		cfg = s.Settings()
	}
	item, err := s.buildItem(payload, source, cfg)
	if err != nil {
		return "", false, false, err
	}
	if item == nil {
		return "", false, false, nil
	}
	if source.ID != "" {
		if err := s.DB.EnsureApp(ctx, source.ID, source.Name, source.IconFile); err != nil {
			return "", false, false, err
		}
	}
	id, deduplicated, err = s.DB.Upsert(ctx, item)
	if err != nil {
		return "", false, false, err
	}
	if item.Kind == database.KindFiles && s.CacheFileIcons != nil {
		s.CacheFileIcons(ctx, DecodeFiles(item.Content))
	}
	return id, true, deduplicated, nil
}

// buildItem keeps the most specific representation a snapshot carries. The
// precedence is fixed: files, image, HTML, RTF, then plain text. A source rule
// that copies as plain text drops the rich-text steps.
func (s *Service) buildItem(payload Payload, source SourceApp, cfg settings.Clipboard) (*database.Item, error) {
	mode := s.SourceApps.ModeFor(source.ID)
	if mode.Has(sourceapp.ModeBlockCapture) {
		return nil, nil
	}
	collectSecrets := cfg.Sensitive.CollectsSecrets() && !mode.Has(sourceapp.ModeSkipSensitive)
	plain := strings.TrimSpace(payload.Text)
	// Block the whole snapshot before writing images or choosing a representation.
	if !collectSecrets && ContainsSecret(plain) {
		return nil, nil
	}
	policy := s.capturePolicy(cfg)
	if cfg.Capture.KeepAllFormats {
		return s.buildMultiFormatItem(payload, plain, source, mode, policy, collectSecrets)
	}
	if item := filesItem(payload); item != nil {
		return s.withSource(item, source), nil
	}
	item, err := s.imageItem(payload, policy.maxImageBytes)
	if err != nil {
		return nil, err
	}
	if item != nil {
		return s.withSource(item, source), nil
	}
	// Applications that copy as plain text still record attachments above;
	// formatted text falls through to the plain representation.
	if plain != "" && !mode.Has(sourceapp.ModeCopyPlain) {
		if strings.TrimSpace(payload.HTML) != "" {
			return s.textItem(payload.HTML, plain, database.SubHTML, policy.maxTextBytes, source, collectSecrets), nil
		}
		if strings.TrimSpace(payload.RTF) != "" {
			return s.textItem(payload.RTF, plain, database.SubRTF, policy.maxTextBytes, source, collectSecrets), nil
		}
	}
	if plain == "" {
		return nil, nil
	}
	return s.textItem(plain, plain, "", policy.maxTextBytes, source, collectSecrets), nil
}

// buildMultiFormatItem keeps every eligible representation on one history
// row. The primary kind still follows the fixed precedence so lists and
// previews keep their existing shape; the remaining formats are stored as
// alternates and written back together.
func (s *Service) buildMultiFormatItem(payload Payload, plain string, source SourceApp, mode sourceapp.Mode, policy capturePolicy, collectSecrets bool) (*database.Item, error) {
	copyPlain := mode.Has(sourceapp.ModeCopyPlain)
	filesContent := strings.Join(payload.Files, "\n")
	hasFiles := len(payload.Files) > 0 && filesContent != ""
	htmlAccepted := !copyPlain && strings.TrimSpace(payload.HTML) != "" && !exceeds(len(payload.HTML), policy.maxTextBytes)
	rtfAccepted := !copyPlain && strings.TrimSpace(payload.RTF) != "" && !exceeds(len(payload.RTF), policy.maxTextBytes)
	plainAccepted := plain != "" && !exceeds(len(plain), policy.maxTextBytes)
	image, imageErr := s.imageItem(payload, policy.maxImageBytes)
	if imageErr != nil {
		if !hasFiles && !htmlAccepted && !rtfAccepted && !plainAccepted {
			return nil, imageErr
		}
		// A malformed image should not discard the other usable formats.
		image = nil
	}

	var item *database.Item
	switch {
	case hasFiles:
		item = filesItem(Payload{Files: payload.Files})
	case image != nil:
		item = image
	case htmlAccepted:
		item = s.textItem(payload.HTML, plain, database.SubHTML, policy.maxTextBytes, source, collectSecrets)
	case rtfAccepted:
		item = s.textItem(payload.RTF, plain, database.SubRTF, policy.maxTextBytes, source, collectSecrets)
	case plainAccepted:
		item = s.textItem(plain, plain, "", policy.maxTextBytes, source, collectSecrets)
	default:
		return nil, nil
	}
	if item == nil {
		return nil, nil
	}
	item = s.withSource(item, source)
	if item.Kind != database.KindText && collectSecrets && ContainsSecret(plain) {
		item.IsSensitive = true
	}

	var formats []database.ItemFormat
	if item.Kind == database.KindText {
		subKind := ""
		if item.SubKind != nil {
			subKind = string(*item.SubKind)
		}
		if htmlAccepted && subKind != string(database.SubHTML) {
			formats = append(formats, database.ItemFormat{Kind: database.FormatHTML, Content: payload.HTML})
		}
		if rtfAccepted && subKind != string(database.SubRTF) {
			formats = append(formats, database.ItemFormat{Kind: database.FormatRTF, Content: payload.RTF})
		}
	} else {
		if plainAccepted {
			formats = append(formats, database.ItemFormat{Kind: database.FormatText, Content: plain})
		}
		if htmlAccepted {
			formats = append(formats, database.ItemFormat{Kind: database.FormatHTML, Content: payload.HTML})
		}
		if rtfAccepted {
			formats = append(formats, database.ItemFormat{Kind: database.FormatRTF, Content: payload.RTF})
		}
	}
	if image != nil && item.Kind != database.KindImage {
		formats = append(formats, database.ItemFormat{Kind: database.FormatImage, Content: image.Content})
	}
	if hasFiles && item.Kind != database.KindFiles {
		formats = append(formats, database.ItemFormat{Kind: database.FormatFiles, Content: filesContent})
	}
	item.Formats = formats
	return item, nil
}

func filesItem(payload Payload) *database.Item {
	if len(payload.Files) == 0 {
		return nil
	}
	content := strings.Join(payload.Files, "\n")
	return &database.Item{
		Kind:        database.KindFiles,
		Content:     content,
		ContentHash: database.Hash(database.KindFiles, content),
		FileTypes:   fileTypes(payload.Files),
	}
}

func (s *Service) imageItem(payload Payload, maxBytes int64) (*database.Item, error) {
	if len(payload.PNG) == 0 || exceeds(len(payload.PNG), maxBytes) {
		return nil, nil
	}
	stored, err := s.Images.StorePNG(payload.PNG)
	if err != nil {
		return nil, err
	}
	return &database.Item{
		Kind:        database.KindImage,
		Content:     stored.FileName,
		ContentHash: database.Hash(database.KindImage, stored.FileName),
		Size:        &stored.Size,
		Width:       &stored.Width,
		Height:      &stored.Height,
	}, nil
}

func (s *Service) textItem(content, plain string, sub database.SubKind, maxBytes int64, source SourceApp, collectSecrets bool) *database.Item {
	if exceeds(len(content), maxBytes) {
		return nil
	}
	size := int64(len(content))
	search := plain
	summary := summarize(plain)
	item := &database.Item{
		Kind:        database.KindText,
		Content:     content,
		ContentHash: database.Hash(database.KindText, content),
		SearchText:  &search,
		Summary:     summary,
		Size:        &size,
		IsSensitive: collectSecrets && ContainsSecret(plain),
	}
	if sub != "" {
		item.SubKind = &sub
	} else if kind, ok := DetectTextSubKind(plain); ok {
		item.SubKind = &kind
	}
	return s.withSource(item, source)
}

func (s *Service) withSource(item *database.Item, source SourceApp) *database.Item {
	if source.ID != "" {
		id := source.ID
		item.SourceAppID = &id
	}
	return item
}

func exceeds(size int, maxBytes int64) bool {
	return maxBytes > 0 && int64(size) > maxBytes
}

func summarize(plain string) *string {
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" {
		return nil
	}
	characters := 0
	for offset := range trimmed {
		if characters == SummaryMaxChars {
			prefix := trimmed[:offset]
			if utf8.ValidString(prefix) {
				trimmed = strings.Clone(prefix)
			} else {
				// Keep one replacement rune per malformed byte when truncating.
				trimmed = string([]rune(prefix))
			}
			break
		}
		characters++
	}
	return &trimmed
}

func fileTypes(paths []string) *string {
	types := make([]string, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		switch {
		case err == nil && info.IsDir():
			types = append(types, "d")
		default:
			types = append(types, "f")
		}
	}
	if len(types) == 0 {
		return nil
	}
	value := strings.Join(types, ",")
	return &value
}

// DecodeFiles splits a file item's content back into paths.
func DecodeFiles(content string) []string {
	content = strings.Trim(content, "\n")
	if content == "" {
		return nil
	}
	paths := strings.Split(content, "\n")
	count := 0
	for _, line := range paths {
		if line != "" {
			paths[count] = line
			count++
		}
	}
	if count < len(paths) {
		// Do not retain slots for discarded empty lines with the result.
		return append([]string(nil), paths[:count]...)
	}
	return paths
}
