package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"litagent/core/epub"
	"litagent/core/epubcheck"
	"litagent/core/model"
	"litagent/core/rules"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Event names used to deliver an asynchronous fix run to the UI.
const (
	eventFixDone   = "epubcheck:fixed"
	eventFixFailed = "epubcheck:fixfailed"
)

// FixEPUBResult describes one completed repair.
type FixEPUBResult struct {
	OutPath  string            `json:"outPath"`
	After    *epubcheck.Report `json:"after"`    // nil when EPUBCheck is unavailable
	Warnings []string          `json:"warnings"` // model lint, not blocking
}

// FixEPUB repairs an EPUB by re-building it through the model: this is what
// litagent already does for every book, and it replaces the whole package, the
// XHTML, the navigation and the encodings, so most EPUBCheck findings vanish by
// construction. A book inside the managed library is overwritten in place (its
// folder is the source of truth); any other file is left untouched and the
// result is written next to it as <name>.litagent-fixed.epub. The repair is
// re-checked. The work runs in a goroutine; the result arrives on eventFixDone
// and a failure on eventFixFailed.
func (a *App) FixEPUB(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("файл не выбран")
	}
	out := a.fixOutPath(path)
	go func() {
		res, err := a.fixEPUB(path, out)
		if err != nil {
			runtime.EventsEmit(a.ctx, eventFixFailed, err.Error())
			return
		}
		runtime.EventsEmit(a.ctx, eventFixDone, res)
	}()
	return nil
}

// fixOutPath returns where the repaired EPUB is written: a book inside the
// managed library is overwritten in place, any other file gets a sibling copy.
func (a *App) fixOutPath(path string) string {
	if root, err := a.libraryRoot(); err == nil && pathInsideRoot(root, path) {
		return path
	}
	return fixedPath(path)
}

// fixEPUB is the synchronous repair used by FixEPUB and by tests.
func (a *App) fixEPUB(path, out string) (*FixEPUBResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	book, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, err // includes epub.ErrDRMProtected
	}
	model.PrepareHeadings(book)
	rules.DefaultEngineFor(rules.DetectLang(book)).Run(book)
	warnings := lintMessages(book)

	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{Version: version}, &buf); err != nil {
		return nil, fmt.Errorf("сборка EPUB: %w", err)
	}
	if err := selfCheck(book, buf.Bytes()); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(out, buf.Bytes()); err != nil {
		return nil, err
	}
	a.refreshLibraryAfterWrite(out)

	res := &FixEPUBResult{OutPath: out, Warnings: warnings}
	// Re-check when the validator is available (lite builds may have no Java);
	// a re-check failure must not discard the repaired file.
	if runner, err := locateFn(); err == nil {
		if rep, err := epubcheck.Run(runner.Java, runner.Jar, out, 120*time.Second); err == nil {
			res.After = rep
		}
	}
	return res, nil
}

// locateFn is a test seam: EPUBCheck discovery is slow enough (it may unpack the
// bundled runtime) that the repair tests stub it out.
var locateFn = epubcheck.Locate

// fixedPath returns the repaired file name: the source name plus a suffix, so
// the original file is never touched.
func fixedPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".litagent-fixed.epub"
}
