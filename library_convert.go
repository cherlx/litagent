package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"litagent/core/epub"
	"litagent/core/fb2"
	"litagent/core/library"
	"litagent/core/model"
	"litagent/core/rules"
)

// LibraryConvert starts a background batch conversion of FB2 files to EPUB.
// Each EPUB is written into the same book folder as its FB2 source and becomes
// another format of that book. Books that already have EPUB are skipped.
func (a *App) LibraryConvert(paths []string) error {
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		if p = strings.TrimSpace(p); p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return fmt.Errorf("не выбрано ни одной книги")
	}
	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.converting {
		rt.mu.Unlock()
		return fmt.Errorf("конвертация уже идёт")
	}
	if rt.scanning || rt.importing {
		rt.mu.Unlock()
		return fmt.Errorf("дождитесь окончания сканирования или импорта")
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	if err != nil {
		rt.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	rt.converting = true
	rt.convertCancel = cancel
	rt.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			rt.mu.Lock()
			rt.converting = false
			rt.convertCancel = nil
			rt.mu.Unlock()
		}()
		a.runLibraryConvert(ctx, store, root, clean)
	}()
	return nil
}

// LibraryConvertCancel cancels the running batch conversion.
func (a *App) LibraryConvertCancel() error {
	rt := a.libraryRT()
	rt.mu.Lock()
	cancel := rt.convertCancel
	rt.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (a *App) runLibraryConvert(ctx context.Context, store *library.Store, root string, paths []string) {
	// Refresh the cached index first so books that gained an EPUB outside
	// litagent are skipped instead of failing on an existing file.
	a.runLibraryScan(context.Background(), store, root, false, nil)
	entries, _ := store.LoadEntries(root)
	books := library.Aggregate(entries)
	bookByFB2 := map[string]library.Book{}
	for _, b := range books {
		for _, f := range b.Formats {
			if f.Format == library.FormatFB2 {
				bookByFB2[f.Path] = b
			}
		}
	}

	total := len(paths)
	results := make([]LibraryConvertResult, 0, total)
	cancelled := false
	converted := 0
	for i, p := range paths {
		title := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		book, known := bookByFB2[p]
		if known && book.Title != "" {
			title = book.Title
		}
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		emitProgress := func(status, outPath, errMsg string, done int) {
			a.emitLibraryEvent(eventLibraryConvert, LibraryConvertProgress{
				Done:    done,
				Total:   total,
				Index:   i,
				Path:    p,
				Title:   title,
				Status:  status,
				OutPath: outPath,
				Error:   errMsg,
			})
		}
		if !strings.EqualFold(filepath.Ext(p), ".fb2") {
			results = append(results, LibraryConvertResult{Path: p, Title: title, Status: "skipped"})
			emitProgress("skipped", "", "", i+1)
			continue
		}
		if known && book.HasFormat(library.FormatEPUB) {
			results = append(results, LibraryConvertResult{Path: p, Title: title, Status: "skipped"})
			emitProgress("skipped", "", "", i+1)
			continue
		}
		emitProgress("converting", "", "", i)
		outPath, convTitle, err := convertFB2ToEPUB(ctx, p)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				cancelled = true
				break
			}
			results = append(results, LibraryConvertResult{Path: p, Title: title, Status: "error", Error: err.Error()})
			emitProgress("error", "", err.Error(), i+1)
			continue
		}
		if convTitle != "" {
			title = convTitle
		}
		converted++
		results = append(results, LibraryConvertResult{Path: p, Title: title, Status: "done", OutPath: outPath})
		emitProgress("done", outPath, "", i+1)
	}

	if converted > 0 {
		a.runLibraryScan(context.Background(), store, root, false, nil)
	}
	a.emitLibraryEvent(eventLibraryConvertDone, LibraryConvertDone{
		Results:   results,
		Cancelled: cancelled,
	})
}

// convertFB2ToEPUB converts one FB2 file without touching it and writes a new
// EPUB next to it inside the same book folder. Existing EPUBs are never overwritten.
func convertFB2ToEPUB(ctx context.Context, src string) (outPath, title string, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return "", "", err
	}
	book, err := fb2.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", "", fmt.Errorf("разбор FB2: %w", err)
	}
	model.PrepareHeadings(book)
	rules.DefaultEngineFor(rules.DetectLang(book)).Run(book)

	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{Version: version}, &buf); err != nil {
		return "", "", fmt.Errorf("сборка EPUB: %w", err)
	}
	if err := selfCheck(book, buf.Bytes()); err != nil {
		return "", "", err
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}

	title = strings.TrimSpace(book.Meta.Title)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}
	base := exportBaseName(book.Meta.Title, src)
	dir := filepath.Dir(src)
	out := filepath.Join(dir, base+".epub")
	if _, statErr := os.Stat(out); statErr == nil {
		return "", "", fmt.Errorf("EPUB уже существует: %s", base+".epub")
	}
	if err := writeFileAtomic(out, buf.Bytes()); err != nil {
		return "", "", err
	}
	return out, title, nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-epub-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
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
