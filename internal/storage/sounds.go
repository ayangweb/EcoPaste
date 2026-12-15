package storage

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/google/renameio/v2"
	"github.com/zeebo/blake3"
)

const (
	MaxSoundBytes  = 2 << 20
	SoundDirectory = "sounds"
)

var ErrSoundSize = errors.New("sound exceeds size limit")

// RestoredFileMode keeps personal audio private across backup restores and data moves.
func RestoredFileMode(path string) os.FileMode {
	if filepath.Base(filepath.Dir(path)) == SoundDirectory {
		return 0o600
	}
	return 0o644
}

// ReadSoundFile reads the candidate once so validation and storage use the same bytes.
func ReadSoundFile(ctx context.Context, path string) ([]byte, error) {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if !slices.Contains(presentation.SoundFileExtensions(), extension) {
		return nil, errors.New("unsupported sound extension")
	}
	return readSoundBytes(ctx, filepath.Dir(path), filepath.Base(path))
}

func readSoundBytes(ctx context.Context, directory, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, fmt.Errorf("open sound directory: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, fmt.Errorf("inspect sound file: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("expected a nonempty regular sound file")
	}
	if info.Size() > MaxSoundBytes {
		return nil, ErrSoundSize
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open sound file: %w", err)
	}
	defer file.Close()
	// A file may grow between the size check and the read.
	data, err := io.ReadAll(io.LimitReader(file, MaxSoundBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read sound file: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > MaxSoundBytes {
		return nil, ErrSoundSize
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("sound file size changed during read")
	}
	return data, nil
}

func soundDigest(data []byte) string {
	digest := blake3.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// ReadSound verifies stored bytes before passing them to the decoder.
func ReadSound(ctx context.Context, resources, hash string) ([]byte, error) {
	if !settings.ValidSoundHash(hash) {
		return nil, errors.New("invalid sound hash")
	}
	data, err := readSoundBytes(ctx, resources, filepath.Join(SoundDirectory, hash))
	if err != nil {
		return nil, err
	}
	if soundDigest(data) != hash {
		return nil, errors.New("sound hash mismatch")
	}
	return data, nil
}

// SaveSound atomically replaces even an existing copy to repair damaged imports.
func SaveSound(ctx context.Context, resources string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("empty sound")
	}
	if len(data) > MaxSoundBytes {
		return "", ErrSoundSize
	}
	if err := os.MkdirAll(filepath.Join(resources, SoundDirectory), 0o700); err != nil {
		return "", fmt.Errorf("create sounds directory: %w", err)
	}
	root, err := os.OpenRoot(resources)
	if err != nil {
		return "", fmt.Errorf("open resources: %w", err)
	}
	defer root.Close()
	hash := soundDigest(data)
	file, err := renameio.NewPendingFile(filepath.Join(SoundDirectory, hash), renameio.WithRoot(root), renameio.WithPermissions(0o600))
	if err != nil {
		return "", fmt.Errorf("create temporary sound: %w", err)
	}
	defer file.Cleanup()
	if _, err := file.Write(data); err != nil {
		return "", fmt.Errorf("write sound: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := file.CloseAtomicallyReplace(); err != nil {
		return "", fmt.Errorf("store sound: %w", err)
	}
	return hash, nil
}

// RemoveSound is idempotent when a file has already gone missing.
func RemoveSound(ctx context.Context, resources, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !settings.ValidSoundHash(hash) {
		return errors.New("invalid sound hash")
	}
	root, err := os.OpenRoot(resources)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open resources: %w", err)
	}
	defer root.Close()
	if err := root.Remove(filepath.Join(SoundDirectory, hash)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove sound: %w", err)
	}
	return nil
}
