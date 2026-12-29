package storage

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"

	"github.com/zeebo/blake3"
	"golang.org/x/image/draw"
)

// ThumbnailMaxEdge is the longest edge of a list thumbnail.
const ThumbnailMaxEdge = 300

// ImageStore keeps clipboard images as PNG files sharded by the first
// two hex digits of their content hash.
type ImageStore struct {
	mu   sync.RWMutex
	root string
}

// StoredImage is what ingesting one image produced.
type StoredImage struct {
	FileName string
	Digest   string
	Width    int64
	Height   int64
	Size     int64
}

// NewImageStore returns the image store under a data root.
func NewImageStore(resources string) *ImageStore {
	return &ImageStore{root: filepath.Join(resources, "clipboard-images")}
}

// Rebase points the store at the clipboard images under another data root.
func (s *ImageStore) Rebase(resources string) {
	s.mu.Lock()
	s.root = filepath.Join(resources, "clipboard-images")
	s.mu.Unlock()
}

func (s *ImageStore) rootDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

// StorePNG writes pngBytes if absent and returns the file name stored in
// the item's content column.
func (s *ImageStore) StorePNG(pngBytes []byte) (StoredImage, error) {
	if len(pngBytes) == 0 {
		return StoredImage{}, fmt.Errorf("empty image")
	}
	digest := imageDigest(pngBytes)
	name := digest + ".png"
	path := s.OriginPath(name)
	width, height := PNGDimensions(pngBytes)
	if err := writeIfMissing(path, pngBytes); err != nil {
		return StoredImage{}, fmt.Errorf("store image: %w", err)
	}
	if err := s.writeThumbnail(name, pngBytes, width, height); err != nil {
		return StoredImage{}, err
	}
	return StoredImage{
		FileName: name,
		Digest:   digest,
		Width:    int64(width),
		Height:   int64(height),
		Size:     int64(len(pngBytes)),
	}, nil
}

// validImageName accepts only the names produced by StorePNG — a hex BLAKE3
// digest plus ".png" — so imported or imported-style data cannot name a file
// outside the store.
func validImageName(fileName string) bool {
	if len(fileName) != 68 || fileName[64:] != ".png" {
		return false
	}
	for _, c := range fileName[:64] {
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

// Read returns the original PNG bytes of a stored image.
func (s *ImageStore) Read(fileName string) ([]byte, error) {
	if !validImageName(fileName) {
		return nil, fmt.Errorf("invalid image name %q", fileName)
	}
	return os.ReadFile(s.OriginPath(fileName))
}

// OriginPath returns the absolute path of a stored image, or "" for an
// invalid file name.
func (s *ImageStore) OriginPath(fileName string) string {
	if !validImageName(fileName) {
		return ""
	}
	return filepath.Join(s.rootDir(), "origin", shardName(fileName), fileName)
}

// ThumbPath returns the absolute path of a stored image's list thumbnail,
// or "" for an invalid file name.
func (s *ImageStore) ThumbPath(fileName string) string {
	if !validImageName(fileName) {
		return ""
	}
	return filepath.Join(s.rootDir(), "thumbnails", shardName(fileName), fileName)
}

// Remove deletes an image's original and thumbnail, ignoring missing
// files and invalid names.
func (s *ImageStore) Remove(fileName string) error {
	if !validImageName(fileName) {
		return nil
	}
	root := s.rootDir()
	shard := shardName(fileName)
	for _, dir := range []string{"origin", "thumbnails"} {
		if err := os.Remove(filepath.Join(root, dir, shard, fileName)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove image: %w", err)
		}
	}
	return nil
}

// FileSize returns the combined size of an image's original and thumbnail
// files. Missing files count as zero.
func (s *ImageStore) FileSize(fileName string) (int64, error) {
	if !validImageName(fileName) {
		return 0, fmt.Errorf("invalid image name %q", fileName)
	}
	root := s.rootDir()
	shard := shardName(fileName)
	var total int64
	for _, dir := range []string{"origin", "thumbnails"} {
		info, err := os.Stat(filepath.Join(root, dir, shard, fileName))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, fmt.Errorf("read image size: %w", err)
		}
		total += info.Size()
	}
	return total, nil
}

// Usage returns the total size of the clipboard image files, originals and
// thumbnails, under the store.
func (s *ImageStore) Usage(ctx context.Context) (int64, error) {
	root := s.rootDir()
	var total int64
	for _, dir := range []string{"origin", "thumbnails"} {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		dirRoot := filepath.Join(root, dir)
		shards, err := os.ReadDir(dirRoot)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, fmt.Errorf("list images: %w", err)
		}
		for _, shard := range shards {
			if !shard.IsDir() {
				continue
			}
			entries, err := os.ReadDir(filepath.Join(dirRoot, shard.Name()))
			if err != nil {
				return 0, fmt.Errorf("list image shard: %w", err)
			}
			for _, entry := range entries {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
				if entry.IsDir() {
					continue
				}
				info, err := entry.Info()
				if err != nil {
					return 0, fmt.Errorf("read image info: %w", err)
				}
				total += info.Size()
			}
		}
	}
	return total, nil
}

// RemoveUnreferenced deletes originals and thumbnails whose file names
// no history row references. It returns the removed file count and
// bytes removed before ctx was canceled.
func (s *ImageStore) RemoveUnreferenced(ctx context.Context, referenced map[string]struct{}) (int, int64, error) {
	return s.removeUnreferenced(ctx, referenced, time.Time{})
}

// RemoveUnreferencedBefore is RemoveUnreferenced for files whose modification
// time is before cutoff. Newer files are left in place because they may have
// been written for a history row that is not committed yet.
func (s *ImageStore) RemoveUnreferencedBefore(ctx context.Context, referenced map[string]struct{}, cutoff time.Time) (int, int64, error) {
	return s.removeUnreferenced(ctx, referenced, cutoff)
}

func (s *ImageStore) removeUnreferenced(ctx context.Context, referenced map[string]struct{}, cutoff time.Time) (int, int64, error) {
	root := s.rootDir()
	var (
		files int
		bytes int64
	)
	for _, dir := range []string{"origin", "thumbnails"} {
		if err := ctx.Err(); err != nil {
			return files, bytes, err
		}
		dirRoot := filepath.Join(root, dir)
		entries, err := os.ReadDir(dirRoot)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return files, bytes, fmt.Errorf("list images: %w", err)
		}
		for _, shard := range entries {
			if !shard.IsDir() {
				continue
			}
			if err := ctx.Err(); err != nil {
				return files, bytes, err
			}
			shardPath := filepath.Join(dirRoot, shard.Name())
			names, err := os.ReadDir(shardPath)
			if err != nil {
				return files, bytes, fmt.Errorf("list image shard: %w", err)
			}
			empty := true
			for _, entry := range names {
				if err := ctx.Err(); err != nil {
					return files, bytes, err
				}
				if _, keep := referenced[entry.Name()]; keep || entry.IsDir() {
					empty = false
					continue
				}
				info, err := entry.Info()
				if err != nil {
					return files, bytes, fmt.Errorf("read image info: %w", err)
				}
				if !cutoff.IsZero() && !info.ModTime().Before(cutoff) {
					empty = false
					continue
				}
				if err := os.Remove(filepath.Join(shardPath, entry.Name())); err != nil {
					return files, bytes, fmt.Errorf("remove unreferenced image: %w", err)
				}
				files++
				bytes += info.Size()
			}
			// The time-limited sweep cannot tell an empty shard being created
			// by a writer from a leftover, so only the full sweep prunes dirs.
			if empty && cutoff.IsZero() {
				// Remove only an empty directory. A concurrent writer may have
				// added a file since it was listed.
				_ = os.Remove(shardPath)
			}
		}
	}
	return files, bytes, nil
}

func shardName(fileName string) string {
	if len(fileName) > 2 {
		return fileName[:2]
	}
	return fileName
}

func (s *ImageStore) writeThumbnail(fileName string, data []byte, width, height int) error {
	path := s.ThumbPath(fileName)
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read thumbnail: %w", err)
	}
	thumb, err := thumbnailPNG(data, width, height)
	if err != nil {
		return err
	}
	if err := writeNewFile(path, thumb); err != nil {
		return fmt.Errorf("store thumbnail: %w", err)
	}
	return nil
}

func writeIfMissing(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeNewFile(path, data)
}

func writeNewFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicfile.WriteFileNew(path, data, 0o644)
}

func thumbnailPNG(data []byte, width, height int) ([]byte, error) {
	// Small images reuse the original bytes; checking the header first avoids
	// a full pixel decode just to learn their dimensions.
	if width > 0 && height > 0 && width <= ThumbnailMaxEdge && height <= ThumbnailMaxEdge {
		return data, nil
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image for thumbnail: %w", err)
	}
	bounds := source.Bounds()
	width, height = bounds.Dx(), bounds.Dy()
	if width <= ThumbnailMaxEdge && height <= ThumbnailMaxEdge {
		return data, nil
	}
	scale := float64(ThumbnailMaxEdge) / float64(max(width, height))
	thumbWidth := max(1, int(float64(width)*scale))
	thumbHeight := max(1, int(float64(height)*scale))
	target := image.NewRGBA(image.Rect(0, 0, thumbWidth, thumbHeight))
	draw.CatmullRom.Scale(target, target.Bounds(), source, bounds, draw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, target); err != nil {
		return nil, fmt.Errorf("encode thumbnail: %w", err)
	}
	return buf.Bytes(), nil
}

// PNGDimensions reads a PNG's width and height without decoding pixels.
func PNGDimensions(data []byte) (width, height int) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return config.Width, config.Height
}

func imageDigest(data []byte) string {
	digest := blake3.Sum256(data)
	return hex.EncodeToString(digest[:])
}
