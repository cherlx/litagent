package library

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litagent/core/epub"
	"litagent/core/fb2"
)

const sampleFB2 = "../fb2/testdata/sample.fb2"

func copySample(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(sampleFB2)
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeBuiltEPUB(t *testing.T, dir, name, version string) string {
	t.Helper()
	raw, err := os.ReadFile(sampleFB2)
	if err != nil {
		t.Fatal(err)
	}
	book, err := fb2.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{Version: version}, &buf); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspectAndThumbnail(t *testing.T) {
	dir := t.TempDir()
	covers := filepath.Join(dir, "covers")
	bookPath := copySample(t, dir, "sample.fb2")

	e := Inspect(bookPath, covers)
	if e.Err != "" {
		t.Fatalf("unexpected Err: %s", e.Err)
	}
	if e.Format != FormatFB2 || e.Title == "" || len(e.Authors) == 0 {
		t.Fatalf("bad metadata: %+v", e)
	}
	if !e.HasCover || e.ThumbKey == "" {
		t.Fatalf("cover not extracted: %+v", e)
	}
	info, err := os.Stat(filepath.Join(covers, e.ThumbKey+".jpg"))
	if err != nil || info.Size() == 0 {
		t.Fatalf("thumbnail missing: %v", err)
	}
	if e.Processed != "" {
		t.Fatalf("FB2 should not have a processed stamp: %q", e.Processed)
	}
}

func TestInspectProcessedEPUB(t *testing.T) {
	dir := t.TempDir()
	covers := filepath.Join(dir, "covers")
	p := writeBuiltEPUB(t, dir, "book.epub", "v1.7.0")

	e := Inspect(p, covers)
	if e.Err != "" {
		t.Fatalf("inspect: %s", e.Err)
	}
	if e.Format != FormatEPUB || e.Processed == "" || e.ProcessedVer != "v1.7.0" || e.ProcessedDate == "" {
		t.Fatalf("processed stamp not parsed: %+v", e)
	}
}

func TestInspectBrokenAndNoCover(t *testing.T) {
	dir := t.TempDir()
	covers := filepath.Join(dir, "covers")
	bad := filepath.Join(dir, "broken.epub")
	if err := os.WriteFile(bad, []byte("not an epub"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := Inspect(bad, covers)
	if e.Err == "" || e.Title != "broken" || e.Format != FormatEPUB {
		t.Fatalf("broken entry = %+v", e)
	}

	noCover := filepath.Join(dir, "plain.fb2")
	src := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description><title-info><book-title>Без обложки</book-title><lang>ru</lang></title-info></description>
<body><section><title><p>Глава</p></title><p>Текст.</p></section></body>
</FictionBook>`
	if err := os.WriteFile(noCover, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	e = Inspect(noCover, covers)
	if e.Err != "" || e.HasCover || e.Title != "Без обложки" {
		t.Fatalf("plain entry = %+v", e)
	}
}

// makeBookDir creates the managed layout root/<author>/<folder>/<file>.
func makeBookDir(t *testing.T, root, author, folder, name string) string {
	t.Helper()
	dir := filepath.Join(root, author, folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return copySample(t, dir, name)
}

func TestScanManagedLayoutIncrementalAndCancellation(t *testing.T) {
	dir := t.TempDir()
	covers := filepath.Join(dir, "covers")
	root := filepath.Join(dir, "library")
	p := makeBookDir(t, root, "Лев Толстой", "Война и мир (15)", "Война и мир.fb2")
	// Files outside <author>/<book>/<file> are ignored.
	copySample(t, filepath.Join(root, "loose"), "loose.fb2")
	copySample(t, filepath.Join(root, ".hidden", "A", "B (1)"), "hidden.fb2")

	first, ok := Scan(context.Background(), root, nil, covers, nil)
	if !ok || len(first) != 1 || first[0].Err != "" {
		t.Fatalf("first scan = %+v ok=%v", first, ok)
	}
	books := Aggregate(first)
	if len(books) != 1 || books[0].Num != 15 || books[0].AuthorDir != "Лев Толстой" ||
		!books[0].HasFormat(FormatFB2) || !books[0].NeedsConvert() {
		t.Fatalf("aggregate = %+v", books)
	}

	// Same path+size+mtime: the cached entry is reused without re-reading.
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), len(raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	second, ok := Scan(context.Background(), root, first, covers, nil)
	if !ok || len(second) != 1 || second[0].Err != "" || second[0].ID != first[0].ID {
		t.Fatalf("unchanged file should reuse cache: %+v ok=%v", second, ok)
	}

	// Changed mtime forces a re-read and reports the broken file.
	later := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	third, ok := Scan(context.Background(), root, second, covers, nil)
	if !ok || len(third) != 1 || third[0].Err == "" {
		t.Fatalf("changed broken file = %+v ok=%v", third, ok)
	}

	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	fourth, ok := Scan(context.Background(), root, third, covers, nil)
	if !ok || len(fourth) != 0 {
		t.Fatalf("removed file still listed: %+v ok=%v", fourth, ok)
	}

	makeBookDir(t, root, "Лев Толстой", "Война и мир (15)", "Война и мир.fb2")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, completed := Scan(ctx, root, nil, covers, nil); completed {
		t.Fatal("cancelled scan reported completed")
	}
}

// A rewrite within the same Unix second (different nanoseconds) and with the
// same size must still be re-inspected: the cache compares nanosecond mtimes.
func TestScanDetectsRewriteWithinSameSecond(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "library")
	covers := filepath.Join(dir, "covers")
	p := filepath.Join(root, "A", "B (1)", "b.fb2")
	const tpl = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><book-title>%s</book-title><lang>ru</lang></title-info></description>
<body><section><p>Текст.</p></section></body>
</FictionBook>`
	write := func(title string, mtime time.Time) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(tpl, "%s", title, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	write("Книга 1", time.Unix(1700000000, 100_000_000))
	first, ok := Scan(context.Background(), root, nil, covers, nil)
	if !ok || len(first) != 1 || first[0].Title != "Книга 1" {
		t.Fatalf("first = %+v ok=%v", first, ok)
	}
	// Same size, same Unix second, different nanoseconds.
	write("Книга 2", time.Unix(1700000000, 900_000_000))
	second, ok := Scan(context.Background(), root, first, covers, nil)
	if !ok || len(second) != 1 || second[0].Title != "Книга 2" {
		t.Fatalf("same-second rewrite not detected: %+v ok=%v", second, ok)
	}
}

// A book folder with two files of the same format (a leftover fixed copy or an
// extra export) must still yield one format per type, preferring the readable,
// processed and newest file.
func TestAggregateKeepsOneFilePerFormat(t *testing.T) {
	dir := filepath.Join("lib", "Автор", "Книга (1)")
	oldEPUB := filepath.Join(dir, "Книга.epub")
	fixedEPUB := filepath.Join(dir, "Книга.litagent-fixed.epub")
	fb2 := filepath.Join(dir, "Книга.fb2")
	books := Aggregate([]Entry{
		{Path: oldEPUB, Format: FormatEPUB, Title: "Книга", Size: 100, ModTime: 100},
		{Path: fixedEPUB, Format: FormatEPUB, Title: "Книга", Size: 200, ModTime: 200, Processed: "v1.7.0;2026-12-28", ProcessedVer: "v1.7.0"},
		{Path: fb2, Format: FormatFB2, Title: "Книга", Size: 50, ModTime: 50},
	})
	if len(books) != 1 {
		t.Fatalf("books = %+v", books)
	}
	b := books[0]
	if len(b.Formats) != 2 || b.Formats[0].Format != FormatFB2 || b.Formats[1].Format != FormatEPUB {
		t.Fatalf("formats = %+v", b.Formats)
	}
	if b.Formats[1].Path != fixedEPUB {
		t.Errorf("kept EPUB = %q, want %q", b.Formats[1].Path, fixedEPUB)
	}
	if b.ProcessedVer != "v1.7.0" || b.Size != 250 {
		t.Errorf("processed=%q size=%d", b.ProcessedVer, b.Size)
	}
}

func TestScanProgress(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "library")
	makeBookDir(t, root, "A", "B (1)", "b.fb2")
	var last Progress
	entries, ok := Scan(context.Background(), root, nil, filepath.Join(dir, "covers"), func(p Progress) { last = p })
	if !ok || len(entries) != 1 {
		t.Fatalf("entries = %d ok=%v", len(entries), ok)
	}
	if last.Total != 1 || last.Cur != 1 || last.File != "b.fb2" || last.RootPath != filepath.Clean(root) {
		t.Fatalf("progress = %+v", last)
	}
}

func TestStoreRoundTripAndRootMarker(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	st := Settings{LibraryPath: filepath.Join(dir, "lib"), View: "list", Sort: "size"}
	if err := s.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadSettings()
	if err != nil || got.LibraryPath != filepath.Join(dir, "lib") || got.View != "list" || got.Sort != "size" {
		t.Fatalf("settings = %+v err=%v", got, err)
	}
	root := filepath.Join(dir, "lib")
	if err := s.EnsureRoot(root); err != nil {
		t.Fatal(err)
	}
	if !IsLibraryRoot(root) || DirIsEmpty(root) {
		t.Fatal("root marker not created")
	}
	entries := []Entry{{ID: "e1", Path: filepath.Join(root, "A", "B (1)", "b.fb2"), Title: "A", Format: FormatFB2}}
	if err := s.SaveEntries(root, entries); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.LoadEntries(root)
	if err != nil || len(loaded) != 1 {
		t.Fatalf("loaded = %+v err=%v", loaded, err)
	}
	if other, _ := s.LoadEntries(filepath.Join(dir, "other")); len(other) != 0 {
		t.Fatal("cache for another root must be ignored")
	}
	// Incompatible cache version resets entries but keeps settings.
	raw, _ := json.Marshal(Index{Version: CacheVersion + 1, Root: root, Entries: entries})
	if err := os.WriteFile(filepath.Join(dir, indexFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.LoadEntries(root); len(got) != 0 {
		t.Fatalf("incompatible index = %+v", got)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	if len(matches) != 0 {
		t.Fatalf("temp files left behind: %v", matches)
	}
	if !strings.Contains(mustRead(t, filepath.Join(dir, settingsFile)), `"libraryPath"`) {
		t.Fatal("settings file missing libraryPath")
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestComputeStatsBooks(t *testing.T) {
	books := []Book{
		{Formats: []Format{{Format: FormatFB2}}, Authors: []string{"A"}, Warnings: []string{"w"}},
		{Formats: []Format{{Format: FormatFB2}, {Format: FormatEPUB}}, Authors: []string{"A", "B"}, Series: "S", HasCover: true, Processed: "v1;d"},
	}
	st := ComputeStats(books)
	if st.Total != 2 || st.Authors != 2 || st.Series != 1 || st.FB2 != 2 || st.EPUB != 1 ||
		st.NeedConvert != 1 || st.NoCover != 1 || st.Warned != 1 || st.Processed != 1 {
		t.Fatalf("stats = %+v", st)
	}
}

func TestImportCopiesFormatsAndDeduplicates(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	srcDir := t.TempDir()
	fb2Path := copySample(t, srcDir, "source.fb2")
	epubPath := writeBuiltEPUB(t, srcDir, "source.epub", "v1.7.0")
	beforeFB2, _ := os.ReadFile(fb2Path)

	if err := NewStore(t.TempDir()).EnsureRoot(root); err != nil {
		t.Fatal(err)
	}
	results := Import(context.Background(), root, nil, []string{fb2Path, epubPath}, nil)
	if len(results) != 2 || results[0].Status != ImportAdded || results[1].Status != ImportFormat {
		t.Fatalf("results = %+v", results)
	}
	// One author folder and one book folder with both formats + sidecars.
	authorDirs, _ := os.ReadDir(root)
	var author string
	for _, e := range authorDirs {
		if e.IsDir() {
			author = e.Name()
		}
	}
	if author == "" {
		t.Fatal("author folder missing")
	}
	bookDirs, _ := os.ReadDir(filepath.Join(root, author))
	if len(bookDirs) != 1 || !bookDirs[0].IsDir() || !strings.HasSuffix(bookDirs[0].Name(), " (1)") {
		t.Fatalf("book dirs = %+v", bookDirs)
	}
	bookDir := filepath.Join(root, author, bookDirs[0].Name())
	base := StripBookNum(bookDirs[0].Name())
	for _, name := range []string{base + ".fb2", base + ".epub", "metadata.opf", "cover.jpg"} {
		if fi, err := os.Stat(filepath.Join(bookDir, name)); err != nil || fi.Size() == 0 {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	opF := mustRead(t, filepath.Join(bookDir, "metadata.opf"))
	if !strings.Contains(opF, "<dc:title>") || !strings.Contains(opF, author) {
		t.Errorf("metadata.opf = %s", opF)
	}
	afterFB2, _ := os.ReadFile(fb2Path)
	if string(beforeFB2) != string(afterFB2) {
		t.Fatal("source file was modified")
	}
	// Second import of the same files is skipped, not duplicated.
	entries, _ := Scan(context.Background(), root, nil, filepath.Join(t.TempDir(), "covers"), nil)
	again := Import(context.Background(), root, entries, []string{fb2Path, epubPath}, nil)
	if len(again) != 2 || again[0].Status != ImportSkipped || again[1].Status != ImportSkipped {
		t.Fatalf("second results = %+v", again)
	}
	// Another file with the same format but different content becomes a new book with a new id.
	alt := filepath.Join(srcDir, "alt.fb2")
	raw := append([]byte("<!-- different -->\n"), beforeFB2...)
	if err := os.WriteFile(alt, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	third := Import(context.Background(), root, entries, []string{alt}, nil)
	if len(third) != 1 || third[0].Status != ImportAdded || third[0].BookDir == bookDir || !strings.HasSuffix(third[0].BookDir, " (2)") {
		t.Fatalf("third results = %+v", third)
	}
}

func TestImportRejectsUnreadableFiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	srcDir := t.TempDir()
	badFB2 := filepath.Join(srcDir, "broken.fb2")
	badEPUB := filepath.Join(srcDir, "broken.epub")
	if err := os.WriteFile(badFB2, []byte("not fb2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badEPUB, []byte("not an epub"), 0o644); err != nil {
		t.Fatal(err)
	}
	results := Import(context.Background(), root, nil, []string{badFB2, badEPUB}, nil)
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	for _, r := range results {
		if r.Status != ImportError || !strings.Contains(r.Error, "не удалось прочитать файл") || r.BookDir != "" {
			t.Errorf("unreadable file result = %+v", r)
		}
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("library root was created for unreadable files: %v", err)
	}
}

func TestImportSanitizesReservedNames(t *testing.T) {
	root := filepath.Join(t.TempDir(), "library")
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "source.fb2")
	const fb2 = `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><book-title>CON</book-title><lang>ru</lang></title-info></description>
<body><section><p>Текст.</p></section></body>
</FictionBook>`
	if err := os.WriteFile(src, []byte(fb2), 0o644); err != nil {
		t.Fatal(err)
	}
	results := Import(context.Background(), root, nil, []string{src}, nil)
	if len(results) != 1 || results[0].Status != ImportAdded {
		t.Fatalf("results = %+v", results)
	}
	entries, ok := Scan(context.Background(), root, nil, filepath.Join(t.TempDir(), "covers"), nil)
	if !ok || len(entries) != 1 || entries[0].Err != "" {
		t.Fatalf("scan = %+v ok=%v", entries, ok)
	}
	if filepath.Base(entries[0].Path) != "_CON.fb2" {
		t.Fatalf("reserved file name was not sanitized: %s", entries[0].Path)
	}
	books := Aggregate(entries)
	if len(books) != 1 || books[0].AuthorDir != "Без автора" {
		t.Fatalf("books = %+v", books)
	}
	if base := filepath.Base(books[0].Path); !strings.HasPrefix(base, "_CON (") {
		t.Fatalf("reserved folder name was not sanitized: %s", books[0].Path)
	}
}

func TestCollectImportFilesSkipsLibraryAndHidden(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "library")
	src := filepath.Join(base, "incoming")
	copySample(t, src, "a.fb2")
	copySample(t, filepath.Join(src, ".hidden"), "h.fb2")
	if err := os.WriteFile(filepath.Join(src, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	makeBookDir(t, root, "A", "B (1)", "b.fb2")

	files := CollectImportFiles([]string{src, root}, root)
	if len(files) != 1 || filepath.Base(files[0]) != "a.fb2" {
		t.Fatalf("files = %v", files)
	}
	if got := CollectImportFiles([]string{filepath.Join(root, "A", "B (1)", "b.fb2")}, root); len(got) != 0 {
		t.Fatalf("file inside library must be skipped: %v", got)
	}
}

func TestSafeName(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Лев Толстой", "Лев Толстой"},
		{`A/B:C*D?`, "A B C D"},
		{"CON", "_CON"},
		{"con.txt", "_con.txt"},
		{"  name.  ", "name"},
		{`<>`, ""},
	}
	for _, c := range cases {
		if got := SafeName(c.in, 80); got != c.want {
			t.Errorf("SafeName(%q)=%q want %q", c.in, got, c.want)
		}
	}
	if got := BookFileBase("Книга [litres]", "source.fb2"); got != "Книга" {
		t.Errorf("BookFileBase = %q", got)
	}
}
