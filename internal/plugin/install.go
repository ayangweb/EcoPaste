package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	DefaultPluginRepository = "ayangweb/EcoPaste"
	pluginTagPrefix         = "plugins/"
	maxPluginArchiveBytes   = 128 << 20
	maxPluginExtractBytes   = 256 << 20
	maxPluginArchiveFiles   = 2000
	maxChecksumBytes        = 4096
)

// InstallerOptions configures a GitHub-release backed plugin installer.
type InstallerOptions struct {
	Repository string
	RootDir    string
	GOOS       string
	GOARCH     string
	Client     *http.Client
	// APIBase overrides https://api.github.com for tests.
	APIBase string
}

// PluginRelease is one published plugin release with downloadable assets.
type PluginRelease struct {
	PluginID    string
	Version     string
	Tag         string
	DownloadURL string
	ChecksumURL string
	PublishedAt time.Time
}

// Installer downloads plugin archives from GitHub Releases in this
// repository and installs them into the user plugin directory.
type Installer struct {
	repository string
	rootDir    string
	goos       string
	goarch     string
	client     *http.Client
	apiBase    string
}

// NewInstaller validates options and creates an installer.
func NewInstaller(opts InstallerOptions) (*Installer, error) {
	if opts.Repository == "" {
		opts.Repository = DefaultPluginRepository
	}
	if strings.Count(opts.Repository, "/") != 1 {
		return nil, fmt.Errorf("invalid repository %q", opts.Repository)
	}
	if opts.RootDir == "" {
		return nil, errors.New("plugin install root is required")
	}
	if opts.GOOS == "" {
		opts.GOOS = "darwin"
	}
	if opts.GOARCH == "" {
		opts.GOARCH = "arm64"
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 2 * time.Minute}
	}
	if opts.APIBase == "" {
		opts.APIBase = "https://api.github.com"
	}
	root, err := filepath.Abs(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve plugin root: %w", err)
	}
	return &Installer{
		repository: opts.Repository,
		rootDir:    root,
		goos:       opts.GOOS,
		goarch:     opts.GOARCH,
		client:     opts.Client,
		apiBase:    strings.TrimRight(opts.APIBase, "/"),
	}, nil
}

// RootDir returns the absolute plugin installation directory.
func (i *Installer) RootDir() string { return i.rootDir }

// TagPrefix is the GitHub release tag prefix used by one plugin.
func TagPrefix(pluginID string) string { return pluginTagPrefix + pluginID + "/v" }

// AssetName is the deterministic release archive asset name.
func AssetName(pluginID, version string) string {
	return "plugin-" + pluginID + "-" + version + ".zip"
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// ListReleases returns published plugin releases sorted newest version first.
func (i *Installer) ListReleases(ctx context.Context, pluginID string) ([]PluginRelease, error) {
	if !pluginIDPattern.MatchString(pluginID) {
		return nil, fmt.Errorf("invalid plugin id %q", pluginID)
	}
	endpoint := i.apiBase + "/repos/" + i.repository + "/releases?per_page=100"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "EcoPaste-Plugin-Installer")
	response, err := i.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch plugin releases: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read plugin releases: %w", err)
	}
	if response.StatusCode/100 != 2 {
		return nil, fmt.Errorf("fetch plugin releases: GitHub returned %s", response.Status)
	}
	var raw []githubRelease
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode plugin releases: %w", err)
	}
	prefix := TagPrefix(pluginID)
	releases := make([]PluginRelease, 0, len(raw))
	for _, item := range raw {
		if item.Draft || item.Prerelease || !strings.HasPrefix(item.TagName, prefix) {
			continue
		}
		version := strings.TrimPrefix(item.TagName, prefix)
		if _, err := ParseVersion(version); err != nil {
			continue
		}
		archive := AssetName(pluginID, version)
		release := PluginRelease{PluginID: pluginID, Version: version, Tag: item.TagName}
		for _, asset := range item.Assets {
			switch asset.Name {
			case archive:
				release.DownloadURL = asset.BrowserDownloadURL
			case archive + ".sha256":
				release.ChecksumURL = asset.BrowserDownloadURL
			}
		}
		if release.DownloadURL == "" || release.ChecksumURL == "" {
			continue
		}
		if parsed, err := time.Parse(time.RFC3339, item.PublishedAt); err == nil {
			release.PublishedAt = parsed
		}
		releases = append(releases, release)
	}
	sort.SliceStable(releases, func(a, b int) bool {
		left, _ := ParseVersion(releases[a].Version)
		right, _ := ParseVersion(releases[b].Version)
		return Compare(left, right) > 0
	})
	return releases, nil
}

// LatestRelease returns the newest published release for a plugin.
func (i *Installer) LatestRelease(ctx context.Context, pluginID string) (PluginRelease, error) {
	releases, err := i.ListReleases(ctx, pluginID)
	if err != nil {
		return PluginRelease{}, err
	}
	if len(releases) == 0 {
		return PluginRelease{}, fmt.Errorf("no published releases found for plugin %s", pluginID)
	}
	return releases[0], nil
}

// Install downloads, verifies and extracts a release into the plugin root.
// The existing installation, if any, is replaced only after the new archive
// fully validates, with rollback on replacement failure.
func (i *Installer) Install(ctx context.Context, release PluginRelease) error {
	if !pluginIDPattern.MatchString(release.PluginID) {
		return fmt.Errorf("invalid plugin id %q", release.PluginID)
	}
	if _, err := ParseVersion(release.Version); err != nil {
		return fmt.Errorf("invalid plugin release version: %w", err)
	}
	if release.DownloadURL == "" || release.ChecksumURL == "" {
		return errors.New("plugin release is missing archive or checksum URL")
	}
	for _, raw := range []string{release.DownloadURL, release.ChecksumURL} {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return fmt.Errorf("invalid plugin release URL %q", raw)
		}
	}
	archive, err := i.download(ctx, release.DownloadURL, maxPluginArchiveBytes)
	if err != nil {
		return fmt.Errorf("download plugin archive: %w", err)
	}
	checksumBody, err := i.download(ctx, release.ChecksumURL, maxChecksumBytes)
	if err != nil {
		return fmt.Errorf("download plugin checksum: %w", err)
	}
	expected, err := parseChecksum(checksumBody)
	if err != nil {
		return err
	}
	actual := sha256.Sum256(archive)
	if subtle.ConstantTimeCompare(actual[:], expected) != 1 {
		return fmt.Errorf("plugin archive checksum mismatch: got %x", actual)
	}

	if err := os.MkdirAll(i.rootDir, 0o755); err != nil {
		return fmt.Errorf("create plugin root: %w", err)
	}
	staging, err := os.MkdirTemp(i.rootDir, ".staging-"+release.PluginID+"-")
	if err != nil {
		return fmt.Errorf("create plugin staging directory: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := extractPluginArchive(archive, staging); err != nil {
		return fmt.Errorf("extract plugin archive: %w", err)
	}
	manifestData, err := os.ReadFile(filepath.Join(staging, ManifestFileName))
	if err != nil {
		return fmt.Errorf("read plugin manifest: %w", err)
	}
	manifest, err := ParseManifest(manifestData)
	if err != nil {
		return fmt.Errorf("invalid plugin manifest: %w", err)
	}
	if manifest.ID != release.PluginID {
		return fmt.Errorf("plugin manifest id %q does not match release %q", manifest.ID, release.PluginID)
	}
	if manifest.Version != release.Version {
		return fmt.Errorf("plugin manifest version %q does not match release %q", manifest.Version, release.Version)
	}
	entryRel, ok := manifest.Entry.Resolve(i.goos, i.goarch)
	if !ok {
		return fmt.Errorf("plugin %s %s does not provide an executable for %s/%s", manifest.ID, manifest.Version, i.goos, i.goarch)
	}
	entryPath, err := safeJoin(staging, entryRel)
	if err != nil {
		return fmt.Errorf("plugin entry: %w", err)
	}
	info, err := os.Stat(entryPath)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("plugin entry %q is missing or not a regular file", entryRel)
	}
	if err := os.Chmod(entryPath, info.Mode().Perm()|0o755); err != nil && i.goos != "windows" {
		return fmt.Errorf("make plugin entry executable: %w", err)
	}

	target := filepath.Join(i.rootDir, release.PluginID)
	backup := ""
	if _, err := os.Stat(target); err == nil {
		backup = filepath.Join(i.rootDir, ".backup-"+release.PluginID+"-"+fmt.Sprint(time.Now().UnixNano()))
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("replace existing plugin: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect existing plugin: %w", err)
	}
	if err := os.Rename(staging, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("install plugin: %w", err)
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return nil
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

func (i *Installer) download(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "EcoPaste-Plugin-Installer")
	response, err := i.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return nil, fmt.Errorf("HTTP %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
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

func extractPluginArchive(data []byte, dir string) error {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	if len(reader.File) > maxPluginArchiveFiles {
		return fmt.Errorf("archive has too many files (%d)", len(reader.File))
	}
	var total int64
	for _, file := range reader.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		clean := path.Clean(name)
		if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || strings.HasPrefix(clean, "/") || strings.ContainsRune(name, 0) {
			return fmt.Errorf("unsafe archive path %q", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry %q is a symlink", file.Name)
		}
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
