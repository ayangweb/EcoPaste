// Command fmt checks the formatting of tracked and non-ignored Go files.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
)

// Leave room below the Windows command-line limit for the executable and flags.
const maxBatchArgBytes = 8 * 1024

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, ".", os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "fmt: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string, stdout, stderr io.Writer) error {
	files, err := gitFiles(ctx, dir, stderr)
	if err != nil {
		return err
	}
	var failures []error
	unformatted := false
	for start := 0; start < len(files); {
		end, size := start, 0
		for end < len(files) {
			// Doubling the UTF-8 byte length also covers UTF-16 and quoting.
			cost := 2*len(files[end]) + 3
			if cost > maxBatchArgBytes {
				return fmt.Errorf("path exceeds gofmt argument budget: %q", files[end])
			}
			if size+cost > maxBatchArgBytes {
				break
			}
			size += cost
			end++
		}
		args := append([]string{"-l", "--"}, files[start:end]...)
		cmd := exec.CommandContext(ctx, "gofmt", args...)
		cmd.Dir = dir
		cmd.Stderr = stderr
		var output bytes.Buffer
		cmd.Stdout = &output
		err := cmd.Run()
		if output.Len() != 0 {
			unformatted = true
			if _, err := io.Copy(stdout, &output); err != nil {
				return fmt.Errorf("write gofmt output: %w", err)
			}
		}
		if ctx.Err() != nil {
			return fmt.Errorf("gofmt: %w", ctx.Err())
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("gofmt: %w", err))
		}
		start = end
	}
	if unformatted {
		failures = append(failures, errors.New("Go files need formatting"))
	}
	return errors.Join(failures...)
}

func gitFiles(ctx context.Context, dir string, stderr io.Writer) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go")
	cmd.Dir = dir
	cmd.Stderr = stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	if len(output) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"), nil
}
