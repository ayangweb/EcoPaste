package backup

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

func TestEncryptPayloadMatchesAEAD(t *testing.T) {
	const password = "synthetic encryption password"
	for _, test := range []struct {
		name    string
		size    int
		reserve bool
	}{
		{name: "empty", reserve: true},
		{name: "small", size: 31, reserve: true},
		{name: "multiple-read-buffers", size: 32*1024 + 17, reserve: true},
		{name: "large", size: 2 * 1024 * 1024, reserve: true},
		{name: "short-capacity", size: 31},
		{name: "empty-short-capacity"},
	} {
		t.Run(test.name, func(t *testing.T) {
			capacity := test.size
			if test.reserve {
				capacity += chacha20poly1305.Overhead
			}
			buffer := make([]byte, capacity)
			payload := buffer[:test.size]
			for index := range payload {
				payload[index] = byte(index)
			}
			plaintext := bytes.Clone(payload)
			header, ciphertext, err := encryptPayload(context.Background(), payload, password)
			if err != nil {
				t.Fatal(err)
			}
			if len(header.Salt) != saltLength || len(header.Nonce) != nonceLength {
				t.Fatalf("salt/nonce lengths = %d/%d", len(header.Salt), len(header.Nonce))
			}
			key := argon2.IDKey([]byte(password), header.Salt, argonTimeCost, argonMemoryKiB, argonThreads, keyLength)
			aead, err := chacha20poly1305.NewX(key)
			if err != nil {
				t.Fatal(err)
			}
			if want := aead.Seal(nil, header.Nonce, plaintext, nil); !bytes.Equal(ciphertext, want) {
				t.Fatal("ciphertext differs from the separate-buffer AEAD result")
			}
			decoded, err := aead.Open(nil, header.Nonce, ciphertext, nil)
			if err != nil || !bytes.Equal(decoded, plaintext) {
				t.Fatalf("decrypted payload differs: %v", err)
			}
			if test.reserve && &ciphertext[0] != &buffer[0] {
				t.Fatal("encryption did not reuse the reserved payload buffer")
			}
			if !test.reserve && len(buffer) > 0 && &ciphertext[0] == &buffer[0] {
				t.Fatal("short-capacity payload unexpectedly reused its buffer")
			}
		})
	}
}

func TestEncryptPayloadUsesFreshSaltAndNonce(t *testing.T) {
	var previous *containerHeader
	for range 2 {
		header, _, err := encryptPayload(context.Background(), []byte("synthetic payload"), "synthetic password")
		if err != nil {
			t.Fatal(err)
		}
		if previous != nil {
			if bytes.Equal(header.Salt, previous.Salt) || bytes.Equal(header.Nonce, previous.Nonce) {
				t.Fatal("repeated encryption reused a salt or nonce")
			}
		}
		previous = header
	}
}

func TestEncryptPayloadCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	payload := []byte("synthetic payload")
	original := bytes.Clone(payload)
	header, ciphertext, err := encryptPayload(ctx, payload, "synthetic password")
	if !errors.Is(err, context.Canceled) || header != nil || ciphertext != nil {
		t.Fatalf("canceled encryption returned a result: %v", err)
	}
	if !bytes.Equal(payload, original) {
		t.Fatal("canceled encryption changed the payload")
	}
}

func TestReadPayloadForEncryption(t *testing.T) {
	for _, size := range []int{0, 31, 32*1024 + 17, 2 * 1024 * 1024} {
		path := filepath.Join(t.TempDir(), "payload.zip")
		want := make([]byte, size)
		for index := range want {
			want[index] = byte(index)
		}
		if err := os.WriteFile(path, want, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := readPayloadForEncryption(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("read %d-byte payload differs", size)
		}
		if cap(got)-len(got) < chacha20poly1305.Overhead {
			t.Fatalf("%d-byte payload has no capacity for the authentication tag", size)
		}
	}
}

func TestReadPayloadForEncryptionErrors(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, test := range []struct {
		name string
		ctx  context.Context
		path string
		want error
	}{
		{name: "missing", ctx: context.Background(), path: filepath.Join(root, "missing"), want: os.ErrNotExist},
		{name: "directory", ctx: context.Background(), path: root},
		{name: "canceled", ctx: ctx, path: filepath.Join(root, "missing"), want: context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			if data, err := readPayloadForEncryption(test.ctx, test.path); err == nil || data != nil ||
				(test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("read returned %d bytes and error %v", len(data), err)
			}
			var output bytes.Buffer
			if err := writeEncrypted(test.ctx, &output, test.path, "synthetic password"); err == nil ||
				(test.want != nil && !errors.Is(err, test.want)) {
				t.Fatalf("write error = %v", err)
			}
			if output.Len() != 0 {
				t.Fatal("failed payload read wrote container bytes")
			}
		})
	}
}

func TestEncryptedPayloadRejectsTampering(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "payload.zip")
	if err := os.WriteFile(path, bytes.Repeat([]byte("synthetic payload"), 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	const password = "synthetic password"
	if err := writeEncrypted(context.Background(), &output, path, password); err != nil {
		t.Fatal(err)
	}
	data := output.Bytes()
	data[len(data)-1] ^= 1
	container := filepath.Join(root, "tampered.ecopastebak")
	if err := os.WriteFile(container, data, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(container)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if mode, err := readContainerMode(file); err != nil || mode != ModeEncrypted {
		t.Fatalf("container mode = %q, %v", mode, err)
	}
	if _, err := readEncryptedPayload(context.Background(), file, password); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}
