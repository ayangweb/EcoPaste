//go:build linux

package desktopapp

import (
	"bufio"
	"bytes"
	"image/png"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

const linuxIconDefaultEdge = 48

// linuxIconFile is the best PNG found for one icon name in the XDG icon
// directories.
type linuxIconFile struct {
	path string
	edge int
}

// linuxIconIndex indexes PNG files from the XDG icon directories once. Linux
// desktop entries name icons without an extension, while the history stores
// PNG bytes, so SVG-only icons are skipped rather than converted.
type linuxIconIndex struct {
	once    sync.Once
	roots   []string
	maxEdge int
	icons   map[string]linuxIconFile
}

func newLinuxIconIndex(roots []string, maxEdge int) *linuxIconIndex {
	return &linuxIconIndex{roots: roots, maxEdge: maxEdge}
}

func newLinuxIconResolver() *linuxIconResolver {
	return &linuxIconResolver{
		icons:    newLinuxIconIndex(linuxSystemIconRoots(), max(storage.AppIconMaxEdge, storage.FileIconMaxEdge)),
		desktops: newLinuxDesktopIndex(linuxSystemApplicationDirs()),
	}
}

func linuxSystemIconRoots() []string {
	roots := make([]string, 0, 8)
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".icons"))
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dataHome = filepath.Join(home, ".local", "share")
		}
	}
	if dataHome != "" {
		roots = append(roots, filepath.Join(dataHome, "icons"))
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(dataDirs) {
		if dir == "" {
			continue
		}
		roots = append(roots, filepath.Join(dir, "icons"), filepath.Join(dir, "pixmaps"))
	}
	return roots
}

func linuxSystemApplicationDirs() []string {
	dirs := make([]string, 0, 4)
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dataHome = filepath.Join(home, ".local", "share")
		}
	}
	if dataHome != "" {
		dirs = append(dirs, filepath.Join(dataHome, "applications"))
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(dataDirs) {
		if dir == "" {
			continue
		}
		dirs = append(dirs, filepath.Join(dir, "applications"))
	}
	return dirs
}

func (idx *linuxIconIndex) load() {
	if idx == nil {
		return
	}
	idx.once.Do(func() {
		idx.icons = make(map[string]linuxIconFile)
		seen := make(map[string]struct{}, len(idx.roots))
		for _, root := range idx.roots {
			root = filepath.Clean(root)
			if root == "" || root == "." {
				continue
			}
			if _, ok := seen[root]; ok {
				continue
			}
			seen[root] = struct{}{}
			if info, err := os.Stat(root); err != nil || !info.IsDir() {
				continue
			}
			_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return nil
				}
				if !strings.EqualFold(filepath.Ext(path), ".png") {
					return nil
				}
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					return nil
				}
				name := strings.ToLower(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
				if name == "" {
					return nil
				}
				candidate := linuxIconFile{path: path, edge: linuxIconEdge(rel)}
				if current, ok := idx.icons[name]; !ok || idx.better(candidate, current) {
					idx.icons[name] = candidate
				}
				return nil
			})
		}
	})
}

// better prefers a PNG that fits maxEdge, taking the largest such image; when
// only oversized images exist it takes the smallest one to decode least.
func (idx *linuxIconIndex) better(candidate, current linuxIconFile) bool {
	candidateFits := candidate.edge <= idx.maxEdge
	currentFits := current.edge <= idx.maxEdge
	if candidateFits != currentFits {
		return candidateFits
	}
	if candidate.edge != current.edge {
		if candidateFits {
			return candidate.edge > current.edge
		}
		return candidate.edge < current.edge
	}
	return candidate.path < current.path
}

func (idx *linuxIconIndex) png(names ...string) []byte {
	if idx == nil {
		return nil
	}
	idx.load()
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || filepath.IsAbs(name) {
			continue
		}
		key := strings.ToLower(strings.TrimSuffix(filepath.Base(name), ".png"))
		icon, ok := idx.icons[key]
		if !ok {
			continue
		}
		data, err := os.ReadFile(icon.path)
		if err != nil || !linuxPNGValid(data) {
			continue
		}
		return data
	}
	return nil
}

func linuxIconEdge(rel string) int {
	edge := 0
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		value := part
		scale := 1
		for _, suffix := range []struct {
			name  string
			scale int
		}{{"@2", 2}, {"@3", 3}, {"@4", 4}} {
			if strings.HasSuffix(value, suffix.name) {
				value = strings.TrimSuffix(value, suffix.name)
				scale = suffix.scale
				break
			}
		}
		size := 0
		if widthText, heightText, ok := strings.Cut(value, "x"); ok {
			width, widthErr := strconv.Atoi(widthText)
			height, heightErr := strconv.Atoi(heightText)
			if widthErr == nil && heightErr == nil && width > 0 && height > 0 {
				size = min(width, height)
			}
		} else if value != "" {
			if number, err := strconv.Atoi(value); err == nil && number > 0 {
				size = number
			}
		}
		if size > 0 {
			edge = max(edge, size*scale)
		}
	}
	if edge == 0 {
		return linuxIconDefaultEdge
	}
	return edge
}

func linuxPNGValid(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	_, err := png.DecodeConfig(bytes.NewReader(data))
	return err == nil
}

func linuxReadIconFile(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil || !linuxPNGValid(data) {
		return nil
	}
	return data
}

type linuxDesktopEntry struct {
	id             string
	name           string
	icon           string
	startupWMClass string
	execBase       string
	tryExecBase    string
}

// linuxDesktopIndex indexes .desktop files from the XDG application
// directories, preferring user files over system ones with the same id.
type linuxDesktopIndex struct {
	once    sync.Once
	dirs    []string
	entries []linuxDesktopEntry
	byID    map[string]int
}

func newLinuxDesktopIndex(dirs []string) *linuxDesktopIndex {
	return &linuxDesktopIndex{dirs: dirs}
}

func (idx *linuxDesktopIndex) load() {
	if idx == nil {
		return
	}
	idx.once.Do(func() {
		if idx.byID == nil {
			idx.byID = make(map[string]int)
		}
		seen := make(map[string]struct{})
		for _, dir := range idx.dirs {
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, file := range files {
				if file.IsDir() || !strings.HasSuffix(file.Name(), ".desktop") {
					continue
				}
				id := strings.ToLower(strings.TrimSuffix(file.Name(), ".desktop"))
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				entry, ok := parseLinuxDesktopEntry(filepath.Join(dir, file.Name()), id)
				if !ok {
					continue
				}
				idx.byID[id] = len(idx.entries)
				idx.entries = append(idx.entries, entry)
			}
		}
	})
}

func parseLinuxDesktopEntry(path, id string) (linuxDesktopEntry, bool) {
	file, err := os.Open(path)
	if err != nil {
		return linuxDesktopEntry{}, false
	}
	defer file.Close()
	entry := linuxDesktopEntry{id: id}
	section := ""
	kind := ""
	hidden := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		if section != "Desktop Entry" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "Type":
			kind = value
		case "Hidden":
			hidden = strings.EqualFold(value, "true")
		case "Name":
			entry.name = value
		case "Icon":
			entry.icon = value
		case "StartupWMClass":
			entry.startupWMClass = strings.ToLower(value)
		case "Exec":
			entry.execBase = linuxExecBase(value)
		case "TryExec":
			entry.tryExecBase = strings.ToLower(filepath.Base(strings.Trim(value, `"'`)))
		}
	}
	if scanner.Err() != nil || hidden {
		return linuxDesktopEntry{}, false
	}
	if kind != "" && kind != "Application" {
		return linuxDesktopEntry{}, false
	}
	return entry, true
}

func linuxExecBase(command string) string {
	for _, field := range strings.Fields(command) {
		token := strings.Trim(field, `"'`)
		if token == "" || token == "env" {
			continue
		}
		if strings.HasPrefix(token, "-") {
			continue
		}
		if strings.Contains(token, "=") && !strings.Contains(token, "/") {
			continue
		}
		return strings.ToLower(filepath.Base(token))
	}
	return ""
}

func (idx *linuxDesktopIndex) find(id, name string, pid int) (linuxDesktopEntry, bool) {
	if idx == nil {
		return linuxDesktopEntry{}, false
	}
	idx.load()
	candidates := make([]string, 0, 4)
	add := func(value string) {
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "" {
			candidates = append(candidates, value)
		}
	}
	add(id)
	add(name)
	if pid > 0 {
		if target, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe")); err == nil {
			exe := strings.ToLower(filepath.Base(target))
			add(exe)
		}
	}
	if len(candidates) == 0 {
		return linuxDesktopEntry{}, false
	}
	for _, candidate := range candidates[:min(2, len(candidates))] {
		if index, ok := idx.byID[candidate]; ok {
			return idx.entries[index], true
		}
	}
	best, bestScore := -1, 0
	for index, entry := range idx.entries {
		score := 0
		for _, candidate := range candidates {
			if entry.startupWMClass != "" && entry.startupWMClass == candidate {
				score = max(score, 80)
			}
			if entry.execBase != "" && entry.execBase == candidate {
				score = max(score, 60)
			}
			if entry.tryExecBase != "" && entry.tryExecBase == candidate {
				score = max(score, 50)
			}
		}
		if score > bestScore {
			best, bestScore = index, score
		}
	}
	if best >= 0 {
		return idx.entries[best], true
	}
	return linuxDesktopEntry{}, false
}

// linuxIconResolver maps a source application or a file to a PNG from the
// desktop's icon theme. It is safe for concurrent use after construction.
type linuxIconResolver struct {
	icons    *linuxIconIndex
	desktops *linuxDesktopIndex
}

func (r *linuxIconResolver) AppIcon(id, name string, pid int) []byte {
	if r == nil {
		return nil
	}
	entry, found := r.desktops.find(id, name, pid)
	if found && entry.icon != "" && filepath.IsAbs(entry.icon) {
		if data := linuxReadIconFile(entry.icon); len(data) > 0 {
			return data
		}
	}
	names := make([]string, 0, 6)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value != "" && !filepath.IsAbs(value) {
			names = append(names, value)
		}
	}
	if found {
		add(entry.icon)
		add(entry.startupWMClass)
		add(entry.execBase)
		add(entry.id)
	}
	add(id)
	add(name)
	add("application-x-executable")
	return r.icons.png(names...)
}

func (r *linuxIconResolver) FileIcon(path string, isDir bool) []byte {
	if r == nil {
		return nil
	}
	return r.icons.png(linuxFileIconNames(path, isDir)...)
}

func linuxFileIconNames(path string, isDir bool) []string {
	if isDir {
		return []string{"folder", "inode-directory"}
	}
	mimeType := linuxFileMimeType(path)
	names := make([]string, 0, 6)
	seen := make(map[string]struct{}, 6)
	add := func(name string) {
		if name == "" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	if mimeType != "" {
		add(strings.ReplaceAll(mimeType, "/", "-"))
		switch {
		case mimeType == "text/plain":
			add("text-plain")
			add("text-x-generic")
		case mimeType == "text/html":
			add("text-html")
			add("text-x-generic")
		case strings.HasPrefix(mimeType, "text/"):
			add("text-x-generic")
		case strings.HasPrefix(mimeType, "image/"):
			add("image-x-generic")
		case strings.HasPrefix(mimeType, "audio/"):
			add("audio-x-generic")
		case strings.HasPrefix(mimeType, "video/"):
			add("video-x-generic")
		case strings.HasPrefix(mimeType, "font/"):
			add("font-x-generic")
		case mimeType == "application/pdf":
			add("application-pdf")
			add("x-office-document")
		case strings.Contains(mimeType, "spreadsheet") || mimeType == "application/vnd.ms-excel":
			add("x-office-spreadsheet")
		case strings.Contains(mimeType, "presentation") || mimeType == "application/vnd.ms-powerpoint":
			add("x-office-presentation")
		case strings.Contains(mimeType, "wordprocessing") || mimeType == "application/msword":
			add("x-office-document")
		case strings.Contains(mimeType, "zip") || strings.Contains(mimeType, "tar") || strings.Contains(mimeType, "gzip") || strings.Contains(mimeType, "compressed"):
			add("package-x-generic")
		case strings.HasPrefix(mimeType, "application/"):
			add("application-x-executable")
		}
	}
	add("application-x-generic")
	add("text-x-generic")
	return names
}

var linuxCommonMimeTypes = map[string]string{
	".txt": "text/plain", ".md": "text/markdown", ".markdown": "text/markdown", ".log": "text/plain",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript", ".json": "application/json",
	".xml": "application/xml", ".csv": "text/csv", ".go": "text/x-go", ".py": "text/x-python", ".sh": "application/x-shellscript",
	".rs": "text/x-rust", ".ts": "text/typescript", ".tsx": "text/typescript", ".pdf": "application/pdf",
	".zip": "application/zip", ".tar": "application/x-tar", ".gz": "application/gzip", ".tgz": "application/gzip",
	".7z": "application/x-7z-compressed", ".rar": "application/vnd.rar",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".svg": "image/svg+xml", ".bmp": "image/bmp",
	".mp3": "audio/mpeg", ".wav": "audio/x-wav", ".flac": "audio/flac", ".ogg": "audio/ogg",
	".mp4": "video/mp4", ".mkv": "video/x-matroska", ".webm": "video/webm", ".mov": "video/quicktime",
	".doc": "application/msword", ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls": "application/vnd.ms-excel", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt": "application/vnd.ms-powerpoint", ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".ttf": "font/ttf", ".otf": "font/otf", ".woff": "font/woff", ".woff2": "font/woff2",
	".desktop": "application/x-desktop", ".ecopastebak": "application/x-com.ayangweb.eco-paste.backup",
}

func linuxFileMimeType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if mimeType, ok := linuxCommonMimeTypes[ext]; ok {
		return mimeType
	}
	if ext == "" {
		return ""
	}
	mimeType := mime.TypeByExtension(ext)
	if separator := strings.IndexByte(mimeType, ';'); separator >= 0 {
		mimeType = mimeType[:separator]
	}
	return strings.TrimSpace(mimeType)
}
