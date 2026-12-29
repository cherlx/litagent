//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrashPathMovesFolderToRecycleBin(t *testing.T) {
	if os.Getenv("LITAGENT_TEST_TRASH") == "" {
		t.Skip("set LITAGENT_TEST_TRASH=1 to exercise the real Recycle Bin")
	}
	dir := filepath.Join(t.TempDir(), "book")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.fb2"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := trashPath(dir); err != nil {
		t.Fatalf("trashPath: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("folder still exists: %v", err)
	}
}
