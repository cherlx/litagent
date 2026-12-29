package main

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"  СЛОВО ": "слово",
		"Ёлка":     "елка",
		"я":        "",
		"word":     "",
		"сло-во":   "",
		"":         "",
	}
	for in, want := range cases {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunWritesSortedNormalizedWords(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "russian.txt")
	out := filepath.Join(dir, "nested", "words.txt.gz")

	f, err := os.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	enc := transform.NewWriter(f, charmap.Windows1251.NewEncoder())
	// Duplicates, mixed case, ё and non-Cyrillic lines must be filtered.
	if _, err := io.WriteString(enc, "СЛОВО\nслово\nЁлка\nword\nя\nСлово\n"); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if err := run(in, out); err != nil {
		t.Fatalf("run: %v", err)
	}
	zf, err := os.Open(out)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer zf.Close()
	zr, err := gzip.NewReader(zf)
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(raw), "елка\nслово\n"; got != want {
		t.Errorf("words = %q, want %q", got, want)
	}
}

func TestRunRejectsMissingInput(t *testing.T) {
	err := run(filepath.Join(t.TempDir(), "missing.txt"), filepath.Join(t.TempDir(), "out.gz"))
	if err == nil {
		t.Fatal("expected an error for a missing input file")
	}
}
