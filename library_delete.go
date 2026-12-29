package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"litagent/core/library"
)

// LibraryDeleteDone reports the outcome of a batch delete from the library.
type LibraryDeleteDone struct {
	Deleted int      `json:"deleted"`
	Errors  []string `json:"errors"`
}

// deleteBookDir moves a book folder to the platform trash; a var so tests can
// avoid touching the real Recycle Bin.
var deleteBookDir = trashPath

// LibraryDelete removes the given book folders from the managed library. Only
// folders that a fresh scan recognises as books under the current root are
// accepted; on Windows they are moved to the Recycle Bin.
func (a *App) LibraryDelete(paths []string) (LibraryDeleteDone, error) {
	done := LibraryDeleteDone{Errors: []string{}}
	clean := cleanLibraryPaths(paths)
	if len(clean) == 0 {
		return done, fmt.Errorf("не выбрано ни одной книги")
	}

	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.scanning || rt.importing || rt.converting || rt.deleting {
		rt.mu.Unlock()
		return done, fmt.Errorf("библиотека сейчас занята — дождитесь окончания операции")
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	if err != nil {
		rt.mu.Unlock()
		return done, err
	}
	rt.deleting = true
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.deleting = false
		rt.mu.Unlock()
	}()

	// Re-inspect the disk first: only folders the scan currently sees as books
	// are deleted, never arbitrary paths. A failed index refresh aborts the
	// whole operation so stale data can never authorise a deletion.
	known, err := a.scanLibraryBooks(store, root)
	if err != nil {
		return done, err
	}

	for _, p := range clean {
		b, ok := known[pathKey(p)]
		if !ok || !pathInsideRoot(root, p) || strings.EqualFold(p, cleanAbs(root)) {
			done.Errors = append(done.Errors, "Книга не найдена в библиотеке: "+filepath.Base(p))
			continue
		}
		name := strings.TrimSpace(b.Title)
		if name == "" {
			name = filepath.Base(p)
		}
		if err := deleteBookDir(p); err != nil {
			done.Errors = append(done.Errors, fmt.Sprintf("«%s»: %v", name, err))
			continue
		}
		// Drop the author folder when that was its last book; a non-empty
		// folder fails to remove and is simply kept.
		_ = os.Remove(filepath.Dir(p))
		// Forget the per-book rule profile along with the book folder.
		_ = store.DeleteRuleSet(bookKeyFromDir(p, root))
		done.Deleted++
	}
	if done.Deleted > 0 {
		if scanDone, ok := a.runLibraryScan(context.Background(), store, root, false, nil); ok {
			a.emitLibraryEvent(eventLibraryChanged, scanDone)
		}
	}
	return done, nil
}

// LibraryDeleteFilesDone reports the outcome of deleting selected file types.
type LibraryDeleteFilesDone struct {
	Deleted      int      `json:"deleted"`      // files moved to trash
	BooksRemoved int      `json:"booksRemoved"` // book folders removed entirely
	Errors       []string `json:"errors"`
}

// LibraryDeleteFiles removes files of the given kinds ("fb2", "epub") from the
// given library book folders. All files of a selected kind in the folder are
// removed (including duplicate copies), not just the indexed representative.
// If a book has no FB2/EPUB left after that, the rest of its folder is moved to
// trash too, the empty author folder is removed and the per-book rule profile
// is cleaned up. Files are moved to the platform trash.
func (a *App) LibraryDeleteFiles(paths []string, kinds []string) (LibraryDeleteFilesDone, error) {
	done := LibraryDeleteFilesDone{Errors: []string{}}
	kindSet := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		k = strings.ToLower(strings.TrimSpace(k))
		switch k {
		case library.FormatFB2, library.FormatEPUB:
			kindSet[k] = true
		case "":
		default:
			return done, fmt.Errorf("неизвестный тип файла: %s", k)
		}
	}
	if len(kindSet) == 0 {
		return done, fmt.Errorf("не выбран тип файлов для удаления")
	}

	clean := cleanLibraryPaths(paths)
	if len(clean) == 0 {
		return done, fmt.Errorf("не указаны книги для удаления")
	}

	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.scanning || rt.importing || rt.converting || rt.deleting {
		rt.mu.Unlock()
		return done, fmt.Errorf("библиотека сейчас занята - дождитесь окончания операции")
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	if err != nil {
		rt.mu.Unlock()
		return done, err
	}
	rt.deleting = true
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.deleting = false
		rt.mu.Unlock()
	}()

	// Re-inspect the disk first: only folders the scan currently sees as books
	// are touched, never arbitrary paths. A failed index refresh aborts the
	// whole operation so stale data can never authorise a deletion.
	known, err := a.scanLibraryBooks(store, root)
	if err != nil {
		return done, err
	}

	changed := false
	for _, p := range clean {
		b, ok := known[pathKey(p)]
		if !ok || !pathInsideRoot(root, p) || strings.EqualFold(p, cleanAbs(root)) {
			done.Errors = append(done.Errors, "папка не найдена в библиотеке: "+filepath.Base(p))
			continue
		}
		name := strings.TrimSpace(b.Title)
		if name == "" {
			name = filepath.Base(p)
		}
		dirEntries, err := os.ReadDir(p)
		if err != nil {
			done.Errors = append(done.Errors, fmt.Sprintf("<%s>: %v", name, err))
			continue
		}
		var targets []string
		otherBookFormat := false
		for _, e := range dirEntries {
			// The scanner ignores symlinks, so they must not keep a book folder
			// alive after its real book files were selected for deletion.
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(e.Name()), "."))
			switch ext {
			case library.FormatFB2, library.FormatEPUB:
				if kindSet[ext] {
					targets = append(targets, filepath.Join(p, e.Name()))
				} else {
					otherBookFormat = true
				}
			}
		}
		if len(targets) == 0 {
			continue
		}
		// When no book format would remain, trash the whole folder in one
		// operation. Deleting the files first and then trashing the leftovers
		// could strand an invisible folder (cover, metadata.opf) if the second
		// move to the Recycle Bin failed.
		if !otherBookFormat {
			if err := deleteBookDir(p); err != nil {
				done.Errors = append(done.Errors, fmt.Sprintf("<%s>: %v", name, err))
				continue
			}
			_ = os.Remove(filepath.Dir(p))
			_ = store.DeleteRuleSet(bookKeyFromDir(p, root))
			done.Deleted += len(targets)
			done.BooksRemoved++
			changed = true
			continue
		}
		for _, full := range targets {
			if err := deleteBookDir(full); err != nil {
				done.Errors = append(done.Errors, fmt.Sprintf("<%s>: %v", filepath.Base(full), err))
				continue
			}
			done.Deleted++
			changed = true
		}
	}
	if changed {
		if scanDone, ok := a.runLibraryScan(context.Background(), store, root, false, nil); ok {
			a.emitLibraryEvent(eventLibraryChanged, scanDone)
		}
	}
	return done, nil
}
