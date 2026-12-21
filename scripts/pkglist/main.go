// Command pkglist prints the import paths of packages that can build on the host platform.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const buildExcludedPrefix = "build constraints exclude all Go files"

type packageError struct {
	Err string `json:"Err"`
}

type packageInfo struct {
	ImportPath string          `json:"ImportPath"`
	Error      *packageError   `json:"Error"`
	DepsErrors []*packageError `json:"DepsErrors"`
}

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "pkglist: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, stdout io.Writer) error {
	cmd := exec.CommandContext(ctx, "go", "list", "-e", "-json", "./...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	paths, err := buildablePackages(bytes.NewReader(output))
	if err != nil {
		return err
	}
	for _, path := range paths {
		if _, err := fmt.Fprintln(stdout, path); err != nil {
			return err
		}
	}
	return nil
}

func buildablePackages(input io.Reader) ([]string, error) {
	decoder := json.NewDecoder(input)
	var paths []string
	for {
		var pkg packageInfo
		if err := decoder.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				return paths, nil
			}
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		if skipPackage(pkg) {
			continue
		}
		paths = append(paths, pkg.ImportPath)
	}
}

func skipPackage(pkg packageInfo) bool {
	all := pkg.DepsErrors
	if pkg.Error != nil {
		all = append([]*packageError{pkg.Error}, all...)
	}
	if len(all) == 0 {
		return false
	}
	for _, err := range all {
		if err == nil || !strings.HasPrefix(err.Err, buildExcludedPrefix) {
			return false
		}
	}
	return true
}
