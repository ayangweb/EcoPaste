package main

import (
	"context"
	"strings"
	"testing"
)

func TestOCRCommandPropagatesContextCancellation(t *testing.T) {
	imagePath, _ := writeTestImage(t)
	plugin := newOCRPlugin()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := plugin.command(ctx, "recognize", map[string]any{"imagePath": imagePath}); err == nil || !strings.Contains(err.Error(), "取消") {
		t.Fatalf("canceled command error = %v", err)
	}
}
