package database

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/zeebo/blake3"
)

func TestHashMatchesBLAKE3Input(t *testing.T) {
	contents := []string{"", "hello", "中文🙂\n", "a\x00b", "\xff\xfe\x80"}
	for _, size := range []int{63, 64, 65, 1023, 1024, 1025, 32 * 1024, 1024 * 1024} {
		contents = append(contents, strings.Repeat("x", size))
	}
	for _, kind := range []Kind{KindText, KindImage, KindFiles, "", "custom:kind"} {
		for index, content := range contents {
			t.Run(fmt.Sprintf("%s/%d", kind, index), func(t *testing.T) {
				digest := blake3.Sum256([]byte(string(kind) + ":" + content))
				if got, want := Hash(kind, content), hex.EncodeToString(digest[:]); got != want {
					t.Fatalf("hash differs for kind %q, input length %d", kind, len(content))
				}
			})
		}
	}
}

func TestHashKeepsPublishedDigest(t *testing.T) {
	for _, test := range []struct {
		kind    Kind
		content string
		want    string
	}{
		{KindText, "hello", "1cf266ac7b67a41b751ab7ce514d749b9b6c3cb9c53ee525c846c0673b922061"},
		{KindText, "", "24f98922a012c23a1e946ffb6f21443861b8a2ec84d60fe0a14278ae0e137452"},
		{KindText, strings.Repeat("x", 64), "3a258d34e504b27d2bb1b0c34cac0a231be2392613f74da595ec855fcf8ebb4c"},
		{KindText, strings.Repeat("x", 65), "e551a1af5eef9c025f224a4788eadb669c14cc9d660d4059b0b534046ebeed09"},
		{KindFiles, "a\x00b", "ef0ad032a0a0c498d13b889fc087bfacd04ef584e9b69289a4fe194bb1e11495"},
		{KindImage, "\xff\xfe", "4143f47c7abb80a5e8a1e84c5e7975e40aadbfa09a579003b45cf9eca655f62a"},
		{KindText, strings.Repeat("x", 1024*1024), "4c4a0874eab82daadb57bcc02f620a50f53c04fc3ed15a1fd2dad785dd8dffa9"},
	} {
		if got := Hash(test.kind, test.content); got != test.want {
			t.Errorf("Hash(%q, %d bytes) = %s, want %s", test.kind, len(test.content), got, test.want)
		}
	}
}

func BenchmarkHash(b *testing.B) {
	for _, size := range []int{0, 32, 1024, 1024 * 1024} {
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			content := strings.Repeat("x", size)
			b.ReportAllocs()
			b.SetBytes(int64(size))
			for b.Loop() {
				_ = Hash(KindText, content)
			}
		})
	}
}
