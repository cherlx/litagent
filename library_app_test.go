package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litagent/core/library"
)

func waitLibrary(t *testing.T, a *App, cond func(*LibraryStateView) bool) *LibraryStateView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		st, err := a.LibraryState()
		if err != nil {
			t.Fatalf("LibraryState: %v", err)
		}
		if cond(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("library condition not met; state=%+v", st)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func waitLibraryIdle(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		rt := a.libraryRT()
		rt.mu.Lock()
		busy := rt.scanning || rt.importing || rt.converting || rt.deleting
		rt.mu.Unlock()
		if !busy {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("library stayed busy")
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func setupLibrary(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv("LITAGENT_DATA", t.TempDir())
	root := filepath.Join(t.TempDir(), "litagent Library")
	t.Setenv("LITAGENT_LIBRARY", root)
	return NewApp(), root
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryStartsEmptyOnDefaultRoot(t *testing.T) {
	a, root := setupLibrary(t)
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return s.Stats.Total == 0 })
	if st.Root != root || len(st.Books) != 0 {
		t.Fatalf("initial state = %+v", st)
	}
	if !library.IsLibraryRoot(root) {
		t.Fatalf("library.json marker not created in %s", root)
	}
	if err := a.LibrarySetPrefs("list", "size"); err != nil {
		t.Fatal(err)
	}
	st, _ = a.LibraryState()
	if st.View != "list" || st.Sort != "size" {
		t.Fatalf("prefs = view:%s sort:%s", st.View, st.Sort)
	}
}

func TestLibraryImportGroupsFormatsAndSkipsDuplicates(t *testing.T) {
	a, root := setupLibrary(t)
	src := t.TempDir()
	fb2 := filepath.Join(src, "source.fb2")
	copyFile(t, sampleFB2, fb2)
	epubPath := writeSampleEPUB(t, src, "source.epub")

	if err := a.LibraryImport([]string{fb2, epubPath}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	b := st.Books[0]
	if !b.HasFormat(library.FormatFB2) || !b.HasFormat(library.FormatEPUB) || b.NeedsConvert() {
		t.Fatalf("book formats = %+v", b.Formats)
	}
	if st.Stats.FB2 != 1 || st.Stats.EPUB != 1 || st.Stats.NeedConvert != 0 || st.Stats.Total != 1 {
		t.Fatalf("stats = %+v", st.Stats)
	}
	// Both files, sidecars and the marker live inside the managed root.
	if !strings.HasPrefix(b.Path, root) {
		t.Fatalf("book dir outside root: %s", b.Path)
	}
	for _, name := range []string{"metadata.opf", "cover.jpg"} {
		if _, err := os.Stat(filepath.Join(b.Path, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, library.RootMarkerFile)); err != nil {
		t.Fatalf("root marker missing: %v", err)
	}
	uri, err := a.LibraryCover(b.ID)
	if err != nil || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("cover uri prefix = %q err=%v", uri[:min(len(uri), 40)], err)
	}
	// Originals are untouched.
	if _, err := os.Stat(fb2); err != nil {
		t.Fatalf("source file disappeared: %v", err)
	}
	// Re-importing the same files copies nothing and creates no second book.
	if err := a.LibraryImport([]string{fb2, epubPath}); err != nil {
		t.Fatal(err)
	}
	waitLibraryIdle(t, a)
	st, _ = a.LibraryState()
	if len(st.Books) != 1 {
		t.Fatalf("duplicate import created books: %+v", st.Books)
	}
}

func TestLibraryRescanPicksUpExternalRemoval(t *testing.T) {
	a, _ := setupLibrary(t)
	src := t.TempDir()
	fb2 := filepath.Join(src, "source.fb2")
	writeMinimalFB2(t, fb2, "Книга для удаления")
	if err := a.LibraryImport([]string{fb2}); err != nil {
		t.Fatal(err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	if err := os.RemoveAll(st.Books[0].Path); err != nil {
		t.Fatal(err)
	}
	if err := a.LibraryRescan(); err != nil {
		t.Fatalf("LibraryRescan: %v", err)
	}
	waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 0 })
	waitLibraryIdle(t, a)
}

func TestExportBaseName(t *testing.T) {
	cases := []struct{ title, src, want string }{
		{"Книга [litres]", `C:\Books\source.fb2`, "Книга"},
		{"", `C:\Books\source book.fb2`, "source book"},
		{"  ", `/tmp/a.epub`, "a"},
	}
	for _, c := range cases {
		if got := exportBaseName(c.title, c.src); got != c.want {
			t.Errorf("exportBaseName(%q,%q)=%q want %q", c.title, c.src, got, c.want)
		}
	}
}
