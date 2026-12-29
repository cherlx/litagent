package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"litagent/core/epub"
	"litagent/core/epubcheck"
	"litagent/core/fb2"
	"litagent/core/library"
	"litagent/core/model"
	"litagent/core/rules"
)

// App is the Wails backend: it holds the currently loaded book and exposes the
// load / re-analyse / export operations to the Svelte frontend.
type App struct {
	ctx  context.Context
	mu   sync.Mutex
	path string      // currently open FB2 path
	book *model.Book // corrected book from the last run (for export)

	// Generated cover state (see cover_app.go).
	coverData         []byte // last generated JPEG, nil if none
	coverCT           string // its content type
	coverIdx          int    // index of the template last used (-1 if none)
	useGenCover       bool   // embed the generated cover on export
	coverPlateEnabled bool   // draw title/author plate on generated cover (default true)

	// Edited metadata, applied to the export copy (see meta_app.go). nil = none.
	metaEdit *MetaEdit

	// previewPages is the flattened preview of the current book and previewTOC
	// is its table of contents (see preview.go). Both are rebuilt whenever
	// a.book is (re)assigned in run().
	previewPages []previewPage
	previewTOC   []previewTOCEntry

	// Embedded library state (see library_app.go).
	lib *libraryRuntime

	// lastRun is the full result of the last rule run (see report.go): used
	// by the Markdown report and the per-book ruleset/profile UI.
	lastRun *runState
}

// Version returns the app's release version (see the package-level `version`
// var in main.go), a build date in YYYY.MM.DD format (e.g. "2026.12.29").
func (a *App) Version() string {
	return version
}

// NewApp creates a new App application struct.
func NewApp() *App { return &App{coverIdx: -1, coverPlateEnabled: true, lib: &libraryRuntime{}} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// --- types returned to the frontend (JSON-serialised by Wails) -------------

type MetaInfo struct {
	Title    string `json:"title"`
	Author   string `json:"author"`
	Lang     string `json:"lang"`
	Sections int    `json:"sections"`
	HasCover bool   `json:"hasCover"`
}

type RuleStat struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Level    string `json:"level"`
	Count    int    `json:"count"`
	Enabled  bool   `json:"enabled"`
}

type FindingView struct {
	RuleID       string `json:"ruleId"`
	Section      string `json:"section"`
	Context      string `json:"context"`
	AfterContext string `json:"afterContext"`
	Before       string `json:"before"`
	After        string `json:"after"`
}

type LoadResult struct {
	Path      string        `json:"path"`
	Name      string        `json:"name"`
	Meta      MetaInfo      `json:"meta"`
	Rules     []RuleStat    `json:"rules"`
	Findings  []FindingView `json:"findings"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated"`

	// GuardRejected counts text runs a guarded rule tried to damage and the
	// guard reverted (DESIGN §4.5).
	GuardRejected int `json:"guardRejected"`

	// Profile is the detected typography language profile: "ru", "en" or "universal".
	Profile string `json:"profile"`

	// Processed is the litagent:processed EPUB stamp ("version;date"), if any.
	Processed string `json:"processed"`

	// Warnings lists model-level defects that would hurt the built EPUB.
	Warnings []string `json:"warnings"`

	// RuleSetSaved is true when a per-book rule profile (some rules disabled)
	// is stored for this book.
	RuleSetSaved bool `json:"ruleSetSaved"`
}

// perRuleCap limits how many example findings of each rule are sent to the UI.
// Counts (the sidebar badges) are always exact; this only bounds the drill-down
// payload. Capping per rule (not by a global document-order prefix) guarantees
// every rule with findings is represented, so clicking any rule shows examples.
const perRuleCap = 200

// Event names used to deliver an asynchronous EPUBCheck run to the UI.
const (
	eventCheckDone   = "epubcheck:done"
	eventCheckFailed = "epubcheck:failed"
)

// CheckEPUB starts validating an EPUB with the official EPUBCheck (5.3.0) and
// returns the file path at once ("" when the picker was cancelled); the report
// arrives later on eventCheckDone and a run failure on eventCheckFailed. The
// validation runs off the UI thread, so unpacking the bundled JRE or checking a
// large book does not freeze the window. An empty path opens a file picker. The
// validator is optional: without a Java runtime and epubcheck.jar Locate returns
// ErrUnavailable and the UI reports it.
func (a *App) CheckEPUB(path string) (string, error) {
	if path == "" {
		p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
			Title:   "Проверить EPUB",
			Filters: []runtime.FileFilter{{DisplayName: "EPUB файлы (*.epub)", Pattern: "*.epub"}},
		})
		if err != nil {
			return "", err
		}
		if p == "" {
			return "", nil // cancelled
		}
		path = p
	}
	runner, err := epubcheck.Locate()
	if err != nil {
		return path, err
	}
	go func() {
		rep, err := epubcheck.Run(runner.Java, runner.Jar, path, 120*time.Second)
		if err != nil {
			runtime.EventsEmit(a.ctx, eventCheckFailed, err.Error())
			return
		}
		runtime.EventsEmit(a.ctx, eventCheckDone, rep)
	}()
	return path, nil
}

// --- bound methods ---------------------------------------------------------

// Open shows a file picker, loads the chosen FB2/EPUB and runs all rules.
func (a *App) Open() (*LoadResult, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Открыть FB2 или EPUB",
		Filters: []runtime.FileFilter{{DisplayName: "FB2 и EPUB книги (*.fb2, *.epub)", Pattern: "*.fb2;*.epub"}},
	})
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil // user cancelled
	}
	return a.loadPath(path)
}

// OpenPath opens a known file — the repaired EPUB offered after a fix — without a
// dialog; otherwise behaviour matches Open.
func (a *App) OpenPath(path string) (*LoadResult, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("файл не выбран")
	}
	return a.loadPath(path)
}

// loadPath makes path the current file: it resets the per-book export state
// (cover, metadata edit) and runs every rule.
func (a *App) loadPath(path string) (*LoadResult, error) {
	a.mu.Lock()
	a.path = path
	// Reset per-book export state for the newly opened file.
	a.coverData = nil
	a.coverCT = ""
	a.coverIdx = -1
	a.useGenCover = false
	a.metaEdit = nil
	a.mu.Unlock()
	// Default: apply every rule of the detected language profile; the UI can
	// switch any of them off.
	return a.runWithDefaults()
}

// Reload re-parses the open file and applies only the enabled rules. This is how
// the UI reverts an entire rule: untick it and reload. The resulting disabled
// set is remembered for this book (rulesets.json in the app data dir).
func (a *App) Reload(enabled []string) (*LoadResult, error) {
	a.mu.Lock()
	path := a.path
	a.mu.Unlock()
	if path == "" {
		return nil, fmt.Errorf("файл не открыт")
	}
	res, err := a.run(enabled)
	if err != nil {
		return nil, err
	}
	on := make(map[string]bool, len(enabled))
	for _, id := range enabled {
		on[id] = true
	}
	var disabled []string
	for _, m := range rules.CatalogFor(res.Profile) {
		if !on[m.ID] {
			disabled = append(disabled, m.ID)
		}
	}
	if err := a.libraryStore().SaveRuleSet(a.ruleSetKey(path), disabled); err != nil {
		return nil, fmt.Errorf("сохранить набор правил: %w", err)
	}
	res.RuleSetSaved = len(disabled) > 0
	return res, nil
}

// ResetRuleSet forgets the saved per-book rule profile and reloads the open
// file with every rule of its language profile enabled.
func (a *App) ResetRuleSet() (*LoadResult, error) {
	a.mu.Lock()
	path := a.path
	a.mu.Unlock()
	if path == "" {
		return nil, fmt.Errorf("файл не открыт")
	}
	if err := a.libraryStore().DeleteRuleSet(a.ruleSetKey(path)); err != nil {
		return nil, fmt.Errorf("сбросить набор правил: %w", err)
	}
	return a.runWithDefaults()
}

// Export writes the corrected book to an EPUB chosen via a save dialog.
func (a *App) Export() (string, error) {
	a.mu.Lock()
	book := a.book
	path := a.path
	a.mu.Unlock()
	if book == nil {
		return "", fmt.Errorf("нет открытой книги")
	}
	// Default file name = the book title from metadata (edited + tags stripped),
	// falling back to the FB2 file name when the title is empty. The date and
	// author are deliberately NOT in the file name: Send to Kindle uses the file
	// name as the book title in the library.
	def := a.exportDefaultFilename(book, path)
	out, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Сохранить EPUB",
		DefaultFilename:  def,
		DefaultDirectory: filepath.Dir(path),
		Filters:          []runtime.FileFilter{{DisplayName: "EPUB (*.epub)", Pattern: "*.epub"}},
	})
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", nil // cancelled
	}
	return a.exportTo(out)
}

// exportTo builds the corrected book and writes it to out atomically. When out
// lands inside the managed library, the index is updated and library:changed is
// emitted so the library list refreshes.
func (a *App) exportTo(out string) (string, error) {
	a.mu.Lock()
	book := a.book
	path := a.path
	a.mu.Unlock()
	if book == nil {
		return "", fmt.Errorf("нет открытой книги")
	}
	exportBook := a.prepareExportBook(book)
	raw, reparsed, err := buildEPUB(exportBook)
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(out, raw); err != nil {
		return "", err
	}
	// If a library book was exported under a new name into its own folder, the
	// old EPUB is replaced (moved to trash) so the card keeps a single EPUB.
	a.removeReplacedLibraryEPUBs(path, out)
	residual := residualCounts(reparsed)
	a.mu.Lock()
	if a.lastRun != nil {
		a.lastRun.residual = residual
	}
	a.mu.Unlock()
	a.refreshLibraryAfterWrite(out)
	return out, nil
}

// exportDefaultFilename returns the suggested save-dialog file name for Export.
func (a *App) exportDefaultFilename(book *model.Book, path string) string {
	title, _ := a.effectiveTitleAuthor(book)
	_, edited := a.editedTitle(book)
	root, _ := a.libraryRoot()
	return exportDefaultBase(title, path, root, edited) + ".epub"
}

// editedTitle reports whether the user changed the metadata title and returns
// the edited title when so. A title equal to the source title is not an edit.
func (a *App) editedTitle(book *model.Book) (string, bool) {
	orig := strings.TrimSpace(metaInfo(book).Title)
	a.mu.Lock()
	e := a.metaEdit
	a.mu.Unlock()
	if e != nil {
		if t := strings.TrimSpace(e.Title); t != "" && t != orig {
			return t, true
		}
	}
	return orig, false
}

// removeReplacedLibraryEPUBs trashes old EPUB files in the same managed-library
// book folder when a new export with another file name lands there. The just
// written out file is kept. Trash failures are ignored: the export itself has
// already succeeded and a leftover file is harmless.
func (a *App) removeReplacedLibraryEPUBs(sourcePath, out string) {
	if strings.TrimSpace(sourcePath) == "" {
		return
	}
	root, err := a.libraryRoot()
	if err != nil || strings.TrimSpace(root) == "" {
		return
	}
	// Only a real managed-library book may have its sibling EPUBs replaced:
	// a stray file that merely happens to live inside the library root must
	// never trash other files in its folder.
	srcDir, ok := library.ManagedBookDir(root, sourcePath)
	if !ok {
		return
	}
	outDir := cleanAbs(filepath.Dir(out))
	if !pathInsideRoot(root, out) || !strings.EqualFold(cleanAbs(srcDir), outDir) {
		return
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return
	}
	outAbs := cleanAbs(out)
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".epub") {
			continue
		}
		p := filepath.Join(outDir, e.Name())
		if strings.EqualFold(cleanAbs(p), outAbs) {
			continue
		}
		_ = deleteBookDir(p)
	}
}

// exportBaseName returns the default EPUB base name (without extension):
// the cleaned book title, or the source file name when the title is empty.
func exportBaseName(title, sourcePath string) string {
	return library.BookFileBase(title, sourcePath)
}

// exportDefaultBase returns the suggested EPUB base name for the save dialog.
// A book opened from the managed library keeps its own file base, so the export
// overwrites that book's EPUB instead of adding a second one, and an FB2 export
// lands next to it under the shared base. When the user edited the metadata
// title, the new title wins for every book. Other files keep the title-based rule.
func exportDefaultBase(title, sourcePath, libraryRoot string, titleEdited bool) string {
	if _, managed := library.ManagedBookDir(libraryRoot, sourcePath); !titleEdited && managed {
		base := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
		const fixedSuffix = ".litagent-fixed"
		if len(base) > len(fixedSuffix) && strings.EqualFold(base[len(base)-len(fixedSuffix):], fixedSuffix) {
			base = base[:len(base)-len(fixedSuffix)]
		}
		if name := library.SafeName(base, 120); name != "" {
			return name
		}
	}
	return exportBaseName(title, sourcePath)
}

// buildEPUB builds the book, runs the export self-check and returns the EPUB
// bytes together with the reparsed book. Nothing is written to disk here.
func buildEPUB(book *model.Book) ([]byte, *model.Book, error) {
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{Version: version}, &buf); err != nil {
		return nil, nil, fmt.Errorf("сборка EPUB: %w", err)
	}
	reparsed, err := selfCheck(book, buf.Bytes())
	if err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), reparsed, nil
}

// selfCheck re-parses the built EPUB and compares structure with the source
// model: a mismatch means the export silently lost content, so the file is not
// written at all. On success it returns the reparsed book, so callers can scan
// the built EPUB without parsing it again.
func selfCheck(book *model.Book, raw []byte) (*model.Book, error) {
	reparsed, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("самопроверка: не удалось прочитать собранный EPUB: %w", err)
	}
	gotSections, gotNoterefs := countBook(reparsed)
	wantSections, wantNoterefs := countBook(book)
	if gotSections != wantSections || gotNoterefs != wantNoterefs {
		return nil, fmt.Errorf(
			"самопроверка не пройдена: абзацев %d (ожидалось %d), сносок %d (ожидалось %d); файл не записан",
			gotSections, wantSections, gotNoterefs, wantNoterefs)
	}
	return reparsed, nil
}

// countBook counts text paragraphs and footnote references. Paragraphs are a
// stable invariant: the cover and front matter may add sections, but they do
// not add text paragraphs that were not in the source. Paragraphs the builder
// intentionally omits (empty, unanchored body paragraphs and empty headings)
// are not counted, otherwise every FB2 with a stray empty <p> would fail the
// export self-check.
func countBook(book *model.Book) (paragraphs, noterefs int) {
	var walkInlines func([]model.Inline)
	walkInlines = func(xs []model.Inline) {
		for _, x := range xs {
			switch n := x.(type) {
			case *model.Link:
				if n.Note {
					noterefs++
				}
				walkInlines(n.Children)
			case *model.Styled:
				walkInlines(n.Children)
			}
		}
	}
	walkBlocks := func(bs []model.Block) {
		for _, b := range bs {
			if p, ok := b.(*model.Paragraph); ok {
				if !epub.ParagraphKept(p) {
					continue
				}
				paragraphs++
				walkInlines(p.Inlines)
			}
		}
	}
	var walkSection func(*model.Section)
	walkSection = func(s *model.Section) {
		walkBlocks(s.Title)
		walkBlocks(s.Content)
		for _, c := range s.Children {
			walkSection(c)
		}
	}
	for _, b := range book.Bodies {
		walkBlocks(b.Title)
		walkBlocks(b.Epigraph)
		for _, s := range b.Sections {
			walkSection(s)
		}
	}
	if book.Notes != nil {
		for _, s := range book.Notes.Sections {
			walkSection(s)
		}
	}
	return paragraphs, noterefs
}

// PreviewPageView is one paginated preview page sent to the frontend.
type PreviewPageView struct {
	Index int    `json:"index"` // 0-based
	Title string `json:"title"`
	HTML  string `json:"html"`
}

// PreviewTOCEntryView is one line of the preview table of contents.
type PreviewTOCEntryView struct {
	Level int    `json:"level"` // 0 = top-level section
	Title string `json:"title"`
	Page  int    `json:"page"` // 0-based page index
}

// PreviewInfoView is returned by PreviewInfo: total page count, the table of
// contents and page 0, so the frontend can render the tab from one round trip.
type PreviewInfoView struct {
	PageCount int                   `json:"pageCount"`
	TOC       []PreviewTOCEntryView `json:"toc"`
	Page      PreviewPageView       `json:"page"`
}

func (a *App) previewPage(page int) (*PreviewPageView, error) {
	a.mu.Lock()
	pages := a.previewPages
	a.mu.Unlock()
	if len(pages) == 0 {
		return &PreviewPageView{Title: "Нет содержимого", HTML: "<p>В книге нет содержимого для предпросмотра.</p>"}, nil
	}
	if page < 0 || page >= len(pages) {
		return nil, fmt.Errorf("страница %d вне диапазона (всего %d)", page+1, len(pages))
	}
	p := pages[page]
	return &PreviewPageView{Index: page, Title: p.title, HTML: p.html}, nil
}

// PreviewInfo returns the total page count, the table of contents and the first
// page of the current book's preview.
func (a *App) PreviewInfo() (*PreviewInfoView, error) {
	a.mu.Lock()
	book := a.book
	count := len(a.previewPages)
	entries := a.previewTOC
	a.mu.Unlock()
	if book == nil {
		return nil, fmt.Errorf("нет открытой книги")
	}
	page, err := a.previewPage(0)
	if err != nil {
		return nil, err
	}
	toc := make([]PreviewTOCEntryView, len(entries))
	for i, e := range entries {
		toc[i] = PreviewTOCEntryView{Level: e.level, Title: e.title, Page: e.page}
	}
	return &PreviewInfoView{PageCount: count, TOC: toc, Page: *page}, nil
}

// PreviewPage returns one page (0-based) of the current book's preview.
func (a *App) PreviewPage(page int) (*PreviewPageView, error) {
	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	if book == nil {
		return nil, fmt.Errorf("нет открытой книги")
	}
	return a.previewPage(page)
}

// --- internals -------------------------------------------------------------

func (a *App) run(enabled []string) (*LoadResult, error) {
	return a.runInternal(enabled, false)
}

func (a *App) runWithDefaults() (*LoadResult, error) {
	return a.runInternal(nil, true)
}

func (a *App) runInternal(enabled []string, defaults bool) (*LoadResult, error) {
	a.mu.Lock()
	path := a.path
	a.mu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Determine format by extension
	ext := strings.ToLower(filepath.Ext(path))
	var book *model.Book

	switch ext {
	case ".fb2":
		book, err = fb2.Parse(f)
		if err != nil {
			return nil, fmt.Errorf("разбор FB2: %w", err)
		}
	case ".epub":
		book, err = epub.Parse(f)
		if err != nil {
			return nil, fmt.Errorf("разбор EPUB: %w", err)
		}
	default:
		return nil, fmt.Errorf("неподдерживаемый формат: %s (поддерживаются .fb2 и .epub)", ext)
	}

	// Recover section titles from obvious heading paragraphs and drop the
	// duplicate plain-text TOC page before linting, so both the warnings and
	// the generated navigation reflect the real chapter titles.
	model.PrepareHeadings(book)

	// Lint before the rules: "Замечания" describes defects of the source file,
	// so a warning must not disappear because a rule removed the element.
	warnings := lintMessages(book)

	profile := rules.DetectLang(book)
	savedRuleSet := false
	if defaults {
		enabled = rules.DefaultApplyIDsFor(profile)
		if rs, ok, err := a.loadRuleSetFor(path); err == nil && ok {
			off := make(map[string]bool, len(rs.Disabled))
			for _, id := range rs.Disabled {
				off[id] = true
			}
			filtered := make([]string, 0, len(enabled))
			for _, id := range enabled {
				if !off[id] {
					filtered = append(filtered, id)
				}
			}
			enabled = filtered
			savedRuleSet = true
		}
	}
	enabledSet := make(map[string]bool, len(enabled))
	for _, id := range enabled {
		enabledSet[id] = true
	}
	eng := rules.NewEngineForLang(profile, func(id string) bool { return enabledSet[id] })
	findings := eng.Run(book)
	guardRejected := eng.GuardRejected()

	a.mu.Lock()
	a.book = book
	a.previewPages, a.previewTOC = buildPreviewPages(book)
	a.lastRun = &runState{
		path:          path,
		profile:       profile,
		findings:      findings,
		warnings:      warnings,
		enabled:       copyBoolMap(enabledSet),
		guardRejected: guardRejected,
	}
	a.mu.Unlock()

	res := buildResult(path, book, profile, findings, enabledSet, guardRejected, warnings)
	res.RuleSetSaved = savedRuleSet
	return res, nil
}

// ruleSetKey returns the book key used for rulesets.json.
func (a *App) ruleSetKey(path string) string {
	root, err := a.libraryRoot()
	if err != nil {
		root = ""
	}
	return bookKey(path, root)
}

func (a *App) loadRuleSetFor(path string) (library.RuleSet, bool, error) {
	return a.libraryStore().LoadRuleSet(a.ruleSetKey(path))
}

func copyBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// lintMessages converts model issues into the strings shown in the UI.
func lintMessages(book *model.Book) []string {
	issues := epub.Lint(book)
	out := make([]string, 0, len(issues))
	for _, i := range issues {
		prefix := "• "
		if i.Severity == "error" {
			prefix = "✕ "
		}
		out = append(out, prefix+i.Message)
	}
	return out
}

func buildResult(path string, book *model.Book, profile string, findings []rules.Finding, enabled map[string]bool, guardRejected int, warnings []string) *LoadResult {
	counts := make(map[string]int)
	for _, f := range findings {
		counts[f.RuleID]++
	}

	stats := make([]RuleStat, 0)
	for _, m := range rules.CatalogFor(profile) {
		stats = append(stats, RuleStat{
			ID:       m.ID,
			Name:     m.Name,
			Category: m.Category,
			Level:    m.Level.String(),
			Count:    counts[m.ID],
			Enabled:  enabled[m.ID],
		})
	}

	// Send up to perRuleCap examples per rule. Scanning all findings (no early
	// break) ensures every rule's first occurrences are included regardless of
	// their position in the document.
	sent := make(map[string]int)
	views := make([]FindingView, 0, 4096)
	for _, f := range findings {
		if sent[f.RuleID] >= perRuleCap {
			continue
		}
		sent[f.RuleID]++
		views = append(views, FindingView{
			RuleID:       f.RuleID,
			Section:      f.Section,
			Context:      f.Context,
			AfterContext: f.AfterContext,
			Before:       f.Before,
			After:        f.After,
		})
	}

	return &LoadResult{
		Path:          path,
		Name:          filepath.Base(path),
		Meta:          metaInfo(book),
		Rules:         stats,
		Findings:      views,
		Total:         len(findings),
		Truncated:     len(findings) > len(views),
		GuardRejected: guardRejected,
		Profile:       profile,
		Processed:     book.Meta.ProcessedBy,
		Warnings:      warnings,
	}
}

func metaInfo(book *model.Book) MetaInfo {
	m := book.Meta
	author := ""
	if len(m.Authors) > 0 {
		a := m.Authors[0]
		author = strings.TrimSpace(strings.Join(nonEmpty(a.First, a.Middle, a.Last), " "))
		if author == "" {
			author = a.Nick
		}
	}
	sections := 0
	for _, b := range book.Bodies {
		sections += len(b.Sections)
	}
	return MetaInfo{
		Title:    m.Title,
		Author:   author,
		Lang:     m.Lang,
		Sections: sections,
		HasCover: m.CoverHref != "",
	}
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
