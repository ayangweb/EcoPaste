//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func BenchmarkFilePreviewText(b *testing.B) {
	for _, count := range []int{1, 64} {
		b.Run(fmt.Sprintf("%d_files", count), func(b *testing.B) {
			var text strings.Builder
			for index := range count {
				fmt.Fprintf(&text, "文件😀-%d.txt · TXT · 24 B\n/Users/demo/Documents/文件😀-%d.txt\n\n", index, index)
			}
			input := strings.TrimRight(text.String(), "\n")
			b.ReportAllocs()
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				view := objc.ID(class("NSTextView")).Send(sel("new"))
				defer view.Send(sel("release"))
				panel := &Panel{previewText: view}
				for b.Loop() {
					iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					panel.setFilePreviewText(input)
					iteration.Send(sel("drain"))
				}
			})
		})
	}
}
