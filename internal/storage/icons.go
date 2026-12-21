package storage

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

// pngIconStore keeps PNG icons as flat files named by their content hash.
// The distinct icon count is bounded by installed apps and file types, so
// sharding the directory adds complexity without a practical benefit.
type pngIconStore struct {
	mu   sync.RWMutex
	root string
	kind string
}

func newPNGIconStore(root, kind string) *pngIconStore {
	return &pngIconStore{root: root, kind: kind}
}

func (s *pngIconStore) rebase(root string) {
	s.mu.Lock()
	s.root = root
	s.mu.Unlock()
}

func (s *pngIconStore) rootDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

// StorePNG writes an icon if it is not already present and returns the
// file name used by the database.
func (s *pngIconStore) StorePNG(data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty %s", s.kind)
	}
	name := imageDigest(data) + ".png"
	if err := writeIfMissing(filepath.Join(s.rootDir(), name), data); err != nil {
		return "", fmt.Errorf("store %s: %w", s.kind, err)
	}
	return name, nil
}

// Path returns the absolute path for an icon file name. Invalid names are
// rejected so imported data cannot escape the icon directory.
func (s *pngIconStore) Path(name string) string {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return ""
	}
	return filepath.Join(s.rootDir(), name)
}

// ExistingPath returns the absolute path for an icon file name when the file
// is still present, combining Path and Exists into one lookup.
func (s *pngIconStore) ExistingPath(name string) string {
	path := s.Path(name)
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// Exists reports whether the icon file is still present.
func (s *pngIconStore) Exists(name string) bool {
	return s.ExistingPath(name) != ""
}

// RemoveUnreferenced deletes PNG icons not present in the referenced set.
// Missing directories are treated as already clean. It returns the files
// removed before ctx was canceled.
func (s *pngIconStore) RemoveUnreferenced(ctx context.Context, referenced map[string]struct{}) (int, int64, error) {
	return s.removeUnreferenced(ctx, referenced, time.Time{})
}

// RemoveUnreferencedBefore is RemoveUnreferenced for files whose modification
// time is before cutoff. Newer files are left in place because they may have
// been written for a history row that is not committed yet.
func (s *pngIconStore) RemoveUnreferencedBefore(ctx context.Context, referenced map[string]struct{}, cutoff time.Time) (int, int64, error) {
	return s.removeUnreferenced(ctx, referenced, cutoff)
}

func (s *pngIconStore) removeUnreferenced(ctx context.Context, referenced map[string]struct{}, cutoff time.Time) (int, int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	root := s.rootDir()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("read %ss: %w", s.kind, err)
	}
	var (
		removed int
		bytes   int64
	)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return removed, bytes, err
		}
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".png") {
			continue
		}
		if _, ok := referenced[name]; ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return removed, bytes, fmt.Errorf("read %s info: %w", s.kind, err)
		}
		if !cutoff.IsZero() && !info.ModTime().Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil && !os.IsNotExist(err) {
			return removed, bytes, fmt.Errorf("remove %s %s: %w", s.kind, name, err)
		}
		removed++
		bytes += info.Size()
	}
	return removed, bytes, nil
}

// IsCanonicalIconPNG reports whether data is already what DownscalePNG would
// produce: an 8-bit RGBA PNG no larger than maxEdge. Icons rendered natively
// at the icon edge satisfy this, so storing them can skip a decode and
// re-encode that would keep the same pixels.
func IsCanonicalIconPNG(data []byte, maxEdge int) bool {
	if maxEdge <= 0 {
		return false
	}
	const (
		bitDepthOffset  = 24
		colorTypeOffset = 25
		truecolorAlpha  = 6
	)
	width, height := PNGDimensions(data)
	if width == 0 || height == 0 || width > maxEdge || height > maxEdge {
		return false
	}
	return len(data) > colorTypeOffset &&
		data[bitDepthOffset] == 8 && data[colorTypeOffset] == truecolorAlpha
}

// DownscalePNG fits an image inside maxEdge and encodes it as an 8-bit PNG.
// Images already within the bound still pass through png.Encode so 16-bit
// source icons do not remain oversized.
func DownscalePNG(data []byte, maxEdge int) ([]byte, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 || maxEdge <= 0 {
		return nil, fmt.Errorf("invalid PNG dimensions")
	}
	scale := min(1.0, float64(maxEdge)/float64(max(width, height)))
	targetWidth := max(1, int(float64(width)*scale))
	targetHeight := max(1, int(float64(height)*scale))
	target := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	if targetWidth == width && targetHeight == height {
		draw.Copy(target, target.Bounds().Min, source, bounds, draw.Over, nil)
	} else {
		draw.CatmullRom.Scale(target, target.Bounds(), source, bounds, draw.Over, nil)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, target); err != nil {
		return nil, fmt.Errorf("encode PNG: %w", err)
	}
	return out.Bytes(), nil
}
