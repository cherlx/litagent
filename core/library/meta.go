package library

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"litagent/core/epub"
	"litagent/core/fb2"
	"litagent/core/model"
)

// Inspect reads one book file and returns its file-level entry. Cover bytes are
// decoded into a thumbnail under coversDir; source files are never modified.
func Inspect(path, coversDir string) Entry {
	path = filepath.Clean(path)
	fallbackTitle := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	e := Entry{
		ID:       EntryID(path),
		Path:     path,
		Format:   formatOf(path),
		Title:    fallbackTitle,
		Authors:  []string{},
		Warnings: []string{},
	}
	fi, err := os.Stat(path)
	if err != nil {
		e.Err = err.Error()
		return e
	}
	e.Size = fi.Size()
	e.ModTime = fi.ModTime().Unix()
	e.ModTimeNano = fi.ModTime().UnixNano()

	book, err := parseBook(path)
	if err != nil {
		e.Err = err.Error()
		return e
	}
	applyMeta(&e, book)

	for _, issue := range epub.Lint(book) {
		prefix := "• "
		if issue.Severity == "error" {
			prefix = "✕ "
		}
		e.Warnings = append(e.Warnings, prefix+issue.Message)
	}

	if data := coverData(book); len(data) > 0 {
		key := thumbKey(path, fi.Size(), fi.ModTime().UnixNano())
		if os.MkdirAll(coversDir, 0o755) == nil && saveThumbnail(data, filepath.Join(coversDir, key+".jpg")) {
			e.ThumbKey = key
			e.HasCover = true
		}
	}
	return e
}

func applyMeta(e *Entry, book *model.Book) {
	if title := strings.TrimSpace(book.Meta.Title); title != "" {
		e.Title = title
	}
	e.Authors = []string{}
	for _, a := range book.Meta.Authors {
		if name := personName(a); name != "" {
			e.Authors = append(e.Authors, name)
		}
	}
	if seq := book.Meta.Sequence; seq != nil {
		e.Series = strings.TrimSpace(seq.Name)
		e.SeriesNum = strings.TrimSpace(seq.Number)
	}
	e.Lang = strings.TrimSpace(book.Meta.Lang)
	e.ISBN = strings.TrimSpace(book.Meta.ISBN)
	e.Processed = strings.TrimSpace(book.Meta.ProcessedBy)
	if e.Processed != "" {
		parts := strings.SplitN(e.Processed, ";", 2)
		e.ProcessedVer = strings.TrimSpace(parts[0])
		if len(parts) > 1 {
			e.ProcessedDate = strings.TrimSpace(parts[1])
		}
	}
}

// coverData returns the embedded cover binary referenced by the model.
func coverData(book *model.Book) []byte {
	href := strings.TrimSpace(book.Meta.CoverHref)
	if href == "" {
		return nil
	}
	for _, bin := range book.Binaries {
		if bin.ID == href && len(bin.Data) > 0 {
			return bin.Data
		}
	}
	return nil
}

func parseBook(path string) (*model.Book, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	switch formatOf(path) {
	case FormatFB2:
		return fb2.Parse(f)
	case FormatEPUB:
		return epub.Parse(f)
	default:
		return nil, fmt.Errorf("неподдерживаемый формат: %s", filepath.Ext(path))
	}
}

func formatOf(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".epub") {
		return FormatEPUB
	}
	return FormatFB2
}

func personName(p model.Person) string {
	parts := make([]string, 0, 3)
	for _, s := range []string{p.First, p.Middle, p.Last} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return strings.TrimSpace(p.Nick)
	}
	return strings.Join(parts, " ")
}

func thumbKey(path string, size int64, modNano int64) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", filepath.Clean(path), size, modNano)))
	return hex.EncodeToString(h[:])
}
