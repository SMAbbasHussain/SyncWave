package storage

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const MaxUploadBytes = 5 * 1024 * 1024 // 5 MB

var (
	ErrTooLarge        = errors.New("image exceeds maximum size of 5MB")
	ErrUnsupportedType = errors.New("only PNG, JPEG, GIF, and WebP images are allowed")
	ErrInvalidDataURI  = errors.New("invalid base64 image payload")
)

var allowedExtensions = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// LocalMediaStore persists uploaded/base64 images to a local directory with
// magic-byte validation, SHA-256 deduplication, and safe URL paths.
type LocalMediaStore struct {
	dir string
}

// NewLocalMediaStore creates the upload directory if it does not exist.
func NewLocalMediaStore(dir string) (*LocalMediaStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	return &LocalMediaStore{dir: dir}, nil
}

// Dir returns the local directory containing uploaded files.
func (m *LocalMediaStore) Dir() string {
	return m.dir
}

// ProcessImage accepts either:
//   - empty string -> returns ""
//   - existing local path ("/uploads/...", "/PFP2.png") or http(s) URL -> validated & returned as-is
//   - data:image/...;base64,... -> decoded, magic-byte checked, saved locally, returns "/uploads/<hash>.<ext>"
func (m *LocalMediaStore) ProcessImage(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "/uploads/") || strings.HasPrefix(trimmed, "/PFP") {
		if strings.Contains(trimmed, "..") {
			return "", ErrInvalidDataURI
		}
		return trimmed, nil
	}
	if strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		if len(trimmed) > 2048 {
			return "", ErrInvalidDataURI
		}
		return trimmed, nil
	}
	if !strings.HasPrefix(trimmed, "data:") {
		return "", ErrUnsupportedType
	}

	comma := strings.IndexByte(trimmed, ',')
	if comma < 0 {
		return "", ErrInvalidDataURI
	}
	header := strings.ToLower(trimmed[:comma])
	if !strings.Contains(header, ";base64") {
		return "", ErrInvalidDataURI
	}
	encoded := strings.TrimSpace(trimmed[comma+1:])
	if len(encoded) > (MaxUploadBytes*4)/3+64 {
		return "", ErrTooLarge
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			return "", ErrInvalidDataURI
		}
	}
	return m.SaveBytes(raw)
}

// SaveBytes validates image magic bytes, deduplicates by SHA-256 hash, writes
// atomically to disk, and returns the public "/uploads/<filename>" URL path.
func (m *LocalMediaStore) SaveBytes(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", ErrInvalidDataURI
	}
	if len(raw) > MaxUploadBytes {
		return "", ErrTooLarge
	}

	detected := http.DetectContentType(raw)
	ext, ok := allowedExtensions[detected]
	if !ok {
		return "", ErrUnsupportedType
	}

	sum := sha256.Sum256(raw)
	filename := hex.EncodeToString(sum[:16]) + ext
	dest := filepath.Join(m.dir, filename)

	if _, err := os.Stat(dest); err == nil {
		return "/uploads/" + filename, nil
	}

	tmpFile, err := os.CreateTemp(m.dir, "upload-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp upload: %w", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(raw); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("write upload: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("close upload: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		// Another goroutine may have written the exact same content-addressed file.
		if _, statErr := os.Stat(dest); statErr == nil {
			return "/uploads/" + filename, nil
		}
		return "", fmt.Errorf("commit upload: %w", err)
	}
	return "/uploads/" + filename, nil
}
