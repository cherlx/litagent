// Package library manages a litagent book storage: books are copied into
// <root>/<author>/<title> (<id>)/<title>.<format>, with per-book metadata.opf
// and cover.jpg. The package also scans that storage into a rebuildable cache.
package library

import (
	"crypto/sha1"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	// CacheVersion is the version of the rebuildable index cache.
	CacheVersion = 3
	// SchemaVersion is the version written to the library root marker.
	SchemaVersion = 1

	FormatFB2  = "fb2"
	FormatEPUB = "epub"

	RootMarkerFile = "library.json"
)

var bookNumRe = regexp.MustCompile(` \((\d+)\)$`)

// Entry is the inspected metadata of one book file (an index cache record).
type Entry struct {
	ID            string   `json:"id"`
	Path          string   `json:"path"`
	Format        string   `json:"format"` // "fb2" or "epub"
	Size          int64    `json:"size"`
	ModTime       int64    `json:"modTime"`     // Unix seconds
	ModTimeNano   int64    `json:"modTimeNano"` // Unix nanoseconds, cache freshness
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	Series        string   `json:"series"`
	SeriesNum     string   `json:"seriesNum"`
	Lang          string   `json:"lang"`
	ISBN          string   `json:"isbn"`
	HasCover      bool     `json:"hasCover"`
	ThumbKey      string   `json:"thumbKey"`
	Processed     string   `json:"processed"` // raw "version;YYYY-MM-DD" EPUB stamp
	ProcessedVer  string   `json:"processedVer"`
	ProcessedDate string   `json:"processedDate"`
	Warnings      []string `json:"warnings"`
	Err           string   `json:"err"`
}

// Format is one file format belonging to a book.
type Format struct {
	Format        string   `json:"format"` // "fb2" or "epub"
	Path          string   `json:"path"`
	Size          int64    `json:"size"`
	ModTime       int64    `json:"modTime"`
	Processed     string   `json:"processed"`
	ProcessedVer  string   `json:"processedVer"`
	ProcessedDate string   `json:"processedDate"`
	Warnings      []string `json:"warnings"`
	Err           string   `json:"err"`
}

// Book is one folder in the managed library; all its formats share metadata.
type Book struct {
	ID            string   `json:"id"`
	Num           int      `json:"num"`  // stable number from "<title> (<num>)" folder
	Path          string   `json:"path"` // book folder
	AuthorDir     string   `json:"authorDir"`
	Title         string   `json:"title"`
	Authors       []string `json:"authors"`
	Series        string   `json:"series"`
	SeriesNum     string   `json:"seriesNum"`
	Lang          string   `json:"lang"`
	ISBN          string   `json:"isbn"`
	HasCover      bool     `json:"hasCover"`
	ThumbKey      string   `json:"thumbKey"`
	Processed     string   `json:"processed"`
	ProcessedVer  string   `json:"processedVer"`
	ProcessedDate string   `json:"processedDate"`
	Warnings      []string `json:"warnings"`
	Err           string   `json:"err"`
	Formats       []Format `json:"formats"`
	Size          int64    `json:"size"`
	ModTime       int64    `json:"modTime"`
}

// Settings is persisted to settings.json in the app cache directory.
type Settings struct {
	Version     int    `json:"version"`
	LibraryPath string `json:"libraryPath"` // explicit root; empty means auto-detect
	View        string `json:"view"`        // "grid" or "list"
	Sort        string `json:"sort"`
}

// Index is the rebuildable cache persisted to index.json.
type Index struct {
	Version int     `json:"version"`
	Root    string  `json:"root"`
	Entries []Entry `json:"entries"`
}

// Stats are aggregate counts for the library rail and slices.
type Stats struct {
	Total       int   `json:"total"`
	Authors     int   `json:"authors"`
	Series      int   `json:"series"`
	FB2         int   `json:"fb2"`
	EPUB        int   `json:"epub"`
	NeedConvert int   `json:"needConvert"`
	NoCover     int   `json:"noCover"`
	Warned      int   `json:"warned"`
	Processed   int   `json:"processed"`
	ReadErrors  int   `json:"readErrors"`
	Size        int64 `json:"size"`
}

// EntryID returns a stable id derived from the cleaned file or folder path.
func EntryID(path string) string {
	return shortHash(strings.ToLower(filepath.Clean(path)))
}

func shortHash(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:8])
}

// BookNum returns the numeric id encoded as the trailing " (N)" of a book folder.
func BookNum(dir string) int {
	m := bookNumRe.FindStringSubmatch(filepath.Base(filepath.Clean(dir)))
	if len(m) != 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// StripBookNum removes the trailing " (N)" suffix from a book folder name.
func StripBookNum(name string) string {
	return strings.TrimSpace(bookNumRe.ReplaceAllString(name, ""))
}

// HasFormat reports whether the book has a format file (e.g. "fb2", "epub").
func (b Book) HasFormat(format string) bool {
	for _, f := range b.Formats {
		if f.Format == format {
			return true
		}
	}
	return false
}

// NeedsConvert reports whether the book has FB2 but no EPUB yet.
func (b Book) NeedsConvert() bool {
	return b.HasFormat(FormatFB2) && !b.HasFormat(FormatEPUB)
}

// Aggregate groups per-file entries into books by their containing folder.
// Folder-related fields are filled from the path; callers scan a library root
// where files live at <author>/<book>/<file>.
func Aggregate(entries []Entry) []Book {
	byDir := map[string][]Entry{}
	for _, e := range entries {
		dir := filepath.Dir(e.Path)
		byDir[dir] = append(byDir[dir], e)
	}
	books := make([]Book, 0, len(byDir))
	for dir, files := range byDir {
		books = append(books, aggregateOne(dir, files))
	}
	sort.Slice(books, func(i, j int) bool {
		a, b := strings.ToLower(books[i].Title), strings.ToLower(books[j].Title)
		if a != b {
			return a < b
		}
		return strings.ToLower(books[i].Path) < strings.ToLower(books[j].Path)
	})
	return books
}

func aggregateOne(dir string, files []Entry) Book {
	// Display formats FB2 then EPUB; pick metadata from a readable EPUB first.
	sort.Slice(files, func(i, j int) bool {
		fi, fj := files[i].Format, files[j].Format
		if fi != fj {
			return fi == FormatFB2
		}
		return files[i].Path < files[j].Path
	})
	// One file per format: a book folder normally holds at most one FB2 and one
	// EPUB, but external copies or leftover *.litagent-fixed.epub files can add
	// duplicates. Keep the best representative of each format.
	kept := make([]Entry, 0, 2)
	for i := 0; i < len(files); {
		j := i + 1
		for j < len(files) && files[j].Format == files[i].Format {
			j++
		}
		best := i
		for k := i + 1; k < j; k++ {
			if betterFormat(files[k], files[best]) {
				best = k
			}
		}
		kept = append(kept, files[best])
		i = j
	}
	files = kept
	primaryIdx := -1
	for _, want := range []string{FormatEPUB, FormatFB2} {
		for i, f := range files {
			if f.Format == want && f.Err == "" {
				primaryIdx = i
				break
			}
		}
		if primaryIdx >= 0 {
			break
		}
	}
	if primaryIdx < 0 {
		for i, f := range files {
			if f.Format == FormatEPUB {
				primaryIdx = i
				break
			}
		}
	}
	if primaryIdx < 0 {
		primaryIdx = 0
	}
	p := files[primaryIdx]

	b := Book{
		ID:        EntryID(dir),
		Num:       BookNum(dir),
		Path:      dir,
		AuthorDir: filepath.Base(filepath.Dir(dir)),
		Title:     p.Title,
		Authors:   append([]string{}, p.Authors...),
		Series:    p.Series,
		SeriesNum: p.SeriesNum,
		Lang:      p.Lang,
		ISBN:      p.ISBN,
		Err:       p.Err,
	}
	if b.Title == "" {
		b.Title = StripBookNum(filepath.Base(dir))
	}
	if b.Authors == nil {
		b.Authors = []string{}
	}
	seenWarn := map[string]bool{}
	seenCover := false
	for i, f := range files {
		if f.Err != "" && b.Err == "" {
			b.Err = f.Err
		}
		for _, w := range f.Warnings {
			if !seenWarn[w] {
				seenWarn[w] = true
				b.Warnings = append(b.Warnings, w)
			}
		}
		if !seenCover && f.HasCover && f.ThumbKey != "" {
			seenCover = true
			b.HasCover = true
			b.ThumbKey = f.ThumbKey
		}
		if b.Processed == "" && f.Processed != "" {
			b.Processed = f.Processed
			b.ProcessedVer = f.ProcessedVer
			b.ProcessedDate = f.ProcessedDate
		}
		b.Size += f.Size
		if f.ModTime > b.ModTime {
			b.ModTime = f.ModTime
		}
		// Cover belongs to the display primary when it has one.
		if i == primaryIdx && f.HasCover && f.ThumbKey != "" {
			b.HasCover = true
			b.ThumbKey = f.ThumbKey
		}
		b.Formats = append(b.Formats, Format{
			Format:        f.Format,
			Path:          f.Path,
			Size:          f.Size,
			ModTime:       f.ModTime,
			Processed:     f.Processed,
			ProcessedVer:  f.ProcessedVer,
			ProcessedDate: f.ProcessedDate,
			Warnings:      append([]string{}, f.Warnings...),
			Err:           f.Err,
		})
	}
	if b.Warnings == nil {
		b.Warnings = []string{}
	}
	return b
}

// betterFormat reports whether a is the better representative of its format:
// readable beats unreadable, then processed beats unprocessed, then newer wins,
// then the lexicographically smaller path.
func betterFormat(a, b Entry) bool {
	if (a.Err == "") != (b.Err == "") {
		return a.Err == ""
	}
	if (a.Processed != "") != (b.Processed != "") {
		return a.Processed != ""
	}
	if a.ModTime != b.ModTime {
		return a.ModTime > b.ModTime
	}
	if a.ModTimeNano != b.ModTimeNano {
		return a.ModTimeNano > b.ModTimeNano
	}
	return strings.ToLower(a.Path) < strings.ToLower(b.Path)
}

// ComputeStats counts books, authors, series and slices.
func ComputeStats(books []Book) Stats {
	authors := map[string]bool{}
	series := map[string]bool{}
	var st Stats
	for _, b := range books {
		st.Total++
		st.Size += b.Size
		authors[authorKey(b.Authors)] = true
		if b.Series != "" {
			series[b.Series] = true
		}
		if b.HasFormat(FormatFB2) {
			st.FB2++
		}
		if b.HasFormat(FormatEPUB) {
			st.EPUB++
		}
		if b.NeedsConvert() {
			st.NeedConvert++
		}
		if !b.HasCover {
			st.NoCover++
		}
		if len(b.Warnings) > 0 {
			st.Warned++
		}
		if b.Processed != "" {
			st.Processed++
		}
		if b.Err != "" {
			st.ReadErrors++
		}
	}
	st.Authors = len(authors)
	st.Series = len(series)
	return st
}

func authorKey(authors []string) string {
	name := strings.TrimSpace(strings.Join(authors, ", "))
	if name == "" {
		return "Без автора"
	}
	return name
}
