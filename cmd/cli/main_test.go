package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"litagent/core/epub"
)

func TestRunConvertsFB2ToEPUB(t *testing.T) {
	in := filepath.Join("..", "..", "core", "fb2", "testdata", "sample.fb2")
	out := filepath.Join(t.TempDir(), "book.epub")
	if err := run(in, out); err != nil {
		t.Fatalf("run: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	book, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse output EPUB: %v", err)
	}
	if book.Meta.Title == "" {
		t.Error("converted EPUB has no title")
	}
}

func TestRunRejectsMissingAndBrokenInput(t *testing.T) {
	dir := t.TempDir()
	if err := run(filepath.Join(dir, "missing.fb2"), filepath.Join(dir, "out.epub")); err == nil {
		t.Error("missing input: expected an error")
	}
	broken := filepath.Join(dir, "broken.fb2")
	if err := os.WriteFile(broken, []byte("not a book"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(broken, filepath.Join(dir, "broken.epub")); err == nil {
		t.Error("broken input: expected an error")
	}
}
