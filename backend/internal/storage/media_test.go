package storage

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Minimal valid 1x1 transparent PNG.
var tinyPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func TestLocalMediaStore_SaveAndDeduplicate(t *testing.T) {
	dir := t.TempDir()
	ms, err := NewLocalMediaStore(dir)
	if err != nil {
		t.Fatalf("NewLocalMediaStore: %v", err)
	}

	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG)
	url1, err := ms.ProcessImage(dataURI)
	if err != nil {
		t.Fatalf("ProcessImage failed: %v", err)
	}
	if !strings.HasPrefix(url1, "/uploads/") || !strings.HasSuffix(url1, ".png") {
		t.Fatalf("unexpected url: %s", url1)
	}

	url2, err := ms.ProcessImage(dataURI)
	if err != nil {
		t.Fatalf("second ProcessImage failed: %v", err)
	}
	if url1 != url2 {
		t.Fatalf("expected deduplicated URL, got %s vs %s", url1, url2)
	}

	savedPath := filepath.Join(dir, strings.TrimPrefix(url1, "/uploads/"))
	if _, err := os.Stat(savedPath); err != nil {
		t.Fatalf("expected file on disk at %s: %v", savedPath, err)
	}
}

func TestLocalMediaStore_RejectsSpoofedSVGOrHTML(t *testing.T) {
	ms, err := NewLocalMediaStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalMediaStore: %v", err)
	}

	spoof := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	if _, err := ms.ProcessImage(spoof); err != ErrUnsupportedType {
		t.Fatalf("expected ErrUnsupportedType for spoofed HTML payload, got %v", err)
	}

	if _, err := ms.ProcessImage("/uploads/../../etc/passwd"); err != ErrInvalidDataURI {
		t.Fatalf("expected ErrInvalidDataURI for path traversal, got %v", err)
	}
}
