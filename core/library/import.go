package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Import statuses reported for each source file.
const (
	ImportAdded     = "added"
	ImportFormat    = "format"
	ImportSkipped   = "skipped"
	ImportError     = "error"
	ImportImporting = "importing"
)

// ImportProgress is emitted before (importing) and after each source file.
type ImportProgress struct {
	Index  int
	Done   int
	Total  int
	Path   string
	Title  string
	Status string
	Error  string
}

// ImportResult is the outcome for one source file.
type ImportResult struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Status  string `json:"status"` // added | format | skipped | error
	Error   string `json:"error,omitempty"`
	BookDir string `json:"bookDir,omitempty"`
}

type probe struct {
	Title         string
	Authors       []string
	Series        string
	SeriesNum     string
	Lang          string
	ISBN          string
	Cover         []byte
	Processed     string
	ProcessedVer  string
	ProcessedDate string
}

type importBook struct {
	book    Book
	formats map[string]Format
}

var illegalNameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
var metaTagRe = regexp.MustCompile(`\s*[\[\{][^\]\}]*[\]\}]\s*`)

var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SafeName turns text into a safe Windows file/folder name component.
func SafeName(s string, maxLen int) string {
	s = illegalNameChars.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, " .")
	if maxLen > 0 {
		if r := []rune(s); len(r) > maxLen {
			s = strings.Trim(string(r[:maxLen]), " .")
		}
	}
	if s == "" || s == "." || s == ".." {
		return ""
	}
	base := s
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if reservedNames[strings.ToUpper(base)] {
		s = "_" + s
	}
	return s
}

// CleanBookTitle strips bracketed tags like "[litres]" or "{fb2}" and a
// trailing "litres"/"ЛитРес" marker from a book title.
func CleanBookTitle(title string) string {
	out := metaTagRe.ReplaceAllString(title, " ")
	out = strings.TrimSpace(out)
	out = strings.TrimSuffix(out, "litres")
	out = strings.TrimSuffix(out, "ЛитРес")
	return strings.TrimSpace(out)
}

// BookFileBase returns the title-derived base name for files in a book folder:
// bracketed tags stripped, unsafe characters removed, fallback to source name.
func BookFileBase(title, sourcePath string) string {
	name := SafeName(CleanBookTitle(title), 120)
	if name == "" {
		name = SafeName(strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath)), 120)
	}
	if name == "" {
		name = "book"
	}
	return name
}

// AuthorDirName returns the folder name for the first author, or "Без автора".
func AuthorDirName(authors []string) string {
	for _, a := range authors {
		if name := SafeName(strings.TrimSpace(a), 80); name != "" {
			return name
		}
	}
	return "Без автора"
}

// CollectImportFiles expands dropped/picked files and folders into a sorted,
// unique list of supported book files. Paths already inside the library root
// are skipped so importing the library into itself cannot duplicate books.
func CollectImportFiles(paths []string, root string) []string {
	rootAbs, _ := filepath.Abs(root)
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = filepath.Clean(p)
		}
		abs = filepath.Clean(abs)
		key := strings.ToLower(abs)
		if seen[key] || isInside(abs, rootAbs) {
			return
		}
		seen[key] = true
		out = append(out, abs)
	}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		abs = filepath.Clean(abs)
		if isInside(abs, rootAbs) {
			continue
		}
		fi, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if !fi.IsDir() {
			if isBookExt(abs) {
				add(abs)
			}
			continue
		}
		_ = filepath.WalkDir(abs, func(cur string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if cur != abs && d.IsDir() {
				if skipDir(d.Name()) || (rootAbs != "" && strings.EqualFold(filepath.Clean(cur), rootAbs)) {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if isBookExt(cur) && !isInside(cur, rootAbs) {
				add(cur)
			}
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

func isInside(path, root string) bool {
	if root == "" {
		return false
	}
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	if strings.EqualFold(path, root) {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func isBookExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".fb2", ".epub":
		return true
	}
	return false
}

func probeFile(path string) (probe, error) {
	p := probe{
		Title: strings.TrimSpace(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))),
		Cover: nil,
	}
	book, err := parseBook(path)
	if err != nil {
		return probe{}, fmt.Errorf("не удалось прочитать файл: %w", err)
	}
	if title := strings.TrimSpace(book.Meta.Title); title != "" {
		p.Title = title
	}
	for _, a := range book.Meta.Authors {
		if name := personName(a); name != "" {
			p.Authors = append(p.Authors, name)
		}
	}
	if seq := book.Meta.Sequence; seq != nil {
		p.Series = strings.TrimSpace(seq.Name)
		p.SeriesNum = strings.TrimSpace(seq.Number)
	}
	p.Lang = strings.TrimSpace(book.Meta.Lang)
	p.ISBN = strings.TrimSpace(book.Meta.ISBN)
	p.Processed = strings.TrimSpace(book.Meta.ProcessedBy)
	if p.Processed != "" {
		parts := strings.SplitN(p.Processed, ";", 2)
		p.ProcessedVer = strings.TrimSpace(parts[0])
		if len(parts) > 1 {
			p.ProcessedDate = strings.TrimSpace(parts[1])
		}
	}
	p.Cover = coverData(book)
	return p, nil
}

func normalizeIdentity(s string) string {
	s = CleanBookTitle(s)
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "ё", "е")
	return strings.Join(strings.Fields(s), " ")
}

func normalizeISBN(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == 'x' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstAuthor(authors []string) string {
	if len(authors) == 0 {
		return ""
	}
	return authors[0]
}

// Import copies source files into root, arranging them as
// <author>/<title> (<id>)/<title>.<ext>. Existing files are never overwritten:
// an exact duplicate is skipped, a missing format is added to the matching book,
// and a different file with the same format becomes a new book with a new id.
func Import(ctx context.Context, root string, existing []Entry, files []string, progress func(ImportProgress)) []ImportResult {
	root = filepath.Clean(root)
	books := Aggregate(existing)
	state := make([]importBook, 0, len(books))
	nextNum := 1
	for _, b := range books {
		ib := importBook{book: b, formats: map[string]Format{}}
		for _, f := range b.Formats {
			ib.formats[f.Format] = f
		}
		state = append(state, ib)
		if b.Num >= nextNum {
			nextNum = b.Num + 1
		}
	}
	results := make([]ImportResult, 0, len(files))
	total := len(files)

	for i, src := range files {
		title := strings.TrimSpace(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
		if ctx.Err() != nil {
			break
		}
		emit := func(status, errMsg string) {
			if progress != nil {
				progress(ImportProgress{Index: i + 1, Done: i + 1, Total: total, Path: src, Title: title, Status: status, Error: errMsg})
			}
		}
		fail := func(err error) {
			results = append(results, ImportResult{Path: src, Title: title, Status: ImportError, Error: err.Error()})
			emit(ImportError, err.Error())
		}
		emit(ImportImporting, "")
		// Unreadable books are rejected: only files litagent can parse are
		// copied into the managed storage.
		p, perr := probeFile(src)
		if perr != nil {
			fail(perr)
			continue
		}
		if p.Title != "" {
			title = p.Title
		}

		format := formatOf(src)
		authorDirName := AuthorDirName(p.Authors)
		base := BookFileBase(p.Title, src)

		// Existing candidates with the same identity.
		var candidates []int
		for idx := range state {
			if sameBookIdentity(state[idx].book, p, title) {
				candidates = append(candidates, idx)
			}
		}
		// Exact duplicate already present in any matching book.
		dup := false
		for _, idx := range candidates {
			if f, ok := state[idx].formats[format]; ok && sameContent(f.Path, src) {
				dup = true
				break
			}
		}
		if dup {
			results = append(results, ImportResult{Path: src, Title: title, Status: ImportSkipped})
			emit(ImportSkipped, "")
			continue
		}
		// Add the format to a matching book that does not have it yet.
		targetIdx := -1
		for _, idx := range candidates {
			if _, has := state[idx].formats[format]; has {
				continue
			}
			existingBase := formatBase(state[idx].book)
			if existingBase == "" {
				existingBase = base
			}
			target := filepath.Join(state[idx].book.Path, existingBase+"."+format)
			if _, err := os.Stat(target); err == nil {
				continue
			}
			targetIdx = idx
			break
		}
		if targetIdx >= 0 {
			ib := &state[targetIdx]
			existingBase := formatBase(ib.book)
			if existingBase == "" {
				existingBase = base
			}
			target := filepath.Join(ib.book.Path, existingBase+"."+format)
			if err := copyFileAtomic(ctx, src, target); err != nil {
				if ctx.Err() != nil {
					break
				}
				fail(err)
				continue
			}
			saveBookSidecars(ib.book.Path, p, ib.book.HasCover)
			f := formatFromProbe(format, target, p)
			ib.formats[format] = f
			ib.book.Formats = append(ib.book.Formats, f)
			if !ib.book.HasCover && len(p.Cover) > 0 {
				ib.book.HasCover = true
			}
			results = append(results, ImportResult{Path: src, Title: ib.book.Title, Status: ImportFormat, BookDir: ib.book.Path})
			emit(ImportFormat, "")
			continue
		}

		// Create a new book folder with a fresh id.
		authorDir := resolveAuthorDir(root, authorDirName)
		if err := os.MkdirAll(filepath.Join(root, authorDir), 0o755); err != nil {
			fail(err)
			continue
		}
		bookDir, num, err := allocateBookDir(filepath.Join(root, authorDir), base, &nextNum)
		if err != nil {
			fail(err)
			continue
		}
		tmp, err := os.MkdirTemp(filepath.Join(root, authorDir), ".tmp-import-*")
		if err != nil {
			fail(err)
			continue
		}
		target := filepath.Join(tmp, base+"."+format)
		if err := copyFileAtomic(ctx, src, target); err != nil {
			_ = os.RemoveAll(tmp)
			if ctx.Err() != nil {
				break
			}
			fail(err)
			continue
		}
		saveBookSidecars(tmp, p, false)
		if err := os.Rename(tmp, bookDir); err != nil {
			_ = os.RemoveAll(tmp)
			fail(err)
			continue
		}
		f := formatFromProbe(format, filepath.Join(bookDir, base+"."+format), p)
		nb := Book{
			ID:            EntryID(bookDir),
			Num:           num,
			Path:          bookDir,
			AuthorDir:     authorDir,
			Title:         title,
			Authors:       append([]string{}, p.Authors...),
			Series:        p.Series,
			SeriesNum:     p.SeriesNum,
			Lang:          p.Lang,
			ISBN:          p.ISBN,
			HasCover:      len(p.Cover) > 0,
			Processed:     p.Processed,
			ProcessedVer:  p.ProcessedVer,
			ProcessedDate: p.ProcessedDate,
			Formats:       []Format{f},
		}
		if nb.Authors == nil {
			nb.Authors = []string{}
		}
		state = append(state, importBook{book: nb, formats: map[string]Format{format: f}})
		results = append(results, ImportResult{Path: src, Title: title, Status: ImportAdded, BookDir: bookDir})
		emit(ImportAdded, "")
	}
	return results
}

func sameBookIdentity(b Book, p probe, title string) bool {
	if a, c := normalizeISBN(b.ISBN), normalizeISBN(p.ISBN); a != "" && c != "" {
		return a == c
	}
	return normalizeIdentity(b.Title) == normalizeIdentity(title) &&
		normalizeIdentity(firstAuthor(b.Authors)) == normalizeIdentity(firstAuthor(p.Authors))
}

func formatFromProbe(format, path string, p probe) Format {
	return Format{
		Format:        format,
		Path:          path,
		Processed:     p.Processed,
		ProcessedVer:  p.ProcessedVer,
		ProcessedDate: p.ProcessedDate,
	}
}

// formatBase returns the shared file base name of a book's formats.
func formatBase(b Book) string {
	for _, f := range b.Formats {
		if f.Path != "" {
			return strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
		}
	}
	return ""
}

func resolveAuthorDir(root, want string) string {
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.EqualFold(e.Name(), want) {
				return e.Name()
			}
		}
	}
	return want
}

func allocateBookDir(authorDir, base string, nextNum *int) (string, int, error) {
	for {
		num := *nextNum
		*nextNum = num + 1
		dir := filepath.Join(authorDir, fmt.Sprintf("%s (%d)", base, num))
		_, err := os.Stat(dir)
		if os.IsNotExist(err) {
			return dir, num, nil
		}
		if err != nil {
			return "", 0, err
		}
	}
}

func copyFileAtomic(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-copy-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	buf := make([]byte, 256*1024)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		cleanup = false
		return err
	}
	cleanup = false
	return nil
}

func sameContent(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil || sa.Size() != sb.Size() {
		return false
	}
	ha, err := fileHash(a)
	if err != nil {
		return false
	}
	hb, err := fileHash(b)
	return err == nil && ha == hb
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// saveBookSidecars writes metadata.opf if missing and cover.jpg when the book
// has no cover yet and the imported file carries one.
func saveBookSidecars(bookDir string, p probe, hasCover bool) {
	opfPath := filepath.Join(bookDir, "metadata.opf")
	if _, err := os.Stat(opfPath); os.IsNotExist(err) {
		_ = writeTextAtomic(opfPath, buildMetadataOPF(p))
	}
	if !hasCover && len(p.Cover) > 0 {
		_ = writeCoverAtomic(filepath.Join(bookDir, "cover.jpg"), p.Cover)
	}
}

func writeTextAtomic(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func writeCoverAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-cover-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	tmp.Close()
	if !saveBookCover(data, tmpName) {
		_ = os.Remove(tmpName)
		return fmt.Errorf("не удалось сохранить обложку")
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// buildMetadataOPF renders a small portable metadata sidecar for a book folder.
func buildMetadataOPF(p probe) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n")
	b.WriteString("<package xmlns=\"http://www.idpf.org/2007/opf\" version=\"3.0\" unique-identifier=\"bookid\">\n")
	b.WriteString("  <metadata xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n")
	b.WriteString("    <dc:identifier id=\"bookid\">urn:litagent:" + EntryID(p.Title+"|"+strings.Join(p.Authors, ",")) + "</dc:identifier>\n")
	b.WriteString("    <dc:title>" + xmlEscape(p.Title) + "</dc:title>\n")
	for _, a := range p.Authors {
		b.WriteString("    <dc:creator>" + xmlEscape(a) + "</dc:creator>\n")
	}
	if p.Lang != "" {
		b.WriteString("    <dc:language>" + xmlEscape(p.Lang) + "</dc:language>\n")
	}
	if p.ISBN != "" {
		b.WriteString("    <dc:identifier>urn:isbn:" + xmlEscape(p.ISBN) + "</dc:identifier>\n")
	}
	if p.Series != "" {
		b.WriteString("    <meta property=\"belongs-to-collection\" id=\"series\">" + xmlEscape(p.Series) + "</meta>\n")
		if p.SeriesNum != "" {
			b.WriteString("    <meta refines=\"#series\" property=\"group-position\">" + xmlEscape(p.SeriesNum) + "</meta>\n")
		}
	}
	b.WriteString("  </metadata>\n")
	b.WriteString("</package>\n")
	return b.String()
}
