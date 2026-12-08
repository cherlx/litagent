package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"litagent/core/epub"
	"litagent/core/epubcheck"
	"litagent/core/fb2"
)

// writeSampleEPUB builds a valid book into dir and returns its path.
func writeSampleEPUB(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(sampleFB2)
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	book, err := fb2.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// stubNoEPUBCheck disables the validator for the duration of a test, so the
// repair itself is tested without spending seconds on a real EPUBCheck run.
func stubNoEPUBCheck(t *testing.T) {
	t.Helper()
	orig := locateFn
	locateFn = func() (*epubcheck.Runner, error) { return nil, epubcheck.ErrUnavailable }
	t.Cleanup(func() { locateFn = orig })
}

func TestFixEPUBWritesNextToSource(t *testing.T) {
	stubNoEPUBCheck(t)
	dir := t.TempDir()
	in := writeSampleEPUB(t, dir, "book.epub")
	before, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	res, err := a.fixEPUB(in, fixedPath(in))
	if err != nil {
		t.Fatalf("fixEPUB: %v", err)
	}

	wantOut := filepath.Join(dir, "book.litagent-fixed.epub")
	if res.OutPath != wantOut {
		t.Errorf("out = %q, want %q", res.OutPath, wantOut)
	}
	if res.After != nil {
		t.Error("expected no report without a validator")
	}

	after, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("source file was modified")
	}

	f, err := os.Open(wantOut)
	if err != nil {
		t.Fatalf("repaired file missing: %v", err)
	}
	defer f.Close()
	fixed, err := epub.Parse(f)
	if err != nil {
		t.Fatalf("repaired file does not parse: %v", err)
	}
	if fixed.Meta.Title != "Пример книги" {
		t.Errorf("title = %q", fixed.Meta.Title)
	}
}

func TestFixEPUBRejectsBrokenFile(t *testing.T) {
	stubNoEPUBCheck(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "broken.epub")
	if err := os.WriteFile(in, []byte("not an epub"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	if _, err := a.fixEPUB(in, fixedPath(in)); err == nil {
		t.Fatal("expected an error for a non-EPUB file")
	}
	if _, err := os.Stat(fixedPath(in)); !os.IsNotExist(err) {
		t.Error("repaired file created for a broken source")
	}
}

// TestFixEPUBRechecks runs the real validator and asserts the repaired book comes
// back clean; it is skipped when EPUBCheck is not installed.
func TestFixEPUBRechecks(t *testing.T) {
	if _, err := epubcheck.Locate(); err != nil {
		t.Skipf("epubcheck unavailable: %v", err)
	}
	dir := t.TempDir()
	in := writeSampleEPUB(t, dir, "book.epub")

	a := NewApp()
	res, err := a.fixEPUB(in, fixedPath(in))
	if err != nil {
		t.Fatalf("fixEPUB: %v", err)
	}
	if res.After == nil {
		t.Fatal("no re-check report")
	}
	if res.After.Fatal != 0 || res.After.Error != 0 {
		t.Errorf("repaired book still has problems: %d fatal, %d errors, issues %+v",
			res.After.Fatal, res.After.Error, res.After.Issues)
	}
}

func TestFixedPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\books\Book.epub`, `C:\books\Book.litagent-fixed.epub`},
		{`/tmp/book.epub`, `/tmp/book.litagent-fixed.epub`},
		{`/tmp/BOOK.EPUB`, `/tmp/BOOK.litagent-fixed.epub`},
	}
	for _, c := range cases {
		if got := fixedPath(c.in); got != c.want {
			t.Errorf("fixedPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
