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

// FileReference is one captured file path with the metadata read while
// classifying the snapshot, so icon caching does not need to stat it again.
type FileReference struct {
	Path   string
	IsDir  bool
	Exists bool
}

// Service turns pasteboard snapshots into history rows.
type Service struct {
	DB             *database.DB
	Images         *storage.ImageStore
	Settings       func() settings.Clipboard
	SourceApps     *sourceapp.Policy
	Guard          *Guard
	Writer         Writer
	CacheFileIcons func(context.Context, []FileReference)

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
	var cfg settings.Clipboard
	if s.Settings != nil {
		cfg = s.Settings()
	} else {
		cfg = settings.Default().Clipboard
	}
	item, files, err := s.buildItemWithFiles(payload, source, cfg)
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
	if item.Kind == database.KindFiles && len(files) > 0 && s.CacheFileIcons != nil {
		s.CacheFileIcons(ctx, files)
	}
	return id, true, deduplicated, nil
}

// buildItem keeps the most specific representation a snapshot carries. The
// precedence is fixed: files, image, HTML, RTF, then plain text. A source rule
// that copies as plain text drops the rich-text steps.
func (s *Service) buildItem(payload Payload, source SourceApp, cfg settings.Clipboard) (*database.Item, error) {
	item, _, err := s.buildItemWithFiles(payload, source, cfg)
	return item, err
}

func (s *Service) buildItemWithFiles(payload Payload, source SourceApp, cfg settings.Clipboard) (*database.Item, []FileReference, error) {
	mode := s.SourceApps.ModeFor(source.ID)
	if mode.Has(sourceapp.ModeBlockCapture) {
		return nil, nil, nil
	}
	collectSecrets := cfg.Sensitive.CollectsSecrets() && !mode.Has(sourceapp.ModeSkipSensitive)
	plain := payload.Text
	// Block the whole snapshot before writing images or choosing a representation.
	if !collectSecrets && ContainsSecret(plain) {
		return nil, nil, nil
	}
	policy := s.capturePolicy(cfg)
	if len(payload.Files) > 0 {
		files := inspectFiles(payload.Files)
		return s.withSource(filesItem(payload.Files, files), source), files, nil
	}
	item, err := s.imageItem(payload, policy.maxImageBytes)
	if err != nil {
		return nil, nil, err
	}
	if item != nil {
		return s.withSource(item, source), nil, nil
	}
	// Applications that copy as plain text still record attachments above;
	// formatted text falls through to the plain representation.
	if plain != "" && !mode.Has(sourceapp.ModeCopyPlain) {
		if strings.TrimSpace(payload.HTML) != "" {
			return s.textItem(payload.HTML, plain, database.SubHTML, policy.maxTextBytes, source, collectSecrets), nil, nil
		}
		if strings.TrimSpace(payload.RTF) != "" {
			return s.textItem(payload.RTF, plain, database.SubRTF, policy.maxTextBytes, source, collectSecrets), nil, nil
		}
	}
	if plain == "" {
		return nil, nil, nil
	}
	return s.textItem(plain, plain, "", policy.maxTextBytes, source, collectSecrets), nil, nil
}

func inspectFiles(paths []string) []FileReference {
	files := make([]FileReference, len(paths))
	for index, path := range paths {
		info, err := os.Stat(path)
		files[index] = FileReference{
			Path:   path,
			IsDir:  err == nil && info.IsDir(),
			Exists: err == nil,
		}
	}
	return files
}

func filesItem(paths []string, files []FileReference) *database.Item {
	content := strings.Join(paths, "\n")
	return &database.Item{
		Kind:        database.KindFiles,
		Content:     content,
		ContentHash: database.Hash(database.KindFiles, content),
		FileTypes:   fileTypes(files),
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
	if plain == "" {
		return nil
	}
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" {
		trimmed = plain
	}
	characters := 0
	invalid := false
	for offset, character := range trimmed {
		if characters == SummaryMaxChars {
			prefix := trimmed[:offset]
			if !invalid || utf8.ValidString(prefix) {
				trimmed = strings.Clone(prefix)
			} else {
				// Keep one replacement rune per malformed byte when truncating.
				trimmed = string([]rune(prefix))
			}
			break
		}
		if character == utf8.RuneError {
			invalid = true
		}
		characters++
	}
	return &trimmed
}

func fileTypes(files []FileReference) *string {
	if len(files) == 0 {
		return nil
	}
	types := make([]byte, 0, len(files)*2-1)
	for index, file := range files {
		if index > 0 {
			types = append(types, ',')
		}
		if file.IsDir {
			types = append(types, 'd')
		} else {
			types = append(types, 'f')
		}
	}
	value := string(types)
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
