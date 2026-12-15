package logging

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"
)

const (
	logFileName  = "ecopaste.log"
	maxSizeMB    = 5
	logRetention = 14 * 24 * time.Hour
)

type rotatingWriter struct {
	dir    string
	mu     sync.Mutex
	file   *lumberjack.Logger
	stop   chan struct{}
	done   chan struct{}
	closed bool
}

func (w *rotatingWriter) configure() error {
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	_ = os.Chmod(w.dir, 0o700)
	w.file = newRotator(w.dir)
	return nil
}

func (w *rotatingWriter) startCleanup() {
	w.mu.Lock()
	if w.closed || w.stop != nil {
		w.mu.Unlock()
		return
	}
	w.stop, w.done = make(chan struct{}), make(chan struct{})
	stop, done := w.stop, w.done
	w.mu.Unlock()
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := w.cleanup(); err != nil {
					slog.Error("remove expired log files", "module", "logging", "error", err)
				}
			case <-stop:
				return
			}
		}
	}()
}

func (w *rotatingWriter) cleanup() error {
	w.mu.Lock()
	dir := w.dir
	w.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read log directory: %w", err)
	}
	cutoff := time.Now().Add(-logRetention)
	var backups []os.FileInfo
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !isRotatedLog(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		backups = append(backups, info)
	}
	if len(backups) <= 20 {
		return nil
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].ModTime().After(backups[j].ModTime()) })
	var firstErr error
	for _, info := range backups[20:] {
		if err := os.Remove(filepath.Join(dir, info.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (w *rotatingWriter) rebase(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.dir == dir {
		return nil
	}
	old := w.file
	w.dir = dir
	w.file = newRotator(dir)
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func isRotatedLog(name string) bool {
	if !strings.HasPrefix(name, "ecopaste-") {
		return false
	}
	return strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".log.gz")
}

func (w *rotatingWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.file == nil {
		return len(data), nil
	}
	n, err := w.file.Write(data)
	if err != nil {
		return n, err
	}
	return n, nil
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	stop, done := w.stop, w.done
	if w.file == nil {
		w.mu.Unlock()
		return nil
	}
	file := w.file
	w.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	return file.Close()
}

func newRotator(dir string) *lumberjack.Logger {
	return &lumberjack.Logger{
		Filename:   filepath.Join(dir, logFileName),
		MaxSize:    maxSizeMB,
		MaxBackups: 20,
		MaxAge:     0,
		Compress:   true,
	}
}
