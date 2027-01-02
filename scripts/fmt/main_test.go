package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunChecksAllBatchesWithoutChangingFiles(t *testing.T) {
	dir := newGitRepo(t)
	writeFile(t, dir, ".gitignore", "ignored/\n")
	writeFile(t, dir, "ignored/invalid.go", "this is not Go")
	const bad = "package fixture\nfunc value(){println(42)}\n"
	var paths []string
	for i := 0; i < 560; i++ {
		path := fmt.Sprintf("nested path/%s%04d.go", strings.Repeat("x", 45), i)
		paths = append(paths, path)
		writeFile(t, dir, path, "package fixture\n")
	}
	last := paths[len(paths)-1]
	writeFile(t, dir, paths[0], bad)
	writeFile(t, dir, last, bad)
	git(t, dir, "add", "--", ".")
	untracked := "untracked space.go"
	writeFile(t, dir, untracked, bad)
	if len(strings.Join(paths, " ")) <= 32767 {
		t.Fatal("fixture does not exceed the old Windows command-line limit")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	if err := run(ctx, dir, &stdout, &stderr); err == nil {
		t.Fatal("unformatted files passed")
	}
	if stderr.Len() != 0 {
		t.Fatalf("formatter error: %s", &stderr)
	}
	for _, path := range []string{untracked, paths[0], last} {
		if !strings.Contains(stdout.String(), path+"\n") {
			t.Fatalf("missing unformatted path %q in %q", path, &stdout)
		}
		content, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(content) != bad {
			t.Fatalf("format check changed %q: %q, %v", path, content, err)
		}
	}
	if strings.Contains(stdout.String(), "ignored") {
		t.Fatalf("ignored file was checked: %s", &stdout)
	}
	formatted, err := format.Source([]byte(bad))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{untracked, paths[0], last} {
		writeFile(t, dir, path, string(formatted))
	}
	stdout.Reset()
	stderr.Reset()
	if err := run(ctx, dir, &stdout, &stderr); err != nil {
		t.Fatalf("formatted files failed: %v; %s", err, &stderr)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("formatted files produced output: %s; %s", &stdout, &stderr)
	}
	writeFile(t, dir, last, "this is not Go")
	if err := run(ctx, dir, &stdout, &stderr); err == nil {
		t.Fatal("gofmt failure in the last batch passed")
	}
	if !strings.Contains(stderr.String(), last) {
		t.Fatalf("gofmt diagnostic is missing: %s", &stderr)
	}
}

func TestRunEmptyRepo(t *testing.T) {
	dir := newGitRepo(t)
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), dir, &stdout, &stderr); err != nil {
		t.Fatalf("empty repository failed: %v; %s", err, &stderr)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("empty repository produced output: %s; %s", &stdout, &stderr)
	}
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	if err := run(ctx, t.TempDir(), &stdout, &stderr); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled check returned %v", err)
	}
}

func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func writeFile(t *testing.T, dir, path, content string) {
	t.Helper()
	fullPath := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
