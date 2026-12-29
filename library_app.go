package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"

	"litagent/core/library"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	eventLibraryScan        = "library:scan"
	eventLibraryScanDone    = "library:scan:done"
	eventLibraryImport      = "library:import"
	eventLibraryImportDone  = "library:import:done"
	eventLibraryConvert     = "library:convert"
	eventLibraryConvertDone = "library:convert:done"
	eventLibraryChanged     = "library:changed"
)

// libraryRuntime holds the lazy store, the resolved library root and jobs.
type libraryRuntime struct {
	mu            sync.Mutex
	store         *library.Store
	root          string
	scanning      bool
	scanCancel    context.CancelFunc
	importing     bool
	importCancel  context.CancelFunc
	converting    bool
	convertCancel context.CancelFunc
	deleting      bool

	// scanMu serializes every LoadEntries → Scan → SaveEntries sequence so
	// concurrent scans cannot overwrite each other's index updates.
	scanMu sync.Mutex
}

func (rt *libraryRuntime) ensureStoreLocked() *library.Store {
	if rt.store == nil {
		rt.store = library.NewStore(library.DefaultDir())
	}
	return rt.store
}

func (a *App) libraryRT() *libraryRuntime {
	if a.lib == nil {
		a.lib = &libraryRuntime{}
	}
	return a.lib
}

func (a *App) libraryStore() *library.Store {
	rt := a.libraryRT()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.ensureStoreLocked()
}

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(p)
}

func documentsDir() string {
	if p := platformDocumentsDir(); strings.TrimSpace(p) != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, "Documents")
}

func cleanAbs(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(p)
}

// autoRootWithoutMarker returns the default locations checked before asking
// for any folder: explicit env, saved choice, Library next to the exe, then
// Documents. Empty saved choice means auto-detect.
func (rt *libraryRuntime) resolveRootLocked() (string, error) {
	if rt.root != "" {
		return rt.root, nil
	}
	store := rt.ensureStoreLocked()
	st, err := store.LoadSettings()
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(os.Getenv("LITAGENT_LIBRARY"))
	if root == "" {
		root = strings.TrimSpace(st.LibraryPath)
	}
	if root == "" {
		if ed := exeDir(); ed != "" {
			cand := filepath.Join(ed, "Library")
			if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
				root = cand
			}
		}
	}
	if root == "" {
		docs := documentsDir()
		if docs == "" {
			docs = os.TempDir()
		}
		root = filepath.Join(docs, "litagent Library")
	}
	root = cleanAbs(root)
	if err := store.EnsureRoot(root); err != nil {
		return "", fmt.Errorf("не удалось открыть папку библиотеки %s: %w", root, err)
	}
	rt.root = root
	return root, nil
}

func (a *App) libraryRoot() (string, error) {
	rt := a.libraryRT()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.resolveRootLocked()
}

// LibraryStateView is the complete library payload sent to the frontend.
type LibraryStateView struct {
	Root  string         `json:"root"`
	Books []library.Book `json:"books"`
	Stats library.Stats  `json:"stats"`
	View  string         `json:"view"`
	Sort  string         `json:"sort"`
}

type LibraryScanProgress struct {
	RootPath string `json:"rootPath"`
	Path     string `json:"path"`
	File     string `json:"file"`
	Cur      int    `json:"cur"`
	Total    int    `json:"total"`
	Found    int    `json:"found"`
}

type LibraryScanDone struct {
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Updated   int    `json:"updated"`
	Errors    int    `json:"errors"`
	Cancelled bool   `json:"cancelled"`
	Error     string `json:"error,omitempty"`
}

type LibraryImportProgress struct {
	Index  int    `json:"index"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Path   string `json:"path"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type LibraryImportDone struct {
	Results   []library.ImportResult `json:"results"`
	Added     int                    `json:"added"`
	Formats   int                    `json:"formats"`
	Skipped   int                    `json:"skipped"`
	Errors    int                    `json:"errors"`
	Cancelled bool                   `json:"cancelled"`
	Error     string                 `json:"error,omitempty"`
}

type LibraryConvertProgress struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Index   int    `json:"index"`
	Path    string `json:"path"`
	Title   string `json:"title"`
	Status  string `json:"status"` // converting | done | skipped | error
	OutPath string `json:"outPath,omitempty"`
	Error   string `json:"error,omitempty"`
}

type LibraryConvertResult struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Status  string `json:"status"` // done | skipped | error
	OutPath string `json:"outPath,omitempty"`
	Error   string `json:"error,omitempty"`
}

type LibraryConvertDone struct {
	Results   []LibraryConvertResult `json:"results"`
	Cancelled bool                   `json:"cancelled"`
}

func (a *App) emitLibraryEvent(name string, data ...any) {
	if a.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(a.ctx, name, data...)
}

// LibraryState returns the root, books, stats and saved view settings.
func (a *App) LibraryState() (*LibraryStateView, error) {
	rt := a.libraryRT()
	rt.mu.Lock()
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	rt.mu.Unlock()
	if err != nil {
		return nil, err
	}
	settings, err := store.LoadSettings()
	if err != nil {
		return nil, err
	}
	entries, err := store.LoadEntries(root)
	if err != nil {
		return nil, err
	}
	books := library.Aggregate(entries)
	if books == nil {
		books = []library.Book{}
	}
	return &LibraryStateView{
		Root:  root,
		Books: books,
		Stats: library.ComputeStats(books),
		View:  settings.View,
		Sort:  settings.Sort,
	}, nil
}

// LibraryPickFiles shows the multi-select open dialog and returns chosen files.
func (a *App) LibraryPickFiles() ([]string, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("окно приложения не готово")
	}
	return pickBookFiles(a.ctx)
}

// LibraryPickImportFolder shows a folder picker for bulk import.
func (a *App) LibraryPickImportFolder() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("окно приложения не готово")
	}
	path, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Добавить папку с книгами",
	})
	return path, err
}

// LibraryImport copies the given files/folders into the managed library.
func (a *App) LibraryImport(paths []string) error {
	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.scanning || rt.importing || rt.converting || rt.deleting {
		rt.mu.Unlock()
		return fmt.Errorf("библиотека сейчас занята — дождитесь окончания операции")
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	if err != nil {
		rt.mu.Unlock()
		return err
	}
	files := library.CollectImportFiles(paths, root)
	if len(files) == 0 {
		rt.mu.Unlock()
		return fmt.Errorf("в выбранных файлах и папках нет книг .fb2 или .epub")
	}
	ctx, cancel := context.WithCancel(context.Background())
	rt.importing = true
	rt.importCancel = cancel
	rt.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			rt.mu.Lock()
			rt.importing = false
			rt.importCancel = nil
			rt.mu.Unlock()
		}()
		a.runLibraryImport(ctx, store, root, files)
	}()
	return nil
}

// LibraryImportCancel stops the running import between files/chunks.
func (a *App) LibraryImportCancel() error {
	rt := a.libraryRT()
	rt.mu.Lock()
	cancel := rt.importCancel
	rt.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (a *App) runLibraryImport(ctx context.Context, store *library.Store, root string, files []string) {
	// Refresh the cached index first so duplicate/format matching sees files
	// that were added or changed outside litagent.
	a.runLibraryScan(context.Background(), store, root, false, nil)
	existing, _ := store.LoadEntries(root)
	results := library.Import(ctx, root, existing, files, func(p library.ImportProgress) {
		status := p.Status
		if status == library.ImportImporting {
			return
		}
		a.emitLibraryEvent(eventLibraryImport, LibraryImportProgress{
			Index: p.Index, Done: p.Done, Total: p.Total, Path: p.Path,
			Title: p.Title, Status: status, Error: p.Error,
		})
	})
	done := LibraryImportDone{Results: results}
	for _, r := range results {
		switch r.Status {
		case library.ImportAdded:
			done.Added++
		case library.ImportFormat:
			done.Formats++
		case library.ImportSkipped:
			done.Skipped++
		case library.ImportError:
			done.Errors++
		}
	}
	done.Cancelled = ctx.Err() != nil
	if done.Added+done.Formats > 0 {
		a.runLibraryScan(context.Background(), store, root, false, nil)
	}
	a.emitLibraryEvent(eventLibraryImportDone, done)
}

// LibraryRescan rescans the managed library root.
func (a *App) LibraryRescan() error {
	rt := a.libraryRT()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.scanning {
		return fmt.Errorf("сканирование уже идёт")
	}
	if rt.importing || rt.converting || rt.deleting {
		return fmt.Errorf("дождитесь окончания импорта, конвертации или удаления")
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	rt.scanning = true
	rt.scanCancel = cancel
	go func() {
		defer func() {
			cancel()
			rt.mu.Lock()
			rt.scanning = false
			rt.scanCancel = nil
			rt.mu.Unlock()
		}()
		a.runLibraryScan(ctx, store, root, true, nil)
	}()
	return nil
}

// LibraryRefresh quietly rescans the library and returns true when the index
// changed (new, removed or updated files). It is a no-op while another library
// job is running: that job emits its own :done event and refreshes the list.
func (a *App) LibraryRefresh() (bool, error) {
	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.scanning || rt.importing || rt.converting || rt.deleting {
		rt.mu.Unlock()
		return false, nil
	}
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	rt.mu.Unlock()
	if err != nil {
		return false, err
	}
	done, ok := a.runLibraryScan(context.Background(), store, root, false, nil)
	if !ok {
		return false, nil
	}
	return done.Added+done.Removed+done.Updated > 0, nil
}

// refreshLibraryAfterWrite updates the index when a file written by litagent
// lands inside the managed library root. The written path is re-inspected even
// if its size and mtime happen to match the cached entry. Errors are ignored:
// the write already succeeded and the next scan will pick the file up.
func (a *App) refreshLibraryAfterWrite(path string) {
	rt := a.libraryRT()
	rt.mu.Lock()
	store := rt.ensureStoreLocked()
	root, err := rt.resolveRootLocked()
	rt.mu.Unlock()
	if err != nil || !pathInsideRoot(root, path) {
		return
	}
	done, ok := a.runLibraryScan(context.Background(), store, root, false, []string{path})
	if ok && done.Added+done.Removed+done.Updated > 0 {
		a.emitLibraryEvent(eventLibraryChanged, done)
	}
}

// pathKey normalizes a path for case-insensitive comparisons and map keys.
func pathKey(p string) string {
	return strings.ToLower(cleanAbs(p))
}

// cleanLibraryPaths trims, absolutizes and deduplicates paths from the UI.
func cleanLibraryPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		abs := cleanAbs(p)
		key := pathKey(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, abs)
	}
	return out
}

// scanLibraryBooks refreshes the library index and returns its books keyed by
// normalized folder path. Unlike a quiet scan it reports index failures to the
// caller, so destructive and write operations can fail closed.
func (a *App) scanLibraryBooks(store *library.Store, root string) (map[string]library.Book, error) {
	done, ok := a.runLibraryScan(context.Background(), store, root, false, nil)
	if !ok {
		if done.Error != "" {
			return nil, fmt.Errorf("обновить индекс библиотеки: %s", done.Error)
		}
		return nil, fmt.Errorf("не удалось обновить индекс библиотеки")
	}
	entries, err := store.LoadEntries(root)
	if err != nil {
		return nil, fmt.Errorf("прочитать индекс библиотеки: %w", err)
	}
	known := make(map[string]library.Book)
	for _, b := range library.Aggregate(entries) {
		known[pathKey(b.Path)] = b
	}
	return known, nil
}

// pathInsideRoot reports whether path is root itself or lies below it.
func pathInsideRoot(root, path string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" {
		return false
	}
	rel, err := filepath.Rel(cleanAbs(root), cleanAbs(path))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// LibraryScanCancel stops the running scan.
func (a *App) LibraryScanCancel() error {
	rt := a.libraryRT()
	rt.mu.Lock()
	cancel := rt.scanCancel
	rt.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// runLibraryScan is synchronous and serialized with every other scan; emit=false
// keeps the UI quiet for refresh after import/conversion. forcePaths are
// re-inspected even when their size and mtime match the cached entries.
func (a *App) runLibraryScan(ctx context.Context, store *library.Store, root string, emit bool, forcePaths []string) (LibraryScanDone, bool) {
	rt := a.libraryRT()
	rt.scanMu.Lock()
	defer rt.scanMu.Unlock()

	prev, err := store.LoadEntries(root)
	if err != nil {
		prev = []library.Entry{}
	}
	scanPrev := prev
	if len(forcePaths) > 0 {
		force := make(map[string]bool, len(forcePaths))
		for _, p := range forcePaths {
			force[strings.ToLower(cleanAbs(p))] = true
		}
		scanPrev = make([]library.Entry, 0, len(prev))
		for _, e := range prev {
			if !force[strings.ToLower(cleanAbs(e.Path))] {
				scanPrev = append(scanPrev, e)
			}
		}
	}
	var progress func(library.Progress)
	if emit {
		progress = func(p library.Progress) {
			a.emitLibraryEvent(eventLibraryScan, LibraryScanProgress{
				RootPath: p.RootPath, Path: p.Path, File: p.File,
				Cur: p.Cur, Total: p.Total, Found: p.Found,
			})
		}
	}
	found, complete := library.Scan(ctx, root, scanPrev, store.CoversDir(), progress)
	if !complete {
		if emit {
			a.emitLibraryEvent(eventLibraryScanDone, LibraryScanDone{Cancelled: true})
		}
		return LibraryScanDone{Cancelled: true}, false
	}
	if err := store.SaveEntries(root, found); err != nil {
		if emit {
			a.emitLibraryEvent(eventLibraryScanDone, LibraryScanDone{Cancelled: true, Error: err.Error()})
		}
		return LibraryScanDone{Cancelled: true, Error: err.Error()}, false
	}
	added, removed, updated, readErrors := 0, 0, 0, 0
	prevByPath := make(map[string]library.Entry, len(prev))
	for _, e := range prev {
		prevByPath[e.Path] = e
	}
	foundByPath := make(map[string]bool, len(found))
	for _, e := range found {
		foundByPath[e.Path] = true
		if e.Err != "" {
			readErrors++
		}
		if old, ok := prevByPath[e.Path]; !ok {
			added++
		} else if old.Size != e.Size || old.ModTime != e.ModTime || old.ModTimeNano != e.ModTimeNano {
			updated++
		}
	}
	for p := range prevByPath {
		if !foundByPath[p] {
			removed++
		}
	}
	done := LibraryScanDone{
		Added: added, Removed: removed, Updated: updated, Errors: readErrors,
	}
	if emit {
		a.emitLibraryEvent(eventLibraryScanDone, done)
	}
	return done, true
}

// LibraryChangeRoot picks another library folder (empty, existing litagent
// library, or the folder containing the exe). The old library is left untouched.
// The frontend rescans the returned root.
func (a *App) LibraryChangeRoot() (string, error) {
	rt := a.libraryRT()
	rt.mu.Lock()
	if rt.scanning || rt.importing || rt.converting || rt.deleting {
		rt.mu.Unlock()
		return "", fmt.Errorf("дождитесь окончания текущей операции")
	}
	current, err := rt.resolveRootLocked()
	rt.mu.Unlock()
	if err != nil {
		return "", err
	}
	if a.ctx == nil {
		return "", fmt.Errorf("окно приложения не готово")
	}
	abs, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Выбрать папку библиотеки",
	})
	if err != nil {
		return "", err
	}
	abs = strings.TrimSpace(abs)
	if abs == "" {
		return "", nil
	}
	abs = cleanAbs(abs)
	if strings.EqualFold(abs, current) {
		return current, nil
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("это не папка: %s", abs)
	}
	allowed := library.DirIsEmpty(abs) || library.IsLibraryRoot(abs)
	if ed := exeDir(); ed != "" && strings.EqualFold(abs, cleanAbs(ed)) {
		allowed = true
	}
	if !allowed {
		return "", fmt.Errorf("в папке уже есть файлы. Выберите пустую папку, существующую библиотеку litagent или папку с программой")
	}
	store := rt.ensureStoreLocked()
	if err := store.EnsureRoot(abs); err != nil {
		return "", err
	}
	settings, err := store.LoadSettings()
	if err != nil {
		return "", err
	}
	settings.LibraryPath = ""
	if !a.isAutoRoot(abs) {
		settings.LibraryPath = abs
	}
	if err := store.SaveSettings(settings); err != nil {
		return "", err
	}
	rt.mu.Lock()
	rt.root = abs
	rt.mu.Unlock()
	return abs, nil
}

// isAutoRoot reports whether abs is one of the locations auto-detected without
// a saved override (so moving the exe keeps working in portable layout).
func (a *App) isAutoRoot(abs string) bool {
	if ed := exeDir(); ed != "" && strings.EqualFold(abs, cleanAbs(filepath.Join(ed, "Library"))) {
		return true
	}
	if docs := documentsDir(); docs != "" && strings.EqualFold(abs, cleanAbs(filepath.Join(docs, "litagent Library"))) {
		return true
	}
	return false
}

// LibraryCover returns a cached cover thumbnail as a data URI.
func (a *App) LibraryCover(bookID string) (string, error) {
	store := a.libraryStore()
	root, err := a.libraryRoot()
	if err != nil {
		return "", err
	}
	entries, err := store.LoadEntries(root)
	if err != nil {
		return "", err
	}
	for _, b := range library.Aggregate(entries) {
		if b.ID != bookID {
			continue
		}
		if !b.HasCover || b.ThumbKey == "" {
			return "", nil
		}
		raw, err := os.ReadFile(store.CoverFilePath(b.ThumbKey))
		if err != nil {
			return "", nil
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	return "", nil
}

// LibrarySetPrefs persists view and sort in app settings.
func (a *App) LibrarySetPrefs(view, sort string) error {
	store := a.libraryStore()
	settings, err := store.LoadSettings()
	if err != nil {
		return err
	}
	if view != "" {
		settings.View = view
	}
	if sort != "" {
		settings.Sort = sort
	}
	return store.SaveSettings(settings)
}

// LibraryReveal opens Explorer with the folder or highlights a file.
func (a *App) LibraryReveal(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("путь не указан")
	}
	if goruntime.GOOS != "windows" {
		return fmt.Errorf("проводник доступен только в Windows")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if fi.IsDir() {
		cmd = exec.Command("explorer.exe", filepath.Clean(path))
	} else {
		cmd = exec.Command("explorer.exe", "/select,", filepath.Clean(path))
	}
	return cmd.Start()
}
