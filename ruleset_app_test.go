package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/library"
)

func ruleStat(t *testing.T, res *LoadResult, id string) RuleStat {
	t.Helper()
	for _, r := range res.Rules {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("rule %q not found in result", id)
	return RuleStat{}
}

func enabledIDsExcept(res *LoadResult, skip ...string) []string {
	skipSet := make(map[string]bool, len(skip))
	for _, id := range skip {
		skipSet[id] = true
	}
	out := make([]string, 0, len(res.Rules))
	for _, r := range res.Rules {
		if !skipSet[r.ID] {
			out = append(out, r.ID)
		}
	}
	return out
}

func copySampleForRuleset(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(sampleFB2)
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	path := filepath.Join(t.TempDir(), "book.fb2")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBookKey(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Автор", "Книга (1)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fb2 := filepath.Join(dir, "book.fb2")
	epub := filepath.Join(dir, "book.epub")
	want := "lib:" + strings.ToLower(filepath.ToSlash(filepath.Join("Автор", "Книга (1)")))
	if got := bookKey(fb2, root); got != want {
		t.Errorf("bookKey(fb2) = %q, want %q", got, want)
	}
	if got := bookKey(epub, root); got != want {
		t.Errorf("bookKey(epub) = %q, want %q (FB2 and EPUB of one card must share a key)", got, want)
	}
	if got := bookKeyFromDir(dir, root); got != want {
		t.Errorf("bookKeyFromDir = %q, want %q", got, want)
	}
	external := filepath.Join(t.TempDir(), "other.fb2")
	gotExt := bookKey(external, root)
	if !strings.HasPrefix(gotExt, "file:") {
		t.Errorf("external key = %q, want file: prefix", gotExt)
	}
	if gotExt == bookKey(filepath.Join(t.TempDir(), "other.fb2"), root) {
		t.Error("different external files must have different keys")
	}
	// No root → external key even for a path that looks like a library book.
	if got := bookKey(fb2, ""); !strings.HasPrefix(got, "file:") {
		t.Errorf("bookKey with empty root = %q, want file: prefix", got)
	}
	// Files inside the root but outside the managed layout are keyed by their
	// own path, so unrelated files never share a per-book rule profile.
	strayA := filepath.Join(root, "Автор", "one.epub")
	strayB := filepath.Join(root, "Автор", "two.epub")
	keyA, keyB := bookKey(strayA, root), bookKey(strayB, root)
	if !strings.HasPrefix(keyA, "file:") || !strings.HasPrefix(keyB, "file:") {
		t.Errorf("stray files must use file: keys, got %q and %q", keyA, keyB)
	}
	if keyA == keyB {
		t.Errorf("different stray files share a key: %q", keyA)
	}
}

func TestRuleSetPersistsAcrossReopen(t *testing.T) {
	t.Setenv("LITAGENT_DATA", filepath.Join(t.TempDir(), "data"))
	t.Setenv("LITAGENT_LIBRARY", filepath.Join(t.TempDir(), "library"))
	a := NewApp()
	bookPath := copySampleForRuleset(t)

	res, err := a.loadPath(bookPath)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.RuleSetSaved {
		t.Error("fresh book must not have RuleSetSaved=true")
	}
	if !ruleStat(t, res, "quotes").Enabled {
		t.Fatal("quotes must be enabled by default")
	}

	// Untick quotes (as the UI does: Reload with the remaining enabled IDs).
	res2, err := a.Reload(enabledIDsExcept(res, "quotes"))
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !res2.RuleSetSaved {
		t.Error("RuleSetSaved must be true after saving a disabled rule")
	}
	if ruleStat(t, res2, "quotes").Enabled {
		t.Error("quotes should be disabled after Reload")
	}
	if !ruleStat(t, res2, "mixed-script").Enabled {
		t.Error("new rule mixed-script should remain enabled")
	}

	// A fresh App opening the same book applies the saved profile.
	b := NewApp()
	res3, err := b.loadPath(bookPath)
	if err != nil {
		t.Fatalf("loadPath (second app): %v", err)
	}
	if !res3.RuleSetSaved {
		t.Error("reopened book must have RuleSetSaved=true")
	}
	if ruleStat(t, res3, "quotes").Enabled {
		t.Error("quotes must stay disabled after reopen")
	}
	if !ruleStat(t, res3, "dehyph").Enabled {
		t.Error("other rules must stay enabled after reopen")
	}

	// Reset forgets the profile and re-enables every rule of the profile.
	res4, err := b.ResetRuleSet()
	if err != nil {
		t.Fatalf("ResetRuleSet: %v", err)
	}
	if res4.RuleSetSaved {
		t.Error("RuleSetSaved must be false after ResetRuleSet")
	}
	if !ruleStat(t, res4, "quotes").Enabled {
		t.Error("quotes must be enabled after reset")
	}
	c := NewApp()
	res5, err := c.loadPath(bookPath)
	if err != nil {
		t.Fatal(err)
	}
	if res5.RuleSetSaved || !ruleStat(t, res5, "quotes").Enabled {
		t.Error("reset profile was not persisted")
	}
}

func TestRuleSetIgnoresUnknownIDsAndEnablesNewRules(t *testing.T) {
	// Prepare a saved set manually with an obsolete ID and one real rule.
	t.Setenv("LITAGENT_DATA", filepath.Join(t.TempDir(), "data"))
	libRoot := filepath.Join(t.TempDir(), "library")
	t.Setenv("LITAGENT_LIBRARY", libRoot)
	bookPath := copySampleForRuleset(t)
	store := library.NewStore(library.DefaultDir())
	if err := store.SaveRuleSet(bookKey(bookPath, libRoot), []string{"no-such-rule", "quotes"}); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	res, err := a.loadPath(bookPath)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if !res.RuleSetSaved {
		t.Error("saved profile with quotes disabled not applied")
	}
	if ruleStat(t, res, "quotes").Enabled {
		t.Error("quotes should be disabled")
	}
	if !ruleStat(t, res, "mixed-script").Enabled {
		t.Error("a rule not listed in Disabled (new catalog rule) must be enabled")
	}
	if !ruleStat(t, res, "dehyph").Enabled {
		t.Error("dehyph should be enabled")
	}

	// Re-enabling everything removes the saved entry.
	res2, err := a.Reload(enabledIDsExcept(res))
	if err != nil {
		t.Fatal(err)
	}
	if res2.RuleSetSaved {
		t.Error("all rules enabled must clear RuleSetSaved")
	}
	if _, ok, _ := store.LoadRuleSet(bookKey(bookPath, libRoot)); ok {
		t.Error("saved entry must be removed when no rules are disabled")
	}
}

func TestResetRuleSetWithoutBookFails(t *testing.T) {
	a := newIsolatedApp(t)
	if _, err := a.ResetRuleSet(); err == nil {
		t.Error("expected error when no book is open")
	}
}

func TestLibraryDeleteRemovesRuleSet(t *testing.T) {
	stubTrash(t)
	a, root := setupLibrary(t)
	src := t.TempDir()
	one := filepath.Join(src, "one.fb2")
	writeMinimalFB2(t, one, "Книга с профилем")
	if err := a.LibraryImport([]string{one}); err != nil {
		t.Fatalf("LibraryImport: %v", err)
	}
	st := waitLibrary(t, a, func(s *LibraryStateView) bool { return len(s.Books) == 1 })
	waitLibraryIdle(t, a)
	bookPath := st.Books[0].Path
	key := bookKeyFromDir(bookPath, root)
	store := a.libraryStore()
	if err := store.SaveRuleSet(key, []string{"quotes"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.LoadRuleSet(key); !ok {
		t.Fatal("ruleset was not saved")
	}
	done, err := a.LibraryDelete([]string{bookPath})
	if err != nil || done.Deleted != 1 {
		t.Fatalf("LibraryDelete = %+v err=%v", done, err)
	}
	if _, ok, _ := store.LoadRuleSet(key); ok {
		t.Error("deleted library book still has a saved ruleset")
	}
}
