package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultDirOverride(t *testing.T) {
	t.Setenv("LITAGENT_DATA", filepath.Join("some", "dir"))
	if got := DefaultDir(); got != filepath.Clean(filepath.Join("some", "dir")) {
		t.Fatalf("DefaultDir = %q", got)
	}
}

func TestSortValueValidation(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	valid := []string{
		"title", "author", "series", "format", "processed", "lang", "mtime", "added", "size",
		"title:asc", "author:desc", "format:asc", "processed:desc", "lang:asc", "size:asc", "mtime:desc",
	}
	for _, sort := range valid {
		if err := s.SaveSettings(Settings{Sort: sort}); err != nil {
			t.Fatal(err)
		}
		got, err := s.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if got.Sort != sort {
			t.Errorf("sort %q normalized to %q, want preserved", sort, got.Sort)
		}
	}
	for _, sort := range []string{"", "bogus", "title:sideways", "format:asc:extra", ":asc", "size:"} {
		if err := s.SaveSettings(Settings{Sort: sort}); err != nil {
			t.Fatal(err)
		}
		got, err := s.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if got.Sort != "title" {
			t.Errorf("invalid sort %q normalized to %q, want title", sort, got.Sort)
		}
	}
}

func TestSettingsNormalization(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	if err := s.SaveSettings(Settings{LibraryPath: "  ", View: "bad", Sort: "bad"}); err != nil {
		t.Fatal(err)
	}
	st, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if st.LibraryPath != "" || st.View != "grid" || st.Sort != "title" || st.Version != SchemaVersion {
		t.Fatalf("normalized = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, settingsFile)); err != nil {
		t.Fatalf("settings not written: %v", err)
	}
}

func TestCorruptSettingsFallBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)
	st, err := s.LoadSettings()
	if err != nil {
		t.Fatalf("corrupt settings must not fail: %v", err)
	}
	if st != defaultSettings() {
		t.Fatalf("corrupt settings = %+v, want defaults %+v", st, defaultSettings())
	}
	if err := s.SaveSettings(Settings{View: "list", Sort: "size"}); err != nil {
		t.Fatalf("save over corrupt settings: %v", err)
	}
	st, err = s.LoadSettings()
	if err != nil || st.View != "list" || st.Sort != "size" {
		t.Fatalf("settings after repair = %+v, err=%v", st, err)
	}
}

func TestDirIsEmpty(t *testing.T) {
	dir := t.TempDir()
	if !DirIsEmpty(dir) {
		t.Error("new empty dir must be empty")
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if DirIsEmpty(dir) {
		t.Error("non-empty dir must not be empty")
	}
	if DirIsEmpty(filepath.Join(t.TempDir(), "missing")) {
		t.Error("missing dir must not be treated as empty")
	}
}
