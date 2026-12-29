package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/epub"
	"litagent/core/library"
)

const minimalFB2 = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description><title-info><book-title>%s</book-title><lang>ru</lang></title-info></description>
<body><section><title><p>Глава</p></title><p>Текст для конвертации.</p></section></body>
</FictionBook>`

func writeMinimalFB2(t *testing.T, path, title string) {
	t.Helper()
	src := strings.Replace(minimalFB2, "%s", title, 1)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCleanLibraryPaths(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "Book.fb2")
	got := cleanLibraryPaths([]string{"  ", first, first, strings.ToUpper(first), filepath.Join(dir, ".", "Book.fb2")})
	if len(got) != 1 || got[0] != cleanAbs(first) {
		t.Fatalf("cleanLibraryPaths = %v, want [%s]", got, cleanAbs(first))
	}
}

func TestConvertFB2ToEPUBWritesNextToSourceAndRefusesOverwrite(t *testing.T) {
	oldVersion := version
	version = "v1.7.0"
	t.Cleanup(func() { version = oldVersion })

	dir := t.TempDir()
	src := filepath.Join(dir, "source.fb2")
	writeMinimalFB2(t, src, "Книга [litres]")
	before, _ := os.ReadFile(src)

	out1, _, err := convertFB2ToEPUB(context.Background(), src)
	if err != nil {
		t.Fatalf("convert 1: %v", err)
	}
	if filepath.Dir(out1) != dir || filepath.Base(out1) != "Книга.epub" {
		t.Fatalf("out1 = %q", out1)
	}
	after, _ := os.ReadFile(src)
	if string(before) != string(after) {
		t.Fatal("source FB2 was modified")
	}
	raw, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	book, err := epub.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("output parse: %v", err)
	}
	if book.Meta.Title != "Книга [litres]" {
		t.Errorf("title = %q", book.Meta.Title)
	}
	if !strings.HasPrefix(book.Meta.ProcessedBy, "v1.7.0;") {
		t.Errorf("processed stamp = %q", book.Meta.ProcessedBy)
	}

	// A second conversion must not overwrite the existing EPUB or create (2).
	if _, _, err := convertFB2ToEPUB(context.Background(), src); err == nil {
		t.Fatal("expected error when EPUB already exists")
	}
	raw2, _ := os.ReadFile(out1)
	if string(raw2) != string(raw) {
		t.Fatal("existing EPUB was modified")
	}
	if _, err := os.Stat(filepath.Join(dir, "Книга (2).epub")); !os.IsNotExist(err) {
		t.Fatalf("unexpected collision copy: %v", err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestConvertFB2ToEPUBRejectsBrokenFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "broken.fb2")
	if err := os.WriteFile(src, []byte("not fb2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := convertFB2ToEPUB(context.Background(), src); err == nil {
		t.Fatal("expected error")
	}
}

func TestLibraryConvertRejectsPathsOutsideIndex(t *testing.T) {
	a, root := setupLibrary(t)
	if _, err := a.LibraryState(); err != nil {
		t.Fatalf("LibraryState: %v", err)
	}
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.fb2")
	writeMinimalFB2(t, outside, "Внешняя")
	stray := filepath.Join(root, "stray.fb2")
	writeMinimalFB2(t, stray, "В корне")

	if err := a.LibraryConvert([]string{outside, stray}); err != nil {
		t.Fatalf("LibraryConvert: %v", err)
	}
	waitLibraryIdle(t, a)
	for _, dir := range []string{outsideDir, root} {
		matches, err := filepath.Glob(filepath.Join(dir, "*.epub"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Errorf("conversion wrote outside the managed library: %v", matches)
		}
	}
	for _, p := range []string{outside, stray} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("source %s was removed: %v", p, err)
		}
	}
}

func TestLibraryConvertFailsClosedWhenIndexIsUnavailable(t *testing.T) {
	a, _ := setupLibrary(t)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "source.fb2")
	writeMinimalFB2(t, src, "Книга без индекса")
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatal(err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	fb2Path := st.Books[0].Formats[0].Path
	bookDir := st.Books[0].Path

	idx := filepath.Join(library.DefaultDir(), "index.json")
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(idx, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.LibraryConvert([]string{fb2Path}); err != nil {
		t.Fatalf("LibraryConvert start: %v", err)
	}
	waitLibraryIdle(t, a)
	matches, err := filepath.Glob(filepath.Join(bookDir, "*.epub"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("conversion proceeded without a fresh index: %v", matches)
	}
}

func TestLibraryConvertAddsEPUBFormatToSameBook(t *testing.T) {
	a, _ := setupLibrary(t)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "source.fb2")
	writeMinimalFB2(t, src, "Новая книга")
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatal(err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookDir := st.Books[0].Path
	var fb2Path string
	for _, f := range st.Books[0].Formats {
		if f.Format == library.FormatFB2 {
			fb2Path = f.Path
		}
	}
	if fb2Path == "" || filepath.Dir(fb2Path) != bookDir {
		t.Fatalf("fb2 path = %q bookDir = %q", fb2Path, bookDir)
	}

	if err := a.LibraryConvert([]string{fb2Path}); err != nil {
		t.Fatalf("LibraryConvert: %v", err)
	}
	waitLibraryIdle(t, a)
	st = waitLibrary(t, a, func(s *LibraryStateView) bool {
		return len(s.Books) == 1 && s.Books[0].HasFormat(library.FormatEPUB)
	})
	b := st.Books[0]
	if b.Path != bookDir || !b.HasFormat(library.FormatFB2) || !b.HasFormat(library.FormatEPUB) || b.NeedsConvert() {
		t.Fatalf("book after convert = %+v", b)
	}
	if b.Processed == "" || b.ProcessedVer != version {
		t.Fatalf("processed = %q ver = %q", b.Processed, b.ProcessedVer)
	}
	if st.Stats.Total != 1 || st.Stats.EPUB != 1 || st.Stats.NeedConvert != 0 || st.Stats.Processed != 1 {
		t.Fatalf("stats = %+v", st.Stats)
	}
	var epubPath string
	for _, f := range b.Formats {
		if f.Format == library.FormatEPUB {
			epubPath = f.Path
		}
	}
	if filepath.Dir(epubPath) != bookDir || filepath.Base(epubPath) != "Новая книга.epub" {
		t.Fatalf("epub path = %q", epubPath)
	}
	before, _ := os.ReadFile(epubPath)

	// Converting the same book again is a no-op: no overwrite, no second copy.
	if err := a.LibraryConvert([]string{fb2Path}); err != nil {
		t.Fatal(err)
	}
	waitLibraryIdle(t, a)
	after, _ := os.ReadFile(epubPath)
	if string(before) != string(after) {
		t.Fatal("existing EPUB was overwritten")
	}
	entries, _ := os.ReadDir(bookDir)
	epubs := 0
	for _, e := range entries {
		if strings.EqualFold(filepath.Ext(e.Name()), ".epub") {
			epubs++
		}
	}
	if epubs != 1 {
		t.Fatalf("epub files in book folder = %d", epubs)
	}
}

func TestRunLibraryConvertSkipsExistingEPUB(t *testing.T) {
	a, _ := setupLibrary(t)
	srcDir := t.TempDir()
	fb2Src := filepath.Join(srcDir, "source.fb2")
	writeMinimalFB2(t, fb2Src, "Новая книга")
	srcEPUB := writeSampleEPUB(t, srcDir, "already.epub")

	if err := a.LibraryImport([]string{fb2Src, srcEPUB}); err != nil {
		t.Fatal(err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 2 })
	waitLibraryIdle(t, a)
	var fb2Path, existingEPUB string
	for _, b := range st.Books {
		for _, f := range b.Formats {
			if f.Format == library.FormatFB2 {
				fb2Path = f.Path
			}
			if f.Format == library.FormatEPUB {
				existingEPUB = f.Path
			}
		}
	}
	if fb2Path == "" || existingEPUB == "" {
		t.Fatalf("books not found: %+v", st.Books)
	}
	beforeEPUB, _ := os.ReadFile(existingEPUB)
	if err := a.LibraryConvert([]string{fb2Path, existingEPUB}); err != nil {
		t.Fatalf("LibraryConvert: %v", err)
	}
	waitLibraryIdle(t, a)
	st = waitLibrary(t, a, func(s *LibraryStateView) bool {
		for _, b := range s.Books {
			for _, f := range b.Formats {
				if f.Format == library.FormatFB2 && b.HasFormat(library.FormatEPUB) {
					return true
				}
			}
		}
		return false
	})
	afterEPUB, _ := os.ReadFile(existingEPUB)
	if string(beforeEPUB) != string(afterEPUB) {
		t.Fatal("existing standalone EPUB was modified")
	}
	if st.Stats.Total != 2 || st.Stats.EPUB != 2 || st.Stats.NeedConvert != 0 {
		t.Fatalf("stats after convert = %+v", st.Stats)
	}
}
