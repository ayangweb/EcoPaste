package desktopui

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	richPreviewSpanCacheEntries     = 8
	richPreviewSpanCacheSourceBytes = 1 << 20
)

// richPreviewSpanKey identifies one resolved rich preview rendering. The
// palette is part of the key because contrast fallback colors depend on the
// active light or dark appearance.
type richPreviewSpanKey struct {
	format string
	source string
	dark   bool
	ink    core.Color
	accent core.Color
}

type richPreviewSpanEntry struct {
	key   richPreviewSpanKey
	spans []core.Span
	text  string
}

// richPreviewSpanCache keeps the last few parsed clipboard representations so
// toggling the preview, moving its popover or switching appearance does not
// reparse the same HTML or RTF document or rebuild its plain body text. Entries
// are bounded by count and total source bytes so large copied documents are
// parsed without being retained.
type richPreviewSpanCache struct {
	mu          sync.Mutex
	entries     []richPreviewSpanEntry
	sourceBytes int
}

var richPreviewSpansCache richPreviewSpanCache

func (c *richPreviewSpanCache) get(key richPreviewSpanKey) ([]core.Span, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for index := range c.entries {
		if c.entries[index].key != key {
			continue
		}
		entry := c.entries[index]
		copy(c.entries[1:index+1], c.entries[:index])
		c.entries[0] = entry
		return entry.spans, entry.text, true
	}
	return nil, "", false
}

func (c *richPreviewSpanCache) put(key richPreviewSpanKey, spans []core.Span, text string) {
	size := len(key.source)
	if size == 0 || size > richPreviewSpanCacheSourceBytes/2 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for index := range c.entries {
		if c.entries[index].key != key {
			continue
		}
		c.sourceBytes += size - len(c.entries[index].key.source)
		c.entries[index].key = key
		c.entries[index].spans = spans
		c.entries[index].text = text
		entry := c.entries[index]
		copy(c.entries[1:index+1], c.entries[:index])
		c.entries[0] = entry
		return
	}
	for len(c.entries) > 0 && (len(c.entries) >= richPreviewSpanCacheEntries || c.sourceBytes+size > richPreviewSpanCacheSourceBytes) {
		last := len(c.entries) - 1
		c.sourceBytes -= len(c.entries[last].key.source)
		c.entries[last] = richPreviewSpanEntry{}
		c.entries = c.entries[:last]
	}
	c.entries = append(c.entries, richPreviewSpanEntry{})
	copy(c.entries[1:], c.entries[:len(c.entries)-1])
	c.entries[0] = richPreviewSpanEntry{key: key, spans: spans, text: text}
	c.sourceBytes += size
}
