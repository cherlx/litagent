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
