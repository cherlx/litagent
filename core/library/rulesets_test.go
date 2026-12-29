package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRuleSetSaveLoadDelete(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	if _, ok, err := s.LoadRuleSet("lib:book1"); err != nil || ok {
		t.Fatalf("empty store: ok=%v err=%v", ok, err)
	}
	// Duplicates/whitespace/empty IDs are normalized and sorted.
	if err := s.SaveRuleSet("lib:book1", []string{" quotes ", "dehyph", "quotes", ""}); err != nil {
		t.Fatal(err)
	}
	rs, ok, err := s.LoadRuleSet("lib:book1")
	if err != nil || !ok {
		t.Fatalf("load: ok=%v err=%v", ok, err)
	}
	if want := []string{"dehyph", "quotes"}; !reflect.DeepEqual(rs.Disabled, want) {
		t.Errorf("disabled = %v, want %v", rs.Disabled, want)
	}
	// Persisted across Store instances.
	s2 := NewStore(dir)
	rs2, ok2, err := s2.LoadRuleSet("lib:book1")
	if err != nil || !ok2 || !reflect.DeepEqual(rs2.Disabled, rs.Disabled) {
		t.Errorf("new store load: %+v ok=%v err=%v", rs2, ok2, err)
	}
	// Another key is independent.
	if _, ok, _ := s.LoadRuleSet("lib:book2"); ok {
		t.Error("unexpected ruleset for another key")
	}

	// Saving an empty set removes the entry.
	if err := s.SaveRuleSet("lib:book1", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadRuleSet("lib:book1"); err != nil || ok {
		t.Errorf("empty save did not delete entry: ok=%v err=%v", ok, err)
	}

	if err := s.SaveRuleSet("lib:book3", []string{"quotes"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRuleSet("lib:book3"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.LoadRuleSet("lib:book3"); ok {
		t.Error("DeleteRuleSet did not remove entry")
	}
	if err := s.SaveRuleSet("  ", []string{"quotes"}); err == nil {
		t.Error("expected error for empty key")
	}
}

func TestRuleSetCorruptFileIsIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, rulesetsFile), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)
	if _, ok, err := s.LoadRuleSet("k"); err != nil || ok {
		t.Fatalf("corrupt file: ok=%v err=%v", ok, err)
	}
	if err := s.SaveRuleSet("k", []string{"dehyph"}); err != nil {
		t.Fatalf("save over corrupt file: %v", err)
	}
	if rs, ok, err := s.LoadRuleSet("k"); err != nil || !ok || len(rs.Disabled) != 1 {
		t.Errorf("after save: %+v ok=%v err=%v", rs, ok, err)
	}
}
