package plugin

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	maxPluginArchiveBytes = 128 << 20
	maxPluginExtractBytes = 256 << 20
	maxPluginArchiveFiles = 2000
	maxChecksumBytes      = 4096
	maxManifestBytes      = 1 << 20
)

// InstallerOptions configures a local plugin package installer.
type InstallerOptions struct {
	RootDir string
	GOOS    string
	GOARCH  string
}

// LocalPackage is a plugin archive built locally for development.
type LocalPackage struct {
	PluginID     string
	Version      string
	ArchivePath  string
	ChecksumPath string
	Manifest     Manifest
}

// Installer validates and extracts locally built plugin archives into the
// user plugin directory. It has no network dependencies so development and
// tests never require an online release pipeline.
type Installer struct {
	rootDir string
	goos    string
	goarch  string
}

// NewInstaller validates options and creates an installer.
func NewInstaller(opts InstallerOptions) (*Installer, error) {
	if opts.RootDir == "" {
		return nil, errors.New("plugin install root is required")
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	root, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve plugin root: %w", err)
	}
	return &Installer{rootDir: root, goos: opts.GOOS, goarch: opts.GOARCH}, nil
}

// RootDir returns the absolute plugin installation directory.
func (i *Installer) RootDir() string { return i.rootDir }

// PackageArchiveName is the deterministic local package archive file name.
func PackageArchiveName(pluginID, version string) string {
	return "plugin-" + pluginID + "-" + version + ".zip"
}

// ScanPackages discovers compatible local plugin packages in dir. Invalid or
// incompatible archives are skipped so one bad build cannot hide the rest.
func (i *Installer) ScanPackages(dir string) ([]LocalPackage, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read local plugin packages: %w", err)
	}
	byID := map[string]LocalPackage{}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(strings.ToLower(entry.Name()), ".zip") {
			continue
		}
		archivePath := filepath.Join(dir, entry.Name())
		manifest, err := readPackageManifest(archivePath, i.goos, i.goarch)
		if err != nil {
			continue
		}
		pkg := LocalPackage{
			PluginID:     manifest.ID,
			Version:      manifest.Version,
			ArchivePath:  archivePath,
			ChecksumPath: archivePath + ".sha256",
			Manifest:     manifest,
		}
		existing, ok := byID[pkg.PluginID]
		if !ok {
			byID[pkg.PluginID] = pkg
			continue
		}
		existingVersion, _ := ParseVersion(existing.Version)
		candidateVersion, _ := ParseVersion(pkg.Version)
		if Compare(candidateVersion, existingVersion) > 0 {
			byID[pkg.PluginID] = pkg
		}
	}
	packages := make([]LocalPackage, 0, len(byID))
	for _, pkg := range byID {
		packages = append(packages, pkg)
	}
	sort.Slice(packages, func(a, b int) bool { return packages[a].PluginID < packages[b].PluginID })
	return packages, nil
}

// InstallArchive verifies and extracts a local plugin archive into the user
// plugin root, replacing any previous installation only after full validation.
// Reinstalling the same version is supported for local development.
func (i *Installer) InstallArchive(ctx context.Context, archivePath string) (Manifest, error) {
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}
	archivePath, err := filepath.Abs(archivePath)
	if err != nil {
		return Manifest{}, fmt.Errorf("resolve plugin archive: %w", err)
	}
	actual, err := hashLimitedFile(archivePath, maxPluginArchiveBytes)
	if err != nil {
		return Manifest{}, fmt.Errorf("read plugin archive: %w", err)
	}
	checksumBody, err := readLimitedFile(archivePath+".sha256", maxChecksumBytes)
	if err != nil {
		return Manifest{}, fmt.Errorf("read plugin checksum: %w", err)
	}
	expected, err := parseChecksum(checksumBody)
	if err != nil {
		return Manifest{}, err
	}
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return Manifest{}, fmt.Errorf("plugin archive checksum mismatch: got %x", actual)
	}
	archiveFile, archiveReader, err := openPluginArchive(archivePath)
	if err != nil {
		return Manifest{}, fmt.Errorf("open plugin archive: %w", err)
	}
	defer archiveFile.Close()
	if err := os.MkdirAll(i.rootDir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("create plugin root: %w", err)
	}
	staging, err := os.MkdirTemp(i.rootDir, ".staging-")
	if err != nil {
		return Manifest{}, fmt.Errorf("create plugin staging directory: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := extractPluginArchive(archiveReader, staging); err != nil {
		return Manifest{}, fmt.Errorf("extract plugin archive: %w", err)
	}
	manifestData, err := os.ReadFile(filepath.Join(staging, ManifestFileName))
	if err != nil {
		return Manifest{}, fmt.Errorf("read plugin manifest: %w", err)
	}
	manifest, err := ParseManifest(manifestData)
	if err != nil {
		return Manifest{}, fmt.Errorf("invalid plugin manifest: %w", err)
	}
	entryRel, ok := manifest.Entry.Resolve(i.goos, i.goarch)
	if !ok {
		return Manifest{}, fmt.Errorf("plugin %s %s does not provide an executable for %s/%s", manifest.ID, manifest.Version, i.goos, i.goarch)
	}
	entryPath, err := safeJoin(staging, entryRel)
	if err != nil {
		return Manifest{}, fmt.Errorf("plugin entry: %w", err)
	}
	info, err := os.Stat(entryPath)
	if err != nil || !info.Mode().IsRegular() {
		return Manifest{}, fmt.Errorf("plugin entry %q is missing or not a regular file", entryRel)
	}
	if err := os.Chmod(entryPath, info.Mode().Perm()|0o755); err != nil && i.goos != "windows" {
		return Manifest{}, fmt.Errorf("make plugin entry executable: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}

	target := filepath.Join(i.rootDir, manifest.ID)
	backup := ""
	if _, err := os.Stat(target); err == nil {
		backup = filepath.Join(i.rootDir, ".backup-"+manifest.ID+"-"+fmt.Sprint(time.Now().UnixNano()))
		if err := os.Rename(target, backup); err != nil {
			return Manifest{}, fmt.Errorf("replace existing plugin: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, fmt.Errorf("inspect existing plugin: %w", err)
	}
	if err := os.Rename(staging, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return Manifest{}, fmt.Errorf("install plugin: %w", err)
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return *manifest, nil
}

// Uninstall removes the user-installed plugin directory for pluginID.
func (i *Installer) Uninstall(pluginID string) error {
	if !pluginIDPattern.MatchString(pluginID) {
		return fmt.Errorf("invalid plugin id %q", pluginID)
	}
	target := filepath.Join(i.rootDir, pluginID)
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("uninstall plugin %s: %w", pluginID, err)
	}
	return nil
}

func readPackageManifest(archivePath, goos, goarch string) (Manifest, error) {
	archiveFile, reader, err := openPluginArchive(archivePath)
	if err != nil {
		return Manifest{}, err
	}
	defer archiveFile.Close()
	var manifestData []byte
	foundEntry := false
	for _, file := range reader.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		if name == ManifestFileName {
			if file.UncompressedSize64 > maxManifestBytes {
				return Manifest{}, errors.New("plugin manifest is too large")
			}
			part, err := file.Open()
			if err != nil {
				return Manifest{}, err
			}
			manifestData, err = io.ReadAll(io.LimitReader(part, maxManifestBytes+1))
			part.Close()
			if err != nil {
				return Manifest{}, err
			}
			if len(manifestData) > maxManifestBytes {
				return Manifest{}, errors.New("plugin manifest is too large")
			}
		}
	}
	if manifestData == nil {
		return Manifest{}, fmt.Errorf("plugin package has no %s", ManifestFileName)
	}
	manifest, err := ParseManifest(manifestData)
	if err != nil {
		return Manifest{}, err
	}
	entry, ok := manifest.Entry.Resolve(goos, goarch)
	if !ok {
		return Manifest{}, fmt.Errorf("plugin %s has no entry for %s/%s", manifest.ID, goos, goarch)
	}
	for _, file := range reader.File {
		if strings.ReplaceAll(file.Name, "\\", "/") == entry {
			foundEntry = true
			break
		}
	}
	if !foundEntry {
		return Manifest{}, fmt.Errorf("plugin %s package is missing entry %s", manifest.ID, entry)
	}
	return *manifest, nil
}

func openPluginArchive(archivePath string) (*os.File, *zip.Reader, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, errors.New("plugin archive is not a regular file")
	}
	if info.Size() > maxPluginArchiveBytes {
		file.Close()
		return nil, nil, fmt.Errorf("plugin archive exceeds %d bytes", maxPluginArchiveBytes)
	}
	reader, err := zip.NewReader(file, info.Size())
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, reader, nil
}

func hashLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	hash := sha256.New()
	written, err := io.Copy(hash, io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if written > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return hash.Sum(nil), nil
}

func readLimitedFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, nil
}

func parseChecksum(body []byte) ([]byte, error) {
	fields := strings.Fields(string(body))
	if len(fields) == 0 {
		return nil, errors.New("plugin checksum file is empty")
	}
	decoded, err := hex.DecodeString(fields[0])
	if err != nil || len(decoded) != sha256.Size {
		return nil, errors.New("plugin checksum file is invalid")
	}
	return decoded, nil
}

func extractPluginArchive(reader *zip.Reader, dir string) error {
	if len(reader.File) > maxPluginArchiveFiles {
		return fmt.Errorf("archive has too many files (%d)", len(reader.File))
	}
	var total int64
	seen := make(map[string]struct{}, len(reader.File))
	for _, file := range reader.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		clean := path.Clean(name)
		if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || strings.HasPrefix(clean, "/") || strings.ContainsRune(name, 0) {
			return fmt.Errorf("unsafe archive path %q", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry %q is a symlink", file.Name)
		}
		if _, exists := seen[clean]; exists {
			return fmt.Errorf("archive contains duplicate path %q", clean)
		}
		seen[clean] = struct{}{}
		target, err := safeJoin(dir, clean)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !file.Mode().IsRegular() {
			return fmt.Errorf("archive entry %q is not a regular file", file.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		source, err := file.Open()
		if err != nil {
			return err
		}
		mode := file.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		destination, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			source.Close()
			return err
		}
		remaining := int64(maxPluginExtractBytes) - total
		written, copyErr := io.Copy(destination, io.LimitReader(source, remaining+1))
		closeErr := destination.Close()
		source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written > remaining {
			return errors.New("archive expands beyond size limit")
		}
		total += written
	}
	return nil
}

func safeJoin(base, rel string) (string, error) {
	joined := filepath.Join(base, filepath.FromSlash(rel))
	relative, err := filepath.Rel(base, joined)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes target directory", rel)
	}
	return joined, nil
}
