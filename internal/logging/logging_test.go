package logging

import (
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestOpenWritesRedactedLogFile(t *testing.T) {
	dir := t.TempDir()
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.Printf("request token=%s", "sk-"+strings.Repeat("a", 32))
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, logFileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, strings.Repeat("a", 32)) {
		t.Errorf("token was written to the log: %q", text)
	}
	if !strings.Contains(text, "token=***") {
		t.Errorf("log line = %q", text)
	}
	if !strings.Contains(text, `"caller":"logging_test.go:`) {
		t.Errorf("standard logger caller was not recorded: %q", text)
	}
}

func TestRotatingWriterStartsNewFileAtSizeLimit(t *testing.T) {
	dir := t.TempDir()
	writer := &rotatingWriter{dir: dir}
	if err := writer.configure(); err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	for _, size := range []int{4 << 20, 2 << 20} {
		if n, err := writer.Write(make([]byte, size)); err != nil || n != size {
			t.Fatalf("write %d bytes returned %d, %v", size, n, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	waitForRotationCompression(t, dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	foundRotation := false
	for _, entry := range entries {
		if isRotatedLog(entry.Name()) {
			foundRotation = true
			break
		}
	}
	if !foundRotation {
		t.Fatal("no rotated log backup was created")
	}
	info, err := os.Stat(filepath.Join(dir, logFileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Size(); got != 2<<20 {
		t.Errorf("active log size = %d, want %d", got, 2<<20)
	}
}

// waitForRotationCompression waits for lumberjack's background compression to
// finish writing its archive so TempDir cleanup cannot race the writer.
func waitForRotationCompression(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		compressed, pending := false, false
		for _, entry := range entries {
			name := entry.Name()
			if !isRotatedLog(name) {
				continue
			}
			if strings.HasSuffix(name, ".log.gz") {
				compressed = true
			} else {
				pending = true
			}
		}
		if compressed && !pending {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("rotated log compression did not finish: compressed=%t pending=%t", compressed, pending)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLoggerWritesErrorsAndFiltersBelowThreshold(t *testing.T) {
	dir := t.TempDir()
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	slog.Info("filtered info")
	slog.Error("visible error", "component", "test.module")
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, logFileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "filtered info") {
		t.Errorf("below-threshold message was written: %q", text)
	}
	if !strings.Contains(text, `"time":`) || !strings.Contains(text, `"level":"ERROR"`) ||
		!strings.Contains(text, `"source":{`) || !strings.Contains(text, `"component":"test.module"`) {
		t.Errorf("structured record fields missing: %q", text)
	}
}

func TestOpenRestrictsLogDirectoryPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != 0o700 {
		t.Errorf("log directory permissions = %04o, want 0700", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	crashPath := ""
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), crashFilePrefix) && strings.HasSuffix(entry.Name(), ".log") {
			crashPath = filepath.Join(dir, entry.Name())
			break
		}
	}
	if crashPath == "" {
		t.Fatal("crash output file was not prepared")
	}
	crashInfo, err := os.Stat(crashPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := crashInfo.Mode().Perm(); runtime.GOOS != "windows" && got != 0o600 {
		t.Errorf("crash output permissions = %04o, want 0600", got)
	}
}

func TestRedact(t *testing.T) {
	secret := strings.Repeat("x", 24)
	cases := []struct {
		input string
		want  string
	}{
		{"password = " + secret, "password = ***"},
		{`{"authorization":"secret-value"}`, `{"authorization":"***"}`},
		{"ordinary message", "ordinary message"},
		{"client_secret: " + secret, "client_secret: ***"},
		{"-----BEGIN " + "PRIVATE KEY-----\nMIIB\n-----END " + "PRIVATE KEY-----", "[private key]"},
	}
	for _, tc := range cases {
		if got := Redact(tc.input); got != tc.want {
			t.Errorf("Redact(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
