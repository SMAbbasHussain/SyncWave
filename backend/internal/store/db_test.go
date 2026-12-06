package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestStore_OpenMemoryAndFileWAL(t *testing.T) {
	mem, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	defer mem.Close()
	if err := mem.Ping(context.Background()); err != nil {
		t.Fatalf("ping memory store: %v", err)
	}

	fileDB := filepath.Join(t.TempDir(), "syncwave.db")
	disk, err := Open(fileDB)
	if err != nil {
		t.Fatalf("open disk store: %v", err)
	}
	defer disk.Close()

	var mode string
	if err := disk.db.QueryRow("PRAGMA journal_mode;").Scan(&mode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("expected WAL journal mode, got %q", mode)
	}

	var fk int
	if err := disk.db.QueryRow("PRAGMA foreign_keys;").Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}
}
