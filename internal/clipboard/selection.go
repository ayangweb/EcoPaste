package clipboard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// HistoryFilter keeps paged reads and select-all on the same query contract.
func HistoryFilter(q presentation.HistoryQuery, sort database.Sort) database.Query {
	query := database.Query{Keyword: q.Keyword, Filter: q.Filter, Sort: sort, Limit: q.Limit, Offset: q.Offset}
	if q.GroupID != "" {
		query.GroupID = &q.GroupID
	}
	if q.FavoriteOnly {
		query.Favorite = &q.FavoriteOnly
	}
	return query
}

func MatchingItems(ctx context.Context, db *database.DB, query database.Query) ([]presentation.SelectionItem, error) {
	var items []presentation.SelectionItem
	err := db.MatchingItems(ctx, query, func(item database.Item) {
		row := presentation.SelectionItem{ID: item.ID, Kind: string(item.Kind), Favorite: item.IsFavorite, Pinned: item.IsPinned, CanDelete: !item.IsPinned && !item.IsFavorite}
		if item.GroupID != nil {
			row.GroupID = *item.GroupID
		}
		items = append(items, row)
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// ApplyBatch reports a committed data change even when later image cleanup
// fails, so a panel can reload without repeating an already committed delete.
func (s *Service) ApplyBatch(ctx context.Context, r presentation.BatchRequest) (bool, error) {
	var err error
	switch r.Action {
	case presentation.BatchFavorite, presentation.BatchUnfavorite:
		err = s.DB.SetFavorites(ctx, r.IDs, r.Action == presentation.BatchFavorite)
	case presentation.BatchPin, presentation.BatchUnpin:
		err = s.DB.SetPins(ctx, r.IDs, r.Action == presentation.BatchPin)
	case presentation.BatchMove:
		if r.GroupID != "" {
			group, findErr := s.DB.FindGroup(ctx, r.GroupID)
			if findErr != nil {
				return false, findErr
			}
			if group == nil {
				return false, i18n.Error(i18n.ErrorGroupMissing)
			}
		}
		err = s.DB.SetGroups(ctx, r.IDs, r.GroupID)
	case presentation.BatchDelete:
		var result database.CleanupResult
		result, err = s.DB.DeleteSelection(ctx, r.IDs)
		if err == nil {
			return true, s.removeImages(result.ImageFiles)
		}
	case presentation.BatchCopy, presentation.BatchPaste:
		return s.writeSelection(ctx, r.TransferIDs())
	default:
		return false, fmt.Errorf("unknown batch action %d", r.Action)
	}
	return err == nil, selectionError(err)
}

func selectionError(err error) error {
	if errors.Is(err, database.ErrSelectionChanged) {
		return i18n.Error(i18n.BatchChanged)
	}
	return err
}

func (s *Service) writeSelection(ctx context.Context, ids []string) (bool, error) {
	payload, err := s.SelectionPayload(ctx, ids, storage.NewDragStore(storage.DragRoot()))
	if err != nil {
		return false, err
	}
	if err := s.writePayload(ctx, payload); err != nil {
		return false, err
	}
	if s.Settings == nil || !s.Settings().Content.UpdateOnReuse {
		return false, nil
	}
	if err := s.DB.ReuseSelection(ctx, ids); err != nil {
		if ctx.Err() == nil {
			slog.Error("record clipboard selection reuse", "error", err)
		}
		return false, nil
	}
	return true, nil
}

// SelectionPayload publishes a single clipboard change. File-only targets
// receive staged copies of screenshots, never the history's original paths.
func (s *Service) SelectionPayload(ctx context.Context, ids []string, store *storage.DragStore) (WritePayload, error) {
	var text strings.Builder
	var paths, staged []string
	var imageBytes int64
	stamp := time.Now()
	err := s.DB.VisitSelection(ctx, ids, func(item database.Item) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch item.Kind {
		case database.KindText:
			if len(paths) > 0 {
				return i18n.Error(i18n.BatchMixed)
			}
			value, err := s.BuildWrite(&item, true)
			if err != nil {
				return err
			}
			if text.Len()+len(value.Text)+1 > 64<<20 {
				return i18n.Error(i18n.BatchTooLarge)
			}
			if text.Len() > 0 {
				text.WriteByte('\n')
			}
			text.WriteString(value.Text)
		case database.KindImage, database.KindFiles:
			if text.Len() > 0 {
				return i18n.Error(i18n.BatchMixed)
			}
			if item.Kind == database.KindFiles {
				files := DecodeFiles(item.Content)
				if len(files) == 0 {
					return i18n.Error(i18n.HistoryItemMissing)
				}
				for _, file := range files {
					if _, err := os.Stat(file); err != nil {
						return i18n.Error(i18n.HistoryItemMissing)
					}
				}
				paths = append(paths, files...)
				return nil
			}
			if len(staged) == 0 {
				if _, err := store.RemoveStale(stamp, time.Hour); err != nil {
					return err
				}
			}
			png, err := s.Images.Read(item.Content)
			if err != nil {
				return err
			}
			imageBytes += int64(len(png))
			if imageBytes > 512<<20 {
				return i18n.Error(i18n.BatchTooLarge)
			}
			name := fmt.Sprintf("%s %s %04d.png", i18n.T(i18n.KindImage), stamp.Format("2006-01-02 15.04.05.000000000"), len(paths)+1)
			path, err := store.Write(name, png)
			if err != nil {
				return err
			}
			staged = append(staged, path)
			paths = append(paths, path)
		default:
			return i18n.Error(i18n.BatchMixed)
		}
		return nil
	})
	if err != nil {
		for _, file := range staged {
			_ = os.Remove(file)
		}
		return WritePayload{}, selectionError(err)
	}
	return WritePayload{Text: text.String(), Files: paths}, nil
}
