package clipboard

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
)

// WritePayload is the content handed to the platform pasteboard.
type WritePayload struct {
	Text  string
	HTML  string
	RTF   string
	PNG   []byte
	Files []string
}

// Writer replaces the system pasteboard and returns its resulting change count.
type Writer interface {
	Write(WritePayload) (changeCount int, changed bool, err error)
}

// BuildWrite converts a history row into the pasteboard content that
// reproduces it. plainText drops HTML and RTF but keeps their plain
// fallback.
func (s *Service) BuildWrite(item *database.Item, plainText bool) (WritePayload, error) {
	if item == nil {
		return WritePayload{}, fmt.Errorf("nil clipboard item")
	}
	switch item.Kind {
	case database.KindText:
		plain := item.Content
		if item.SearchText != nil && *item.SearchText != "" {
			plain = *item.SearchText
		}
		if plainText || item.SubKind == nil {
			return WritePayload{Text: plain}, nil
		}
		switch *item.SubKind {
		case database.SubHTML:
			return WritePayload{Text: plain, HTML: item.Content}, nil
		case database.SubRTF:
			return WritePayload{Text: plain, RTF: item.Content}, nil
		}
		return WritePayload{Text: plain}, nil
	case database.KindImage:
		png, err := s.Images.Read(item.Content)
		if err != nil {
			return WritePayload{}, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
		}
		return WritePayload{PNG: png}, nil
	case database.KindFiles:
		return WritePayload{Files: DecodeFiles(item.Content)}, nil
	}
	return WritePayload{}, fmt.Errorf("unknown clipboard kind %q", item.Kind)
}

// WriteItem puts an item back on the pasteboard and suppresses the watcher's
// own capture of that write. It reports whether the reuse updated the item's
// usage; when clipboard.content.updateOnReuse is enabled, a successful write
// increments use_count and refreshes updated_at.
func (s *Service) WriteItem(ctx context.Context, item *database.Item, plainText bool) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	payload, err := s.BuildWrite(item, plainText)
	if err != nil {
		return false, err
	}
	if err := s.writePayload(ctx, payload); err != nil {
		return false, err
	}
	return s.recordReuse(ctx, item), nil
}

// WriteText replaces the pasteboard with plain text and suppresses the
// watcher's own capture of that write, without touching history usage.
func (s *Service) WriteText(ctx context.Context, text string) error {
	return s.writePayload(ctx, WritePayload{Text: text})
}

func (s *Service) recordReuse(ctx context.Context, item *database.Item) bool {
	if item == nil || item.ID == "" || s.DB == nil || s.Settings == nil || !s.Settings().Content.UpdateOnReuse {
		return false
	}
	if err := s.DB.IncrementUseCount(ctx, item.ID); err != nil {
		if ctx.Err() == nil {
			slog.Error("update reused clipboard item", "module", "clipboard.write", "error", err)
		}
		return false
	}
	return true
}

func (s *Service) writePayload(ctx context.Context, payload WritePayload) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.Writer == nil {
		return fmt.Errorf("no pasteboard writer")
	}
	write := func() (int, bool, error) { return s.Writer.Write(payload) }
	if s.Guard != nil {
		if err := s.Guard.Write(write); err != nil {
			return err
		}
	} else if _, _, err := write(); err != nil {
		return err
	}
	return nil
}
