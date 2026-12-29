package rules

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func TestMixedScriptBasic(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"lowercase c", "Он cказал это.", "Он сказал это."},
		{"capital O in word", "Здорoво", "Здорово"},
		{"vse", "вce", "все"},
		{"uppercase homoglyph", "Cлово", "Слово"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, fs := runPara(c.in)
			if got != c.want {
				t.Fatalf("runPara(%q) = %q, want %q", c.in, got, c.want)
			}
			f := findByRule(fs, "mixed-script")
			if f == nil {
				t.Fatalf("no mixed-script finding for %q (findings: %+v)", c.in, fs)
			}
			if f.Level != ConfB || f.Category != "spelling" {
				t.Errorf("finding = %+v, want ConfB/spelling", *f)
			}
			if !strings.Contains(f.Context, "⟦") || !strings.Contains(f.Context, "⟧") {
				t.Errorf("context not marked: %q", f.Context)
			}
		})
	}
}

func TestMixedScriptFindingFields(t *testing.T) {
	_, fs := runPara("Он cказал это.")
	f := findByRule(fs, "mixed-script")
	if f == nil {
		t.Fatal("no finding")
	}
	if f.Before != "cказал" || f.After != "сказал" {
		t.Errorf("Before/After = %q -> %q", f.Before, f.After)
	}
	if !strings.Contains(f.Context, "⟦cказал⟧") {
		t.Errorf("Context = %q", f.Context)
	}
	if !strings.Contains(f.AfterContext, "⟦сказал⟧") {
		t.Errorf("AfterContext = %q", f.AfterContext)
	}
}

func TestMixedScriptLeavesUnknownAndNonMixedAlone(t *testing.T) {
	for _, in := range []string{"cкака", "Xbox", "OK", "P.S.", "Hello world", "чистый текст", "aбвc"} {
		got, fs := runPara(in)
		if got != in {
			t.Errorf("in %q changed to %q", in, got)
		}
		if f := findByRule(fs, "mixed-script"); f != nil {
			t.Errorf("in %q unexpected finding %+v", in, f)
		}
	}
}

func TestMixedScriptDisabled(t *testing.T) {
	para := &model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Он cказал это."}}}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{Content: []model.Block{para}}}}}}
	fs := NewEngineFor(func(id string) bool { return id != "mixed-script" }).Run(book)
	got := para.Inlines[0].(*model.Text).Value
	if got != "Он cказал это." {
		t.Errorf("disabled rule changed text: %q", got)
	}
	if findByRule(fs, "mixed-script") != nil {
		t.Errorf("disabled rule reported a finding: %+v", fs)
	}
}

func TestMixedScriptIdempotent(t *testing.T) {
	got1, fs1 := runPara("Он cказал это.")
	if findByRule(fs1, "mixed-script") == nil {
		t.Fatal("first run did not fix mixed-script")
	}
	got2, fs2 := runPara(got1)
	if got2 != got1 {
		t.Errorf("second run changed text: %q -> %q", got1, got2)
	}
	if findByRule(fs2, "mixed-script") != nil {
		t.Errorf("second run reported mixed-script again: %+v", fs2)
	}
}

func TestMixedScriptSkipsMarkupSplitWords(t *testing.T) {
	para := &model.Paragraph{Inlines: []model.Inline{
		&model.Text{Value: "c"},
		&model.Styled{Kind: model.StyleEmphasis, Children: []model.Inline{&model.Text{Value: "казал"}}},
	}}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{Content: []model.Block{para}}}}}}
	fs := DefaultEngine().Run(book)
	if findByRule(fs, "mixed-script") != nil {
		t.Errorf("word split by markup was rewritten: %+v", fs)
	}
	if got := para.Inlines[0].(*model.Text).Value; got != "c" {
		t.Errorf("first text node changed: %q", got)
	}
}

func TestMixedScriptProfiles(t *testing.T) {
	if !catalogHas(LangRU, "mixed-script") {
		t.Error("mixed-script missing from Russian profile")
	}
	if catalogHas(LangEN, "mixed-script") {
		t.Error("mixed-script leaked into English profile")
	}
	if catalogHas(LangUniversal, "mixed-script") {
		t.Error("mixed-script leaked into universal profile")
	}
	para := &model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Он cказал это."}}}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{Content: []model.Block{para}}}}}}
	fs := NewEngineForLang(LangEN, func(string) bool { return true }).Run(book)
	if findByRule(fs, "mixed-script") != nil {
		t.Errorf("mixed-script fired in English profile: %+v", fs)
	}
	if got := para.Inlines[0].(*model.Text).Value; got != "Он cказал это." {
		t.Errorf("English profile changed text: %q", got)
	}
}

func TestMixedScriptPipelineOrder(t *testing.T) {
	idx := func(id string) int {
		for i := range pipeline {
			if pipeline[i].id == id {
				return i
			}
		}
		return -1
	}
	sp, mixed, dehyph := idx("sp-ws"), idx("mixed-script"), idx("dehyph")
	if sp < 0 || mixed < 0 || dehyph < 0 {
		t.Fatalf("pipeline ids missing: sp-ws=%d mixed-script=%d dehyph=%d", sp, mixed, dehyph)
	}
	if !(sp < mixed && mixed < dehyph) {
		t.Errorf("pipeline order sp-ws=%d mixed-script=%d dehyph=%d, want sp-ws < mixed-script < dehyph", sp, mixed, dehyph)
	}
}

func TestMixedScriptWithSpacesAndParagraph(t *testing.T) {
	got, fs := runPara("  Он   cказал   это.  ")
	if !strings.Contains(got, "сказал") || strings.Contains(got, "cказал") {
		t.Errorf("got %q", got)
	}
	if findByRule(fs, "mixed-script") == nil {
		t.Errorf("no mixed-script finding: %+v", fs)
	}
}

func catalogHas(lang, id string) bool {
	for _, m := range CatalogFor(lang) {
		if m.ID == id {
			return true
		}
	}
	return false
}
