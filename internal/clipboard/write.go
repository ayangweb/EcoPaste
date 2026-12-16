package clipboard

import (
	"context"
	"fmt"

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
	var payload WritePayload
	switch item.Kind {
	case database.KindText:
		plain := item.Content
		if item.SearchText != nil && *item.SearchText != "" {
			plain = *item.SearchText
		}
		payload.Text = plain
		if !plainText && item.SubKind != nil {
			switch *item.SubKind {
			case database.SubHTML:
				payload.HTML = item.Content
			case database.SubRTF:
				payload.RTF = item.Content
			}
		}
	case database.KindImage:
		png, err := s.Images.Read(item.Content)
		if err != nil {
			return WritePayload{}, fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
		}
		payload.PNG = png
	case database.KindFiles:
		payload.Files = DecodeFiles(item.Content)
	default:
		return WritePayload{}, fmt.Errorf("unknown clipboard kind %q", item.Kind)
	}
	if err := s.applyFormats(&payload, item.Formats, plainText); err != nil {
		return WritePayload{}, err
	}
	return payload, nil
}

func (s *Service) applyFormats(payload *WritePayload, formats []database.ItemFormat, plainText bool) error {
	for _, format := range formats {
		switch format.Kind {
		case database.FormatText:
			if payload.Text == "" {
				payload.Text = format.Content
			}
		case database.FormatHTML:
			if !plainText && payload.HTML == "" {
				payload.HTML = format.Content
			}
		case database.FormatRTF:
			if !plainText && payload.RTF == "" {
				payload.RTF = format.Content
			}
		case database.FormatImage:
			if len(payload.PNG) == 0 {
				png, err := s.Images.Read(format.Content)
				if err != nil {
					return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
				}
				payload.PNG = png
			}
		case database.FormatFiles:
			if len(payload.Files) == 0 {
				payload.Files = DecodeFiles(format.Content)
			}
		}
	}
	return nil
}

// WriteItem puts an item back on the pasteboard and suppresses the
// watcher's own capture of that write.
func (s *Service) WriteItem(ctx context.Context, item *database.Item, plainText bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, err := s.BuildWrite(item, plainText)
	if err != nil {
		return err
	}
	if s.Writer == nil {
		return fmt.Errorf("no pasteboard writer")
	}
	write := func() (int, bool, error) { return s.Writer.Write(payload) }
	if s.Guard != nil {
		return s.Guard.Write(write)
	}
	if _, _, err := write(); err != nil {
		return err
	}
	return nil
}
