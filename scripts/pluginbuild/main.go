// Command pluginbuild builds, packages and tests the bundled plugins for the host platform.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	pluginRootDir     = "plugins"
	packagesOutputDir = "build/plugins/packages"
	stageRootDir      = "build/plugins/.stage"
)

var errNoEntry = errors.New("plugin has no entry for platform")

type manifest struct {
	ID      string          `json:"id"`
	Version string          `json:"version"`
	Entry   json.RawMessage `json:"entry"`
}

type pluginInfo struct {
	ID       string
	Dir      string
	Manifest manifest
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "pluginbuild: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: pluginbuild <build|test|build-target|package> [args...]")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	switch args[0] {
	case "build":
		goos, goarch, err := hostPlatform(ctx)
		if err != nil {
			return err
		}
		return runBuildAll(ctx, root, goos, goarch, stdout)
	case "test":
		goos, goarch, err := hostPlatform(ctx)
		if err != nil {
			return err
		}
		return runTests(ctx, root, goos, goarch, stdout)
	case "build-target":
		if len(args) != 6 {
			return errors.New("usage: pluginbuild build-target <plugin-id> <goos> <goarch> <cgo:0|1> <outdir>")
		}
		return runBuildTarget(ctx, root, args[1], args[2], args[3], args[4], args[5], stdout)
	case "package":
		if len(args) < 5 || len(args) > 6 {
			return errors.New("usage: pluginbuild package <plugin-id> <version> <stage-dir> <dist-dir> [goos/goarch]")
		}
		platform := ""
		if len(args) == 6 {
			platform = args[5]
		} else {
			goos, goarch, err := hostPlatform(ctx)
			if err != nil {
				return err
			}
			platform = goos + "/" + goarch
		}
		return runPackage(root, args[1], args[2], args[3], args[4], platform, stdout)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func hostPlatform(ctx context.Context) (string, string, error) {
	goos, err := goEnv(ctx, "GOOS")
	if err != nil {
		return "", "", err
	}
	goarch, err := goEnv(ctx, "GOARCH")
	if err != nil {
		return "", "", err
	}
	return goos, goarch, nil
}

func goEnv(ctx context.Context, key string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", key)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", key, err)
	}
	value := strings.TrimSpace(string(output))
	if value == "" {
		return "", fmt.Errorf("go env %s returned an empty value", key)
	}
	return value, nil
}

func loadPlugins(root string) ([]pluginInfo, error) {
	paths, err := filepath.Glob(filepath.Join(root, pluginRootDir, "*", "plugin.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	plugins := make([]pluginInfo, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var m manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		dir := filepath.Dir(path)
		id := filepath.Base(dir)
		if m.ID != "" && m.ID != id {
			return nil, fmt.Errorf("manifest %s id %q does not match directory %q", path, m.ID, id)
		}
		m.ID = id
		plugins = append(plugins, pluginInfo{ID: id, Dir: dir, Manifest: m})
	}
	return plugins, nil
}

func parseManifest(data []byte) (manifest, error) {
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return manifest{}, err
	}
	if m.ID == "" || m.Version == "" {
		return manifest{}, errors.New("manifest is missing id or version")
	}
	return m, nil
}

func resolveEntry(raw json.RawMessage, platform string) (string, error) {
	if len(raw) == 0 {
		return "", errNoEntry
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if single == "" {
			return "", errNoEntry
		}
		if err := validateEntryPath(single); err != nil {
			return "", err
		}
		return single, nil
	}
	var entries map[string]string
	if err := json.Unmarshal(raw, &entries); err != nil {
		return "", fmt.Errorf("manifest entry must be a path or a platform map: %w", err)
	}
	goos := strings.SplitN(platform, "/", 2)[0]
	for _, key := range []string{platform, goos, "default"} {
		if rel := entries[key]; rel != "" {
			if err := validateEntryPath(rel); err != nil {
				return "", err
			}
			return rel, nil
		}
	}
	return "", errNoEntry
}

func validateEntryPath(rel string) error {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return fmt.Errorf("unsafe plugin entry %q", rel)
	}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return fmt.Errorf("unsafe plugin entry %q", rel)
		}
	}
	return nil
}

func buildEnv(goos, goarch, cgo string, openssl bool) []string {
	env := os.Environ()
	overrides := map[string]string{
		"CGO_ENABLED": cgo,
		"GOOS":        goos,
		"GOARCH":      goarch,
	}
	if openssl {
		if prefix := opensslPrefix(); prefix != "" && os.Getenv("PKG_CONFIG_PATH") == "" {
			overrides["PKG_CONFIG_PATH"] = filepath.Join(prefix, "lib", "pkgconfig")
		}
	}
	filtered := make([]string, 0, len(env)+len(overrides))
	for _, item := range env {
		key, _, _ := strings.Cut(item, "=")
		if _, overridden := overrides[strings.ToUpper(key)]; overridden {
			continue
		}
		filtered = append(filtered, item)
	}
	for key, value := range overrides {
		filtered = append(filtered, key+"="+value)
	}
	return filtered
}

func opensslPrefix() string {
	for _, name := range []string{"openssl@4", "openssl"} {
		output, err := exec.Command("brew", "--prefix", name).Output()
		if err != nil {
			continue
		}
		prefix := strings.TrimSpace(string(output))
		if prefix != "" {
			return prefix
		}
	}
	return ""
}

func buildPlugin(ctx context.Context, plugin pluginInfo, goos, goarch, cgo, outDir string, stdout io.Writer) (string, error) {
	rel, err := resolveEntry(plugin.Manifest.Entry, goos+"/"+goarch)
	if err != nil {
		return "", err
	}
	target, err := filepath.Abs(filepath.Join(outDir, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", target, ".")
	cmd.Dir = plugin.Dir
	cmd.Env = buildEnv(goos, goarch, cgo, goos == "darwin" && plugin.ID == "wechat-ime")
	cmd.Stdout = stdout
	cmd.Stderr = stdout
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("build %s for %s/%s: %w", plugin.ID, goos, goarch, err)
	}
	if goos != "windows" {
		_ = os.Chmod(target, 0o755)
	}
	fmt.Fprintf(stdout, "built %s for %s/%s -> %s\n", plugin.ID, goos, goarch, target)
	return rel, nil
}

func runBuildAll(ctx context.Context, root, goos, goarch string, stdout io.Writer) error {
	plugins, err := loadPlugins(root)
	if err != nil {
		return err
	}
	packagesDir := filepath.Join(root, packagesOutputDir)
	stageRoot := filepath.Join(root, stageRootDir)
	if err := os.RemoveAll(packagesDir); err != nil {
		return err
	}
	if err := os.RemoveAll(stageRoot); err != nil {
		return err
	}
	if err := os.MkdirAll(packagesDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(stageRoot, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(stageRoot)
	platform := goos + "/" + goarch
	cgo := "0"
	if goos == "darwin" {
		cgo = "1"
	}
	for _, plugin := range plugins {
		if _, err := resolveEntry(plugin.Manifest.Entry, platform); err != nil {
			if errors.Is(err, errNoEntry) {
				fmt.Fprintf(stdout, "skip %s: no entry for %s\n", plugin.ID, platform)
				continue
			}
			return fmt.Errorf("plugin %s: %w", plugin.ID, err)
		}
		stage := filepath.Join(stageRoot, plugin.ID)
		if err := os.MkdirAll(stage, 0o755); err != nil {
			return err
		}
		if _, err := buildPlugin(ctx, plugin, goos, goarch, cgo, stage, stdout); err != nil {
			return err
		}
		if err := packagePlugin(root, plugin.ID, plugin.Manifest.Version, stage, packagesDir, platform, stdout); err != nil {
			return err
		}
	}
	return nil
}

func runTests(ctx context.Context, root, goos, goarch string, stdout io.Writer) error {
	plugins, err := loadPlugins(root)
	if err != nil {
		return err
	}
	platform := goos + "/" + goarch
	cgo := "0"
	if goos == "darwin" {
		cgo = "1"
	}
	for _, plugin := range plugins {
		if _, err := resolveEntry(plugin.Manifest.Entry, platform); err != nil {
			if errors.Is(err, errNoEntry) {
				fmt.Fprintf(stdout, "skip %s: no entry for %s\n", plugin.ID, platform)
				continue
			}
			return fmt.Errorf("plugin %s: %w", plugin.ID, err)
		}
		fmt.Fprintf(stdout, "==> test %s\n", filepath.ToSlash(filepath.Join(pluginRootDir, plugin.ID)))
		cmd := exec.CommandContext(ctx, "go", "test", "./...")
		cmd.Dir = plugin.Dir
		cmd.Env = buildEnv(goos, goarch, cgo, goos == "darwin" && plugin.ID == "wechat-ime")
		cmd.Stdout = stdout
		cmd.Stderr = stdout
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("test %s: %w", plugin.ID, err)
		}
	}
	return nil
}

func findPlugin(root, id string) (pluginInfo, error) {
	dir := filepath.Join(root, pluginRootDir, id)
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return pluginInfo{}, fmt.Errorf("unknown plugin id %q: %w", id, err)
	}
	m, err := parseManifest(data)
	if err != nil {
		return pluginInfo{}, fmt.Errorf("parse plugin %s manifest: %w", id, err)
	}
	if m.ID != id {
		return pluginInfo{}, fmt.Errorf("manifest id %q does not match %q", m.ID, id)
	}
	return pluginInfo{ID: id, Dir: dir, Manifest: m}, nil
}

func runBuildTarget(ctx context.Context, root, id, goos, goarch, cgo, outDir string, stdout io.Writer) error {
	if cgo != "0" && cgo != "1" {
		return fmt.Errorf("cgo must be 0 or 1, got %q", cgo)
	}
	plugin, err := findPlugin(root, id)
	if err != nil {
		return err
	}
	_, err = buildPlugin(ctx, plugin, goos, goarch, cgo, outDir, stdout)
	return err
}

func runPackage(root, id, version, stageDir, distDir, platform string, stdout io.Writer) error {
	return packagePlugin(root, id, version, stageDir, distDir, platform, stdout)
}

func packagePlugin(root, id, version, stageDir, distDir, platform string, stdout io.Writer) error {
	plugin, err := findPlugin(root, id)
	if err != nil {
		return err
	}
	if plugin.Manifest.Version != version {
		return fmt.Errorf("manifest version %q does not match package version %q", plugin.Manifest.Version, version)
	}
	rel, err := resolveEntry(plugin.Manifest.Entry, platform)
	if err != nil {
		return fmt.Errorf("plugin %s: platform %s: %w", id, platform, err)
	}
	manifestData, err := os.ReadFile(filepath.Join(plugin.Dir, "plugin.json"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stageDir, "plugin.json"), manifestData, 0o644); err != nil {
		return err
	}
	entryPath := filepath.Join(stageDir, filepath.FromSlash(rel))
	info, err := os.Stat(entryPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("missing built entry for %s: %s", platform, rel)
	}
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return err
	}
	archive := filepath.Join(distDir, fmt.Sprintf("plugin-%s-%s.zip", id, version))
	checksum := archive + ".sha256"
	if err := os.Remove(archive); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(checksum); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := zipDirectory(stageDir, archive); err != nil {
		return err
	}
	sum, err := fileSHA256(archive)
	if err != nil {
		return err
	}
	if err := os.WriteFile(checksum, []byte(sum+"  "+filepath.Base(archive)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "packaged %s\n", archive)
	return nil
}

func zipDirectory(dir, archive string) error {
	out, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer out.Close()
	writer := zip.NewWriter(out)
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
			if strings.HasPrefix(part, ".") {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		if header.Name == "plugin.json" {
			header.SetMode(0o644)
		} else {
			header.SetMode(0o755)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(part, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
