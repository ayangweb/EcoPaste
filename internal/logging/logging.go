package logging

import (
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	crashFilePrefix = "ecopaste-crash-"
	maxQueueEntries = 512
)

// Level is the minimum severity written by the application's structured logger.
type Level string

const (
	LevelAll   Level = "all"
	LevelError Level = "error"
	LevelWarn  Level = "warn"
	LevelInfo  Level = "info"
	LevelDebug Level = "debug"
)

// Logger owns the application's bounded asynchronous log pipeline.
type Logger struct {
	level             *slog.LevelVar
	rotating          *rotatingWriter
	async             *asyncWriter
	previous          *slog.Logger
	previousOut       io.Writer
	previousLogFlags  int
	previousLogPrefix string
	crashOutput       bool
	crashPath         string
	closed            bool
	mu                sync.Mutex
}

var activeLogger struct {
	sync.Mutex
	active *Logger
}

// Open starts structured, redacted file logging in dir. The standard log

func Open(dir string) (*Logger, error) {
	activeLogger.Lock()
	if activeLogger.active != nil {
		activeLogger.Unlock()
		return nil, errors.New("application logger already open")
	}
	activeLogger.active = &Logger{}
	activeLogger.Unlock()

	logger, err := open(dir)
	if err != nil {
		activeLogger.Lock()
		activeLogger.active = nil
		activeLogger.Unlock()
		return nil, err
	}
	activeLogger.Lock()
	activeLogger.active = logger
	activeLogger.Unlock()
	return logger, nil
}

// Configure updates the active logger when settings change outside the
// preferences view, such as during a backup merge.
func Configure(level Level) error {
	activeLogger.Lock()
	logger := activeLogger.active
	activeLogger.Unlock()
	if logger == nil || logger.level == nil {
		return nil
	}
	return logger.SetLevel(level)
}

func open(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	rotating := &rotatingWriter{dir: dir}
	if err := rotating.configure(); err != nil {
		return nil, err
	}
	level := &slog.LevelVar{}
	level.Set(slog.LevelError)
	output := &redactingWriter{dst: bestEffortTee{writers: []io.Writer{os.Stderr, rotating}}}
	async := newAsyncWriter(maxQueueEntries, output)
	logger := &Logger{
		level:             level,
		rotating:          rotating,
		async:             async,
		previous:          slog.Default(),
		previousOut:       log.Writer(),
		previousLogFlags:  log.Flags(),
		previousLogPrefix: log.Prefix(),
	}
	logger.configureCrashOutput(dir)
	if err := rotating.cleanup(); err != nil {
		slog.Error("remove expired log files", "module", "logging", "error", err)
	}
	logger.rotating.startCleanup()
	handler := slog.NewJSONHandler(async, &slog.HandlerOptions{Level: level, AddSource: true})
	slog.SetDefault(slog.New(handler))
	log.SetOutput(standardLogWriter{logger: slog.Default()})
	log.SetFlags(log.Lshortfile)
	log.SetPrefix("")
	return logger, nil
}

// SetLevel changes the minimum severity immediately.
func (l *Logger) SetLevel(level Level) error {
	if l == nil {
		return errors.New("logger is not available")
	}
	value, err := parseLevel(level)
	if err != nil {
		return err
	}
	l.level.Set(value)
	return nil
}

func parseLevel(level Level) (slog.Level, error) {
	switch level {
	case LevelAll:
		return slog.Level(math.MinInt), nil
	case LevelError:
		return slog.LevelError, nil
	case LevelWarn:
		return slog.LevelWarn, nil
	case LevelInfo:
		return slog.LevelInfo, nil
	case LevelDebug:
		return slog.LevelDebug, nil
	default:
		return 0, fmt.Errorf("invalid log level %q", level)
	}
}

// Directory returns the active log directory.
func (l *Logger) Directory() string {
	if l == nil || l.rotating == nil {
		return ""
	}
	return l.rotating.dir
}

// Close flushes queued records and restores the process's previous loggers.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	l.mu.Unlock()

	if l.crashOutput {
		_ = setCrashOutput(nil)
	}
	if info, err := os.Stat(l.crashPath); err == nil && info.Size() == 0 {
		_ = os.Remove(l.crashPath)
	}
	if l.previous != nil {
		slog.SetDefault(l.previous)
	}
	log.SetOutput(l.previousOut)
	log.SetFlags(l.previousLogFlags)
	log.SetPrefix(l.previousLogPrefix)
	err := l.async.close()
	if closeErr := l.rotating.Close(); err == nil {
		err = closeErr
	}
	activeLogger.Lock()
	activeLogger.active = nil
	activeLogger.Unlock()
	return err
}

type standardLogWriter struct {
	logger *slog.Logger
}

func (w standardLogWriter) Write(data []byte) (int, error) {
	message := strings.TrimSpace(string(data))
	if message != "" {
		caller := ""
		if separator := strings.Index(message, ": "); separator >= 0 {
			caller = message[:separator]
			message = message[separator+2:]
		}
		w.logger.Error(message, "module", "standard", "caller", caller)
	}
	return len(data), nil
}

type bestEffortTee struct {
	writers []io.Writer
}

func (w bestEffortTee) Write(data []byte) (int, error) {
	for _, dst := range w.writers {
		_, _ = dst.Write(data)
	}
	return len(data), nil
}

func (l *Logger) configureCrashOutput(dir string) {
	path := filepath.Join(dir, crashFilePrefix+time.Now().Format("20060102T150405.000000000")+".log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_ = file.Chmod(0o600)
	if setCrashOutput(file) == nil {
		l.crashOutput = true
		l.crashPath = path
	}
	_ = file.Close()
}

func setCrashOutput(file *os.File) error {
	return debug.SetCrashOutput(file, debug.CrashOptions{})
}
