package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	magic         = "ECOPASTEBAK2"
	maxHeaderSize = 64 * 1024

	argonMemoryKiB = 64 * 1024
	argonTimeCost  = 3
	argonThreads   = 1
	keyLength      = 32
	saltLength     = 16
	nonceLength    = 24
)

type containerHeader struct {
	Salt  []byte `json:"salt"`
	Nonce []byte `json:"nonce"`
}

func writeEncryptedContainer(ctx context.Context, dst io.Writer, path string, src payloadSource, password string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupCreatePayload), err)
	}
	err = writePayload(ctx, file, src)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return fmt.Errorf(i18n.T(i18n.BackupCloseFile), closeErr)
	}
	return writeEncrypted(ctx, dst, path, password)
}

func writeEncrypted(ctx context.Context, dst io.Writer, payload, password string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := readPayloadForEncryption(ctx, payload)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupReadPayload), err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	header, ciphertext, err := encryptPayload(ctx, data, password)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	headerBytes, err := json.Marshal(header)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupEncodeHeader), err)
	}
	if _, err := io.WriteString(dst, magic); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteFile), err)
	}
	if err := binary.Write(dst, binary.LittleEndian, uint32(len(headerBytes))); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteFile), err)
	}
	if _, err := dst.Write(headerBytes); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteFile), err)
	}
	if _, err := io.Copy(dst, contextReader{ctx: ctx, source: bytes.NewReader(ciphertext)}); err != nil {
		return fmt.Errorf(i18n.T(i18n.BackupWriteFile), err)
	}
	return nil
}

func readPayloadForEncryption(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("backup payload is not a regular file")
	}
	size := info.Size()
	maxSize := int64(int(^uint(0)>>1) - chacha20poly1305.Overhead)
	if size < 0 || size > maxSize {
		return nil, errors.New("payload exceeds available address space")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Export closes this private ZIP before reading it, so reserve its final
	// size and the authentication tag together for in-place encryption.
	data := make([]byte, int(size), int(size)+chacha20poly1305.Overhead)
	if _, err := io.ReadFull(contextReader{ctx: ctx, source: file}, data); err != nil {
		return nil, err
	}
	return data, nil
}

func encryptPayload(ctx context.Context, payload []byte, password string) (*containerHeader, []byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	salt := make([]byte, saltLength)
	nonce := make([]byte, nonceLength)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, fmt.Errorf(i18n.T(i18n.BackupGenerateSalt), err)
	}
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf(i18n.T(i18n.BackupGenerateNonce), err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTimeCost, argonMemoryKiB, argonThreads, keyLength)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, nil, fmt.Errorf(i18n.T(i18n.BackupInitEncrypt), err)
	}
	// The export exclusively owns the payload buffer and no longer needs plaintext.
	ciphertext := aead.Seal(payload[:0], nonce, payload, nil)
	header := &containerHeader{Salt: salt, Nonce: nonce}
	return header, ciphertext, nil
}

// readEncryptedPayload starts immediately after the container magic.
func readEncryptedPayload(ctx context.Context, file *os.File, password string) ([]byte, error) {
	header, err := readEncryptedHeader(file)
	if err != nil {
		return nil, err
	}
	if password == "" {
		return nil, errors.New(i18n.T(i18n.BackupPasswordMissing))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	offset, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	ciphertext := make([]byte, max(0, info.Size()-offset))
	if _, err := io.ReadFull(contextReader{ctx: ctx, source: file}, ciphertext); err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupReadFile), err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := argon2.IDKey([]byte(password), header.Salt, argonTimeCost, argonMemoryKiB, argonThreads, keyLength)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf(i18n.T(i18n.BackupInitDecrypt), err)
	}
	payload, err := aead.Open(ciphertext[:0], header.Nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New(i18n.T(i18n.BackupWrongPassword))
	}
	return payload, nil
}

func readEncryptedHeader(src io.Reader) (containerHeader, error) {
	var header containerHeader
	var size uint32
	if err := binary.Read(src, binary.LittleEndian, &size); err != nil || size == 0 || size > maxHeaderSize {
		return header, errors.New(i18n.T(i18n.BackupInvalidHeader))
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(src, data); err != nil {
		return header, errors.New(i18n.T(i18n.BackupInvalidHeader))
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return header, fmt.Errorf(i18n.T(i18n.BackupParseHeader), err)
	}
	if len(header.Salt) != saltLength || len(header.Nonce) != nonceLength {
		return header, errors.New(i18n.T(i18n.BackupInvalidHeader))
	}
	return header, nil
}
