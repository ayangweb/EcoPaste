//go:build darwin

package macos

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func BenchmarkFilePreviewList(b *testing.B) {
	for _, count := range []int{1, 64} {
		b.Run(fmt.Sprintf("%d_files", count), func(b *testing.B) {
			files := make([]presentation.HistoryFile, count)
			for index := range files {
				files[index] = presentation.HistoryFile{
					Name:   fmt.Sprintf("文件😀-%d.txt", index),
					Path:   fmt.Sprintf("/Users/demo/Documents/文件😀-%d.txt", index),
					Detail: "TXT · 24 B",
				}
			}
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				panel := NewPanel(nil).(*Panel)
				defer panel.Close()
				for b.Loop() {
					iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					panel.setFilePreviewContent(files, "")
					iteration.Send(sel("drain"))
				}
			})
		})
	}
}
