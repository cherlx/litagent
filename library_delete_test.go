package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/library"
)

// stubTrash makes deletions use a plain os.RemoveAll so tests never touch the
// real Recycle Bin.
func stubTrash(t *testing.T) {
	t.Helper()
	orig := deleteBookDir
	deleteBookDir = os.RemoveAll
	t.Cleanup(func() { deleteBookDir = orig })
}

func TestLibraryDeleteRemovesBookAndEmptyAuthorFolder(t *testing.T) {
	stubTrash(t)
	a, root := setupLibrary(t)
	src := t.TempDir()
	one := filepath.Join(src, "one.fb2")
	two := filepath.Join(src, "two.fb2")
	writeMinimalFB2(t, one, "Первая книга")
	writeMinimalFB2(t, two, "Вторая книга")
	if err := a.LibraryImport([]string{one, two}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 2 })
	waitLibraryIdle(t, a)
	first, second := st.Books[0], st.Books[1]
	authorDir := filepath.Dir(first.Path)
	if filepath.Dir(second.Path) != authorDir {
		t.Fatalf("books are not in one author folder: %s / %s", first.Path, second.Path)
	}

	// Duplicate paths in one request are deleted once.
	done, err := a.LibraryDelete([]string{first.Path, first.Path})
	if err != nil || done.Deleted != 1 || len(done.Errors) != 0 {
		t.Fatalf("delete = %+v err=%v", done, err)
	}
	if _, err := os.Stat(first.Path); !os.IsNotExist(err) {
		t.Fatalf("book folder still exists: %v", err)
	}
	if _, err := os.Stat(authorDir); err != nil {
		t.Fatalf("author folder removed while another book remains: %v", err)
	}
	if st, _ = a.LibraryState(); len(st.Books) != 1 || st.Books[0].Path != second.Path {
		t.Fatalf("state after delete = %+v", st.Books)
	}
	if _, err := os.Stat(one); err != nil {
		t.Fatalf("source original removed: %v", err)
	}

	done, err = a.LibraryDelete([]string{second.Path})
	if err != nil || done.Deleted != 1 || len(done.Errors) != 0 {
		t.Fatalf("second delete = %+v err=%v", done, err)
	}
	if _, err := os.Stat(authorDir); !os.IsNotExist(err) {
		t.Fatalf("empty author folder not removed: %v", err)
	}
	if st, _ = a.LibraryState(); len(st.Books) != 0 {
		t.Fatalf("state after second delete = %+v", st.Books)
	}
	if _, err := os.Stat(filepath.Join(root, library.RootMarkerFile)); err != nil {
		t.Fatalf("library root marker removed: %v", err)
	}
}

func TestLibraryDeleteRejectsUnknownAndForeignPaths(t *testing.T) {
	stubTrash(t)
	a, root := setupLibrary(t)
	src := t.TempDir()
	keep := filepath.Join(src, "keep.fb2")
	writeMinimalFB2(t, keep, "Оставить")
	if err := a.LibraryImport([]string{keep}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookPath := st.Books[0].Path

	foreign := filepath.Join(t.TempDir(), "Foreign")
	writeMinimalFB2(t, filepath.Join(foreign, "f.fb2"), "Чужая")
	stray := filepath.Join(root, "Чужая папка")
	if err := os.MkdirAll(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stray, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	done, err := a.LibraryDelete([]string{foreign, stray, root, bookPath})
	if err != nil {
		t.Fatalf("LibraryDelete: %v", err)
	}
	if done.Deleted != 1 || len(done.Errors) != 3 {
		t.Fatalf("done = %+v", done)
	}
	for _, p := range []string{foreign, filepath.Join(foreign, "f.fb2"), stray, root, filepath.Join(root, library.RootMarkerFile)} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must survive: %v", p, err)
		}
	}
	if _, err := os.Stat(bookPath); !os.IsNotExist(err) {
		t.Errorf("book was not deleted: %v", err)
	}
}

func TestLibraryDeleteBulkRemovesAllFormatsAndEmptyAuthorFolder(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	titles := []string{"Первая книга", "Вторая книга", "Третья книга"}
	dirs := map[string]string{}
	for i, title := range titles {
		src := filepath.Join(t.TempDir(), title+".fb2")
		writeMinimalFB2(t, src, title)
		if err := a.LibraryImport([]string{src}); err != nil {
			t.Fatal(err)
		}
		waitLibraryIdle(t, a)
		st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == i+1 })
		var fb2 string
		for _, b := range st.Books {
			if b.Title != title {
				continue
			}
			dirs[title] = b.Path
			for _, f := range b.Formats {
				if f.Format == library.FormatFB2 {
					fb2 = f.Path
				}
			}
		}
		if fb2 == "" {
			t.Fatalf("book %q has no FB2", title)
		}
		if err := a.LibraryConvert([]string{fb2}); err != nil {
			t.Fatal(err)
		}
		waitLibraryIdle(t, a)
		waitLibrary(t, a, func(s *LibraryStateView) bool {
			for _, b := range s.Books {
				if b.Title == title {
					return b.HasFormat(library.FormatEPUB)
				}
			}
			return false
		})
	}

	first, second, keep := dirs[titles[0]], dirs[titles[1]], dirs[titles[2]]
	done, err := a.LibraryDelete([]string{first, second})
	if err != nil {
		t.Fatalf("LibraryDelete: %v", err)
	}
	if done.Deleted != 2 || len(done.Errors) != 0 {
		t.Fatalf("done = %+v, want 2 deleted, no errors", done)
	}
	for _, dir := range []string{first, second} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("bulk-deleted book folder still exists: %s (%v)", dir, err)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("unselected book folder removed: %v", err)
	}
	st, err := a.LibraryState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Books) != 1 || st.Books[0].Path != keep {
		t.Fatalf("books after bulk delete = %+v, want only %q", st.Books, keep)
	}

	done, err = a.LibraryDelete([]string{keep})
	if err != nil || done.Deleted != 1 || len(done.Errors) != 0 {
		t.Fatalf("delete last book = %+v, err=%v", done, err)
	}
	if _, err := os.Stat(filepath.Dir(keep)); !os.IsNotExist(err) {
		t.Errorf("empty author folder was not removed: %v", err)
	}
	st, _ = a.LibraryState()
	if len(st.Books) != 0 {
		t.Errorf("library not empty after deleting all books: %+v", st.Books)
	}
}

func TestLibraryDeleteFilesTrashesLastFormatsInOneOperation(t *testing.T) {
	a, _ := setupLibrary(t)
	fb2Path, epubPath, bookDir := importBookWithFormats(t, a, "Последний формат")
	orig := deleteBookDir
	var calls []string
	deleteBookDir = func(p string) error {
		calls = append(calls, p)
		return errors.New("корзина недоступна")
	}
	t.Cleanup(func() { deleteBookDir = orig })

	done, err := a.LibraryDeleteFiles([]string{bookDir}, []string{"fb2", "epub"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	if done.Deleted != 0 || done.BooksRemoved != 0 || len(done.Errors) != 1 {
		t.Fatalf("done = %+v, want nothing deleted and one error", done)
	}
	if len(calls) != 1 || !strings.EqualFold(cleanAbs(calls[0]), cleanAbs(bookDir)) {
		t.Fatalf("trash calls = %v, want one call for the whole book folder", calls)
	}
	for _, p := range []string{fb2Path, epubPath, bookDir} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must remain when trashing the folder fails: %v", p, err)
		}
	}
}

func TestLibraryDeleteFilesKeepsOtherFormatOnFileError(t *testing.T) {
	a, _ := setupLibrary(t)
	fb2Path, epubPath, bookDir := importBookWithFormats(t, a, "Два формата")
	orig := deleteBookDir
	deleteBookDir = func(p string) error {
		if strings.EqualFold(cleanAbs(p), cleanAbs(fb2Path)) {
			return errors.New("файл занят")
		}
		return os.RemoveAll(p)
	}
	t.Cleanup(func() { deleteBookDir = orig })

	done, err := a.LibraryDeleteFiles([]string{bookDir}, []string{"fb2"})
	if err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	if done.Deleted != 0 || done.BooksRemoved != 0 || len(done.Errors) != 1 {
		t.Fatalf("done = %+v, want zero deleted and one error", done)
	}
	for _, p := range []string{fb2Path, epubPath} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must remain: %v", p, err)
		}
	}
}

func TestLibraryDeleteAbortsWhenIndexRefreshFails(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	src := filepath.Join(t.TempDir(), "book.fb2")
	writeMinimalFB2(t, src, "Книга при сбое индекса")
	if err := a.LibraryImport([]string{src}); err != nil {
		t.Fatal(err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookDir := st.Books[0].Path

	idx := filepath.Join(library.DefaultDir(), "index.json")
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(idx, 0o755); err != nil {
		t.Fatal(err)
	}
	done, err := a.LibraryDelete([]string{bookDir})
	if err == nil {
		t.Fatalf("LibraryDelete succeeded without a fresh index: %+v", done)
	}
	if done.Deleted != 0 {
		t.Errorf("deleted = %d, want 0", done.Deleted)
	}
	if _, statErr := os.Stat(bookDir); statErr != nil {
		t.Errorf("book folder was touched despite index failure: %v", statErr)
	}
}

func TestLibraryDeleteRejectsWhileBusy(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)
	if _, err := a.LibraryDelete(nil); err == nil {
		t.Fatal("empty paths must fail")
	}
	rt := a.libraryRT()
	rt.mu.Lock()
	rt.importing = true
	rt.mu.Unlock()
	_, err := a.LibraryDelete([]string{filepath.Join(t.TempDir(), "x")})
	rt.mu.Lock()
	rt.importing = false
	rt.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "занята") {
		t.Fatalf("busy delete err = %v", err)
	}
}
