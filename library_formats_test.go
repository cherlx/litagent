package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/epub"
)

// importBookWithFormats imports a minimal FB2 and converts it to EPUB, then
// returns the paths of both formats and the library book folder.
func importBookWithFormats(t *testing.T, a *App, title string) (fb2Path, epubPath, bookDir string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src.fb2")
	writeMinimalFB2(t, src, title)
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookDir = st.Books[0].Path
	for _, f := range st.Books[0].Formats {
		if f.Format == "fb2" {
			fb2Path = f.Path
		}
	}
	if fb2Path == "" {
		t.Fatalf("imported book has no FB2: %+v", st.Books[0])
	}
	if err := a.LibraryConvert([]string{fb2Path}); err != nil {
		t.Fatalf("LibraryConvert: %v", err)
	}
	waitLibraryIdle(t, a)
	st = waitLibrary(t, a, func(s *LibraryStateView) bool {
		return len(s.Books) == 1 && s.Books[0].HasFormat("epub") && s.Books[0].HasFormat("fb2")
	})
	for _, f := range st.Books[0].Formats {
		switch f.Format {
		case "fb2":
			fb2Path = f.Path
		case "epub":
			epubPath = f.Path
		}
	}
	if epubPath == "" {
		t.Fatalf("converted book has no EPUB: %+v", st.Books[0])
	}
	return fb2Path, epubPath, bookDir
}

func TestExportDefaultFilenameUsesEditedTitle(t *testing.T) {
	a, root := setupLibrary(t)
	bookDir := filepath.Join(root, "Автор", "Старая карточка (1)")
	bookPath := filepath.Join(bookDir, "old-file.fb2")
	copyFile(t, sampleFB2, bookPath)
	if _, err := a.loadPath(bookPath); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	// Unchanged title: a library book keeps the file base of its folder/file.
	if got := a.exportDefaultFilename(a.book, a.path); got != "old-file.epub" {
		t.Errorf("unchanged library name = %q, want old-file.epub", got)
	}
	// Setting the metadata title to the same value is not an edit.
	if err := a.SetMetadata(MetaEdit{Title: a.book.Meta.Title}); err != nil {
		t.Fatal(err)
	}
	if got := a.exportDefaultFilename(a.book, a.path); got != "old-file.epub" {
		t.Errorf("same metadata title changed the suggested name: %q", got)
	}
	// An edited title wins, is tag-cleaned and sanitized.
	if err := a.SetMetadata(MetaEdit{Title: "  Новое: название [litres]  "}); err != nil {
		t.Fatal(err)
	}
	if got := a.exportDefaultFilename(a.book, a.path); got != "Новое название.epub" {
		t.Errorf("edited library name = %q, want «Новое название.epub»", got)
	}

	// External book: edited title also wins.
	outside := filepath.Join(t.TempDir(), "external.fb2")
	copyFile(t, sampleFB2, outside)
	b := NewApp()
	if _, err := b.loadPath(outside); err != nil {
		t.Fatalf("loadPath external: %v", err)
	}
	if err := b.SetMetadata(MetaEdit{Title: "Другая книга"}); err != nil {
		t.Fatal(err)
	}
	if got := b.exportDefaultFilename(b.book, b.path); got != "Другая книга.epub" {
		t.Errorf("edited external name = %q, want «Другая книга.epub»", got)
	}
}

func TestExportRenamedLibraryBookRemovesOldEPUB(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	fb2Path, oldEPUB, bookDir := importBookWithFormats(t, a, "Старая книга")

	if _, err := a.loadPath(oldEPUB); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if err := a.SetMetadata(MetaEdit{Title: "Новое название"}); err != nil {
		t.Fatal(err)
	}
	def := a.exportDefaultFilename(a.book, a.path)
	if def != "Новое название.epub" {
		t.Fatalf("default filename = %q, want «Новое название.epub»", def)
	}
	out := filepath.Join(bookDir, def)
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("new EPUB missing: %v", err)
	}
	if _, err := os.Stat(oldEPUB); !os.IsNotExist(err) {
		t.Errorf("old EPUB was not removed after rename export: %v", err)
	}
	if _, err := os.Stat(fb2Path); err != nil {
		t.Errorf("FB2 must stay in the book folder: %v", err)
	}
	// Exactly one EPUB remains in the library book folder.
	entries, err := os.ReadDir(bookDir)
	if err != nil {
		t.Fatal(err)
	}
	epubs := 0
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".epub") {
			epubs++
		}
	}
	if epubs != 1 {
		t.Errorf("EPUB files in book folder = %d, want 1 (%v)", epubs, entries)
	}
	// The new EPUB is valid and has the edited title.
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	book, err := epub.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("parse exported EPUB: %v", err)
	}
	if book.Meta.Title != "Новое название" {
		t.Errorf("exported title = %q, want «Новое название»", book.Meta.Title)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool {
		if len(s.Books) != 1 {
			return false
		}
		for _, f := range s.Books[0].Formats {
			if f.Format == "epub" {
				return strings.EqualFold(filepath.Clean(f.Path), filepath.Clean(out))
			}
		}
		return false
	})
	if len(st.Books) != 1 {
		t.Fatalf("library state after export: %+v", st.Books)
	}
}

func TestLibraryDeleteFilesRemovesAllFB2KeepsEPUB(t *testing.T) {
	stubTrash(t)
	a, root := setupLibrary(t)
	fb2Path, epubPath, bookDir := importBookWithFormats(t, a, "Книга с форматами")

	// A second FB2 copy in the same folder and service files: deleting "fb2"
	// must remove ALL FB2 files of the book, not just the indexed one.
	extraFB2 := filepath.Join(bookDir, "дубль.fb2")
	copyFile(t, fb2Path, extraFB2)
	metaOPF := filepath.Join(bookDir, "metadata.opf")
	cover := filepath.Join(bookDir, "cover.jpg")
	if err := os.WriteFile(metaOPF, []byte("opf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cover, []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := a.libraryStore()
	key := bookKeyFromDir(bookDir, root)
	if err := store.SaveRuleSet(key, []string{"quotes"}); err != nil {
		t.Fatal(err)
	}

	// Duplicate book paths in one request are processed once.
	done, err := a.LibraryDeleteFiles([]string{bookDir, bookDir}, []string{"FB2"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	if done.Deleted != 2 || done.BooksRemoved != 0 || len(done.Errors) != 0 {
		t.Fatalf("done = %+v, want 2 files deleted, 0 books removed, no errors", done)
	}
	for _, p := range []string{fb2Path, extraFB2} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("FB2 still exists: %s (%v)", p, err)
		}
	}
	for _, p := range []string{epubPath, metaOPF, cover, bookDir} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must survive deleting FB2: %v", p, err)
		}
	}
	if _, ok, _ := store.LoadRuleSet(key); !ok {
		t.Error("ruleset removed while the book card still exists")
	}
	st, err := a.LibraryState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Books) != 1 || st.Books[0].HasFormat("fb2") || !st.Books[0].HasFormat("epub") {
		t.Fatalf("library state after deleting FB2 = %+v", st.Books)
	}

	// Deleting EPUB now (the last book format) also trashes the folder/card
	// and cleans up the saved ruleset.
	done, err = a.LibraryDeleteFiles([]string{bookDir}, []string{"epub"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles (epub): %v", err)
	}
	if done.Deleted != 1 || done.BooksRemoved != 1 || len(done.Errors) != 0 {
		t.Fatalf("done = %+v, want 1 file deleted, 1 book removed, no errors", done)
	}
	if _, err := os.Stat(bookDir); !os.IsNotExist(err) {
		t.Errorf("book folder still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(bookDir)); !os.IsNotExist(err) {
		t.Errorf("empty author folder still exists: %v", err)
	}
	if _, ok, _ := store.LoadRuleSet(key); ok {
		t.Error("ruleset was not removed with the last format")
	}
	st, _ = a.LibraryState()
	if len(st.Books) != 0 {
		t.Errorf("library state after last format deleted = %+v", st.Books)
	}
}

func TestLibraryDeleteFilesRemovesEPUBKeepsFB2(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	fb2Path, epubPath, bookDir := importBookWithFormats(t, a, "Книга для конвертации")
	done, err := a.LibraryDeleteFiles([]string{bookDir}, []string{"epub"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	if done.Deleted != 1 || done.BooksRemoved != 0 || len(done.Errors) != 0 {
		t.Fatalf("done = %+v", done)
	}
	if _, err := os.Stat(epubPath); !os.IsNotExist(err) {
		t.Errorf("EPUB still exists: %v", err)
	}
	if _, err := os.Stat(fb2Path); err != nil {
		t.Errorf("FB2 must stay: %v", err)
	}
	st, _ := a.LibraryState()
	if len(st.Books) != 1 || !st.Books[0].HasFormat("fb2") || st.Books[0].HasFormat("epub") || !st.Books[0].NeedsConvert() {
		t.Fatalf("book after deleting EPUB = %+v", st.Books)
	}
}

func TestLibraryDeleteFilesBothKindsRemovesBook(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	fb2Path, epubPath, bookDir := importBookWithFormats(t, a, "Книга целиком")
	done, err := a.LibraryDeleteFiles([]string{bookDir}, []string{"fb2", "epub"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	if done.Deleted != 2 || done.BooksRemoved != 1 || len(done.Errors) != 0 {
		t.Fatalf("done = %+v", done)
	}
	for _, p := range []string{bookDir, fb2Path, epubPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still exists: %v", p, err)
		}
	}
}

func TestLibraryDeleteFilesValidationAndBusy(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	if _, err := a.LibraryDeleteFiles([]string{"x"}, nil); err == nil {
		t.Error("empty kinds must fail")
	}
	if _, err := a.LibraryDeleteFiles([]string{"x"}, []string{"doc"}); err == nil {
		t.Error("unknown kind must fail")
	}
	if _, err := a.LibraryDeleteFiles(nil, []string{"fb2"}); err == nil {
		t.Error("empty paths must fail")
	}
	// A folder that is not a known library book lands in Errors, not deletion.
	foreign := filepath.Join(t.TempDir(), "foreign")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	done, err := a.LibraryDeleteFiles([]string{foreign}, []string{"fb2"})
	if err != nil {
		t.Fatalf("foreign path returned error: %v", err)
	}
	if done.Deleted != 0 || len(done.Errors) != 1 {
		t.Errorf("foreign path done = %+v, want 0 deleted and 1 error", done)
	}
	// Busy library rejects the operation.
	rt := a.libraryRT()
	rt.mu.Lock()
	rt.importing = true
	rt.mu.Unlock()
	_, err = a.LibraryDeleteFiles([]string{foreign}, []string{"fb2"})
	rt.mu.Lock()
	rt.importing = false
	rt.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "занята") {
		t.Errorf("busy error = %v", err)
	}
}
