package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/epub"
)

// LibraryRefresh must notice books added or removed on disk without the manual
// "Обновить" button, and report no change when nothing moved.
func TestLibraryRefreshPicksUpExternalChanges(t *testing.T) {
	a, root := setupLibrary(t)
	if changed, err := a.LibraryRefresh(); err != nil || changed {
		t.Fatalf("empty refresh changed=%v err=%v", changed, err)
	}

	dst := filepath.Join(root, "Лев Толстой", "Внешняя книга (5)", "Внешняя.fb2")
	copyFile(t, sampleFB2, dst)
	changed, err := a.LibraryRefresh()
	if err != nil || !changed {
		t.Fatalf("addition: changed=%v err=%v", changed, err)
	}
	st, _ := a.LibraryState()
	if len(st.Books) != 1 || st.Books[0].Title != "Пример книги" {
		t.Fatalf("state after addition = %+v", st.Books)
	}

	if changed, err := a.LibraryRefresh(); err != nil || changed {
		t.Fatalf("no-op refresh changed=%v err=%v", changed, err)
	}

	if err := os.RemoveAll(filepath.Join(root, "Лев Толстой")); err != nil {
		t.Fatal(err)
	}
	changed, err = a.LibraryRefresh()
	if err != nil || !changed {
		t.Fatalf("removal: changed=%v err=%v", changed, err)
	}
	st, _ = a.LibraryState()
	if len(st.Books) != 0 {
		t.Fatalf("state after removal = %+v", st.Books)
	}
}

func TestLibraryRefreshSkipsWhileBusy(t *testing.T) {
	a, root := setupLibrary(t)
	rt := a.libraryRT()
	rt.mu.Lock()
	rt.importing = true
	rt.mu.Unlock()

	copyFile(t, sampleFB2, filepath.Join(root, "Лев Толстой", "Книга (1)", "Книга.fb2"))
	changed, err := a.LibraryRefresh()
	rt.mu.Lock()
	rt.importing = false
	rt.mu.Unlock()
	if err != nil || changed {
		t.Fatalf("busy refresh changed=%v err=%v", changed, err)
	}
	st, _ := a.LibraryState()
	if len(st.Books) != 0 {
		t.Fatalf("busy refresh must not scan: %+v", st.Books)
	}
}

// A book already on disk but missing from the cached index must be found before
// import, so importing the same file is skipped instead of duplicated.
func TestLibraryImportRefreshesStaleIndexBeforeImport(t *testing.T) {
	a, root := setupLibrary(t)
	if _, err := a.LibraryState(); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "Лев Толстой", "Внешняя книга (5)", "Внешняя.fb2")
	copyFile(t, sampleFB2, existing)

	src := filepath.Join(t.TempDir(), "source.fb2")
	copyFile(t, sampleFB2, src)
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	waitLibraryIdle(t, a)
	st, _ := a.LibraryState()
	if len(st.Books) != 1 || st.Books[0].Path != filepath.Dir(existing) {
		t.Fatalf("duplicate was not detected against the refreshed index: %+v", st.Books)
	}
}

func TestExportIntoLibraryRefreshesState(t *testing.T) {
	oldVersion := version
	version = "v9.9.9"
	t.Cleanup(func() { version = oldVersion })

	a, _ := setupLibrary(t)
	src := writeSampleEPUB(t, t.TempDir(), "source.epub")
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookPath := st.Books[0].Formats[0].Path

	if _, err := a.loadPath(bookPath); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	out, err := a.exportTo(bookPath)
	if err != nil || out != bookPath {
		t.Fatalf("exportTo = %q err=%v", out, err)
	}
	st, err = a.LibraryState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Books) != 1 || st.Books[0].ProcessedVer != "v9.9.9" || st.Stats.Processed != 1 {
		t.Fatalf("library not refreshed after export: books=%+v stats=%+v", st.Books, st.Stats)
	}

	// Exporting outside the library root does not add anything to the library.
	other := filepath.Join(t.TempDir(), "copy.epub")
	if out, err := a.exportTo(other); err != nil || out != other {
		t.Fatalf("outside export = %q err=%v", out, err)
	}
	f, err := os.Open(other)
	if err != nil {
		t.Fatalf("exported file missing: %v", err)
	}
	if _, err := epub.Parse(f); err != nil {
		t.Errorf("exported EPUB does not parse: %v", err)
	}
	f.Close()
	st, _ = a.LibraryState()
	if len(st.Books) != 1 || st.Books[0].Formats[0].Path != bookPath {
		t.Fatalf("outside export changed the library: %+v", st.Books)
	}
}

func TestExportDefaultBase(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	bookDir := filepath.Join(root, "Автор", "Книга (1)")
	outside := filepath.Join(t.TempDir(), "source.fb2")
	cases := []struct {
		name, title, src, want string
		edited                 bool
	}{
		{"library epub keeps its base", "Другое название", filepath.Join(bookDir, "Моя книга.epub"), "Моя книга", false},
		{"library fb2 gets the shared base", "Другое название", filepath.Join(bookDir, "Моя книга.fb2"), "Моя книга", false},
		{"leftover fixed suffix is stripped", "Другое", filepath.Join(bookDir, "Моя книга.litagent-fixed.epub"), "Моя книга", false},
		{"outside library keeps the title rule", "Книга [litres]", outside, "Книга", false},
		{"edited library title wins", "Новое название", filepath.Join(bookDir, "Моя книга.epub"), "Новое название", true},
		{"edited library fb2 title wins", "Новое название [litres]", filepath.Join(bookDir, "Моя книга.fb2"), "Новое название", true},
		{"edited outside title wins", "Новое: название", outside, "Новое название", true},
		{"edited title is sanitized", "  Книга: часть 1?  ", filepath.Join(bookDir, "Моя книга.epub"), "Книга часть 1", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := exportDefaultBase(c.title, c.src, root, c.edited); got != c.want {
				t.Errorf("exportDefaultBase = %q, want %q", got, c.want)
			}
		})
	}
	if got := exportDefaultBase("Книга", filepath.Join(root, "Автор", "Книга (1)", "x.fb2"), "", false); got != "Книга" {
		t.Errorf("empty root = %q, want title-based name", got)
	}
}

// A book inside the managed library is overwritten in place: no sibling
// *.litagent-fixed.epub is created and the library index picks up the stamp.
func TestFixLibraryEPUBOverwritesInPlace(t *testing.T) {
	stubNoEPUBCheck(t)
	oldVersion := version
	version = "v1.7.0"
	t.Cleanup(func() { version = oldVersion })

	a, _ := setupLibrary(t)
	src := writeSampleEPUB(t, t.TempDir(), "source.epub")
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookPath := st.Books[0].Formats[0].Path
	before, _ := os.ReadFile(bookPath)

	out := a.fixOutPath(bookPath)
	if out != bookPath {
		t.Fatalf("fixOutPath = %q, want in-place %q", out, bookPath)
	}
	res, err := a.fixEPUB(bookPath, out)
	if err != nil {
		t.Fatalf("fixEPUB: %v", err)
	}
	if res.OutPath != bookPath {
		t.Errorf("OutPath = %q", res.OutPath)
	}
	if _, err := os.Stat(strings.TrimSuffix(bookPath, ".epub") + ".litagent-fixed.epub"); !os.IsNotExist(err) {
		t.Errorf("unexpected sibling fixed copy: %v", err)
	}
	after, err := os.ReadFile(bookPath)
	if err != nil || string(after) == string(before) {
		t.Fatalf("library EPUB was not rewritten: err=%v", err)
	}
	f, err := os.Open(bookPath)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := epub.Parse(f)
	f.Close()
	if err != nil || !strings.HasPrefix(fixed.Meta.ProcessedBy, "v1.7.0;") {
		t.Fatalf("repaired file stamp = %q err=%v", fixed.Meta.ProcessedBy, err)
	}
	st, _ = a.LibraryState()
	if st.Books[0].ProcessedVer != "v1.7.0" {
		t.Fatalf("library not refreshed after in-place fix: %+v", st.Books[0])
	}
}

// Files outside the managed book layout keep the non-destructive sibling copy,
// even when they happen to live inside the library root.
func TestFixOutPathOutsideLibrary(t *testing.T) {
	a, root := setupLibrary(t)
	for _, in := range []string{
		filepath.Join(t.TempDir(), "book.epub"),
		filepath.Join(root, "book.epub"),
		filepath.Join(root, "Автор", "book.epub"),
	} {
		if got, want := a.fixOutPath(in), fixedPath(in); got != want {
			t.Errorf("fixOutPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Exporting a stray EPUB that merely lies inside the library root must not
// trash other EPUB files in its folder.
func TestExportStrayLibraryRootFileKeepsSiblingEPUBs(t *testing.T) {
	stubTrash(t)
	a, root := setupLibrary(t)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	source := writeSampleEPUB(t, root, "source.epub")
	sibling := writeSampleEPUB(t, root, "keep.epub")
	if _, err := a.loadPath(source); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if err := a.SetMetadata(MetaEdit{Title: "Новое название"}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, a.exportDefaultFilename(a.book, a.path))
	if filepath.Base(out) != "Новое название.epub" {
		t.Fatalf("stray file must use the title-based export name, got %q", filepath.Base(out))
	}
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	for _, p := range []string{source, sibling, out} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must remain after export: %v", p, err)
		}
	}
}
