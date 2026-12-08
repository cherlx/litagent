package rules

import (
	"strings"
	"testing"
)

func findByRule(fs []Finding, id string) *Finding {
	for i := range fs {
		if fs[i].RuleID == id {
			return &fs[i]
		}
	}
	return nil
}

func TestDehyphDictGated(t *testing.T) {
	// Known word → auto-joined (level B), across a space or a line break.
	for _, in := range []string{"сло- во", "сло-\nво"} {
		got, fs := runPara(in)
		if got != "слово" {
			t.Errorf("in %q: known word not auto-joined: %q", in, got)
		}
		if f := findByRule(fs, "dehyph"); f == nil || f.Level != ConfB {
			t.Errorf("in %q: expected B-level dehyph, got %+v", in, f)
		}
	}
	// Unknown joined form → left untouched, nothing reported: guessing here
	// would rewrite real compounds.
	got, fs := runPara("ккк- ппп")
	if got != "ккк- ппп" {
		t.Errorf("unknown join applied: %q", got)
	}
	if f := findByRule(fs, "dehyph"); f != nil {
		t.Errorf("unknown join reported: %+v", f)
	}
	// A real compound (hyphen, no space) is never matched.
	if _, fs3 := runPara("что-то там"); findByRule(fs3, "dehyph") != nil {
		t.Error("compound word wrongly flagged")
	}
}

func TestDehyphSuspendedHyphen(t *testing.T) {
	// A suspended hyphen ("трёх- и четырёхэтажный") must keep its hyphen and not
	// be joined — the hyphen marks an omitted shared part. (The conjunction may
	// still get a non-breaking space after it from nbsp-prep; that is a separate,
	// correct change, so we assert the hyphen+conjunction prefix.)
	cases := []struct{ in, keep string }{
		{"застроен трех- и четырехэтажными домами", "трех- и"},
		{"одно- или двухкомнатная квартира", "одно- или"},
		{"радио- и телепередачи", "радио- и"},
	}
	for _, c := range cases {
		got, fs := runPara(c.in)
		if !strings.Contains(got, c.keep) {
			t.Errorf("in %q: suspended hyphen altered: %q", c.in, got)
		}
		if f := findByRule(fs, "dehyph"); f != nil {
			t.Errorf("in %q: suspended hyphen wrongly flagged: %+v", c.in, f)
		}
	}
}

func TestEllSpaced(t *testing.T) {
	got, _ := runPara("вот . . . и дальше")
	if strings.Contains(got, ". .") || !strings.Contains(got, "…") {
		t.Errorf("spaced ellipsis not collapsed: %q", got)
	}
	// A dot followed by a letter (abbreviation spacing) must stay intact.
	if got := applyA("аб т. е. вг"); strings.Contains(got, "…") {
		t.Errorf("abbreviation wrongly turned into ellipsis: %q", got)
	}
}

func TestNbspUnits(t *testing.T) {
	got, _ := runPara("вес 5 кг ровно")
	if !strings.Contains(got, "5"+nbsp+"кг") {
		t.Errorf("unit not glued: %q", got)
	}
	got2, _ := runPara("в 2024 г. вышла")
	if !strings.Contains(got2, "2024"+nbsp+"г") {
		t.Errorf("year not glued: %q", got2)
	}
	// A spelled-out word is not a unit and must keep an ordinary space.
	got3, _ := runPara("дал 5 яблок")
	if strings.Contains(got3, "5"+nbsp) {
		t.Errorf("non-unit wrongly glued: %q", got3)
	}
}

func TestLevelBApplies(t *testing.T) {
	// Dialogue dash (B) applies.
	got, fs := runPara("- еще не время")
	want := "— еще не" + nbsp + "время" // dialog-dash + nbsp-prep (B)
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if findByRule(fs, "dialog-dash") == nil {
		t.Error("expected dialog-dash to apply")
	}
}
