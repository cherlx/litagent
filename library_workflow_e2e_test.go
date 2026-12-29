package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litagent/core/epub"
	"litagent/core/rules"
)

// TestLibraryWorkflowE2E walks one book through the whole application:
// import into a temporary library -> open and proofread -> disable/reset a rule
// -> edit metadata -> export EPUB -> report -> delete one format -> delete book.
// All file operations stay inside t.TempDir(); no real library is touched.
func TestLibraryWorkflowE2E(t *testing.T) {
	stubTrash(t)
	a, _ := setupLibrary(t)

	if err := a.LibraryImport([]string{dirtyRUFB2}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookDir := st.Books[0].Path
	sourcePath := ""
	for _, f := range st.Books[0].Formats {
		if f.Format == "fb2" {
			sourcePath = f.Path
		}
	}
	if sourcePath == "" {
		t.Fatalf("imported book has no FB2: %+v", st.Books[0])
	}

	res, err := a.OpenPath(sourcePath)
	if err != nil {
		t.Fatalf("OpenPath: %v", err)
	}
	if res.Profile != rules.LangRU || res.Total == 0 {
		t.Fatalf("open result: profile=%q total=%d", res.Profile, res.Total)
	}
	if !strings.Contains(a.Version(), ".") {
		t.Errorf("version = %q, want a date", a.Version())
	}

	// Disable one rule: the choice is persisted for this book.
	var enabled []string
	for _, r := range res.Rules {
		if r.ID != "quotes" {
			enabled = append(enabled, r.ID)
		}
	}
	res, err = a.Reload(enabled)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !res.RuleSetSaved {
		t.Error("rule set was not reported as saved")
	}
	for _, r := range res.Rules {
		if r.ID == "quotes" && r.Enabled {
			t.Error("quotes rule is still enabled after Reload")
		}
	}
	res, err = a.ResetRuleSet()
	if err != nil {
		t.Fatalf("ResetRuleSet: %v", err)
	}
	if res.RuleSetSaved {
		t.Error("rule set still reported as saved after reset")
	}

	meta, err := a.GetMetadata()
	if err != nil {
		t.Fatalf("GetMetadata: %v", err)
	}
	meta.Title = "Новое название"
	if err := a.SetMetadata(meta); err != nil {
		t.Fatalf("SetMetadata: %v", err)
	}
	if got := a.exportDefaultFilename(a.book, a.path); got != "Новое название.epub" {
		t.Fatalf("default filename = %q", got)
	}
	out, err := a.exportTo(filepath.Join(bookDir, "Новое название.epub"))
	if err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read exported EPUB: %v", err)
	}
	exported, err := epub.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("parse exported EPUB: %v", err)
	}
	if exported.Meta.Title != "Новое название" {
		t.Errorf("exported title = %q", exported.Meta.Title)
	}

	report, err := a.buildReportAt(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), a.Version())
	if err != nil {
		t.Fatalf("buildReportAt: %v", err)
	}
	if !strings.Contains(report, "## После сборки") || strings.Contains(report, "Экспорт EPUB в этой сессии ещё не выполнялся") {
		t.Errorf("report was not updated after export:\n%s", report)
	}

	st = waitLibrary(t, a, func(s *LibraryStateView) bool {
		return len(s.Books) == 1 && s.Books[0].HasFormat("fb2") && s.Books[0].HasFormat("epub")
	})
	bookPath := st.Books[0].Path
	if _, err := a.LibraryDeleteFiles([]string{bookPath}, []string{"epub"}); err != nil {
		t.Fatalf("LibraryDeleteFiles: %v", err)
	}
	st = waitLibrary(t, a, func(s *LibraryStateView) bool {
		return len(s.Books) == 1 && s.Books[0].HasFormat("fb2") && !s.Books[0].HasFormat("epub")
	})
	if st.Books[0].Path != bookPath {
		t.Fatalf("book card changed after deleting EPUB: %q != %q", st.Books[0].Path, bookPath)
	}

	done, err := a.LibraryDelete([]string{bookPath})
	if err != nil || done.Deleted != 1 || len(done.Errors) != 0 {
		t.Fatalf("LibraryDelete = %+v, err=%v", done, err)
	}
	st = waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 0 })
	if len(st.Books) != 0 {
		t.Fatalf("library not empty after delete: %+v", st.Books)
	}
}
