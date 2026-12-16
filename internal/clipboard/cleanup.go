package clipboard

import (
	"context"
	"fmt"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// Cleanup applies the current retention, item-count and storage limits and
// removes image files that belonged to deleted rows.
func (s *Service) Cleanup(ctx context.Context, now time.Time) (database.CleanupResult, error) {
	cfg := settings.Clipboard{}
	if s.Settings != nil {
		cfg = s.Settings()
	}
	cutoff := RetentionCutoff(cfg.History.Retention, now)
	maxCount := int(cfg.History.MaxCount)
	maxStorage := storageLimitBytes(cfg.History.MaxStorageMB)
	if cutoff == nil && maxCount <= 0 && maxStorage <= 0 {
		return database.CleanupResult{}, nil
	}
	result, err := s.DB.CleanupHistory(ctx, cutoff, maxCount)
	if err != nil {
		return result, err
	}
	if err := s.removeImages(result.ImageFiles); err != nil {
		return result, err
	}
	if maxStorage > 0 {
		pruned, err := s.cleanupByStorage(ctx, maxStorage)
		result.Removed += pruned.Removed
		result.ImageFiles = append(result.ImageFiles, pruned.ImageFiles...)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// storageLimitBytes converts the history.maxStorageMb setting to bytes; zero
// disables the limit.
func storageLimitBytes(mb uint32) int64 {
	return int64(mb) << 20
}

func (s *Service) cleanupByStorage(ctx context.Context, limit int64) (database.CleanupResult, error) {
	var out database.CleanupResult
	for {
		used, err := s.historyStorageBytes(ctx)
		if err != nil {
			return out, err
		}
		if used <= limit {
			return out, nil
		}
		candidates, err := s.DB.CleanupCandidates(ctx)
		if err != nil {
			return out, err
		}
		need := used - limit
		count := 0
		var accounted int64
		for _, candidate := range candidates {
			if accounted >= need {
				break
			}
			accounted += s.cleanupCandidateBytes(candidate)
			count++
		}
		if count == 0 {
			return out, nil
		}
		result, err := s.DB.DeleteOldestUnprotected(ctx, count)
		if err != nil {
			return out, err
		}
		out.Removed += result.Removed
		out.ImageFiles = append(out.ImageFiles, result.ImageFiles...)
		if err := s.removeImages(result.ImageFiles); err != nil {
			return out, err
		}
		if result.Removed == 0 {
			return out, nil
		}
	}
}

func (s *Service) cleanupCandidateBytes(candidate database.CleanupCandidate) int64 {
	total := candidate.Bytes
	if s.Images == nil {
		return total
	}
	for _, file := range candidate.ImageFiles {
		if size, err := s.Images.FileSize(file); err == nil {
			total += size
		}
	}
	return total
}

func (s *Service) historyStorageBytes(ctx context.Context) (int64, error) {
	bytes, err := s.DB.HistoryStorageBytes(ctx)
	if err != nil {
		return 0, err
	}
	if s.Images == nil {
		return bytes, nil
	}
	imageBytes, err := s.Images.Usage(ctx)
	if err != nil {
		return 0, err
	}
	return bytes + imageBytes, nil
}

// Clear deletes history according to the caller's keep choices.
func (s *Service) Clear(ctx context.Context, deleteFavorites, deletePinned bool) (database.CleanupResult, error) {
	result, err := s.DB.ClearHistory(ctx, deleteFavorites, deletePinned)
	if err != nil {
		return result, err
	}
	if err := s.removeImages(result.ImageFiles); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) removeImages(files []string) error {
	if s.Images == nil {
		return nil
	}
	var first error
	for _, file := range files {
		if err := s.Images.Remove(file); err != nil && first == nil {
			first = fmt.Errorf("remove cleaned image: %w", err)
		}
	}
	return first
}

// RetentionCutoff converts a retention setting into an absolute cutoff.
// Zero values and "forever" disable the age limit; months use 30 days.
func RetentionCutoff(retention settings.Retention, now time.Time) *time.Time {
	if retention.Value == 0 || retention.Unit == settings.RetentionForever {
		return nil
	}
	var duration time.Duration
	switch retention.Unit {
	case settings.RetentionHours:
		duration = time.Duration(retention.Value) * time.Hour
	case settings.RetentionDays:
		duration = time.Duration(retention.Value) * 24 * time.Hour
	case settings.RetentionWeeks:
		duration = time.Duration(retention.Value) * 7 * 24 * time.Hour
	case settings.RetentionMonths:
		duration = time.Duration(retention.Value) * 30 * 24 * time.Hour
	default:
		return nil
	}
	cutoff := now.Add(-duration)
	return &cutoff
}
