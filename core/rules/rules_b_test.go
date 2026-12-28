package rules

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func TestQuotesBasic(t *testing.T) {
	got, _ := runPara(`Он сказал "привет" ей.`)
	want := `Он сказал «привет» ей.`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestQuotesNested(t *testing.T) {
	got, _ := runPara(`сказал "да "точно" верно"`)
	want := `сказал «да „точно“ верно»`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestQuotesAcrossMarkup(t *testing.T) {
	// "слово bold конец" where the opening quote is in run 1 and the closing in
	// run 3 — shared state across markup must still pair them.
	para := &model.Paragraph{Inlines: []model.Inline{
		&model.Text{Value: `он "`},
		&model.Styled{Kind: model.StyleStrong, Children: []model.Inline{&model.Text{Value: "очень"}}},
		&model.Text{Value: `" сказал`},
	}}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{Content: []model.Block{para}}}}}}
	DefaultEngine().Run(book)

	if v := para.Inlines[0].(*model.Text).Value; v != "он «" {
		t.Errorf("run0 = %q, want %q", v, "он «")
	}
	if v := para.Inlines[2].(*model.Text).Value; v != "» сказал" {
		t.Errorf("run2 = %q, want %q", v, "» сказал")
	}
}

func TestSpAfterClose(t *testing.T) {
	cases := []struct{ in, want string }{
		{"(1917)год", "(1917) год"},
		{"«нет»он", "«нет» он"},
		{"а)Первый", "а) Первый"},
	}
	for _, c := range cases {
		if got, _ := runPara(c.in); got != c.want {
			t.Errorf("in %q: got %q, want %q", c.in, got, c.want)
		}
	}
	// Latin/technical text after a bracket is left alone (guard is Cyrillic-only).
	if got, _ := runPara("(x)abc"); got != "(x)abc" {
		t.Errorf("Latin after bracket wrongly spaced: %q", got)
	}
}

func TestDialogDash(t *testing.T) {
	for _, in := range []string{"- Привет", "– Привет", "— Привет"} {
		got, _ := runPara(in)
		if got != "— Привет" {
			t.Errorf("in %q: got %q, want %q", in, got, "— Привет")
		}
	}
	// A hyphen in the middle of a line is not a dialogue dash.
	got, _ := runPara("что-то")
	if got != "что-то" {
		t.Errorf("mid-line hyphen changed: %q", got)
	}
}

func TestNbspPrep(t *testing.T) {
	got, _ := runPara("в лесу родилась")
	want := "в" + nbsp + "лесу родилась"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Consecutive short words must both get nbsp.
	got2, _ := runPara("и к дому")
	want2 := "и" + nbsp + "к" + nbsp + "дому"
	if got2 != want2 {
		t.Errorf("got %q, want %q", got2, want2)
	}
}

func TestNbspInit(t *testing.T) {
	got, _ := runPara("А. С. Пушкин")
	want := "А." + nbsp + "С. Пушкин"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A second pass over already corrected text must not report the same edits
// again: re-opening a processed EPUB runs the rules over their own output.
func TestNbspRulesIdempotent(t *testing.T) {
	cases := []struct{ lang, in string }{
		{LangRU, "А. С. Пушкин и т. д. — 5 % в лесу"},
		{LangEN, "Mr. Smith met Dr. Jones at 5 % off."},
	}
	for _, c := range cases {
		enabled := map[string]bool{}
		for _, id := range DefaultApplyIDsFor(c.lang) {
			enabled[id] = true
		}
		apply := func(id string) bool { return enabled[id] }
		book := bookWithLang(c.lang, c.in)
		if fs := NewEngineForLang(c.lang, apply).Run(book); len(fs) == 0 {
			t.Fatalf("%s: raw text produced no findings", c.in)
		}
		text := book.Bodies[0].Sections[0].Content[0].(*model.Paragraph).Inlines[0].(*model.Text).Value
		book2 := bookWithLang(c.lang, text)
		if fs := NewEngineForLang(c.lang, apply).Run(book2); len(fs) != 0 {
			t.Errorf("%s: second pass over %q reported %d findings: %+v", c.in, text, len(fs), fs)
		}
	}
}

func TestApostrophe(t *testing.T) {
	got, _ := runPara("д'Артаньян")
	if got != "д’Артаньян" {
		t.Errorf("got %q", got)
	}
}

func TestNbspBeforeDash(t *testing.T) {
	got, _ := runPara("он — я")
	want := "он" + nbsp + "— я"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDashEndash(t *testing.T) {
	got, _ := runPara("он – я")
	want := "он" + nbsp + "— я"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// A numeric range (unspaced en dash) must stay an en dash.
	got2, _ := runPara("1990–2000 годы")
	if got2 != "1990–2000 годы" {
		t.Errorf("range changed: %q", got2)
	}
}

func TestNbspAbbr(t *testing.T) {
	// "т. д." core gets a nbsp; the leading "и" gets one from nbsp-prep.
	got, _ := runPara("и т. д.")
	want := "и" + nbsp + "т." + nbsp + "д."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got2, _ := runPara("то есть т. е. вот")
	if !strings.Contains(got2, "т."+nbsp+"е.") {
		t.Errorf("abbr not glued: %q", got2)
	}
	// A sentence boundary must NOT be glued.
	got3, _ := runPara("он. Та дверь")
	if strings.Contains(got3, nbsp) {
		t.Errorf("sentence boundary glued: %q", got3)
	}
}

func TestDialogDashGlue(t *testing.T) {
	for _, in := range []string{"—Привет", "-Привет", "–Привет"} {
		got, _ := runPara(in)
		if got != "— Привет" {
			t.Errorf("in %q: got %q, want %q", in, got, "— Привет")
		}
	}
	// A dash followed by punctuation/digit is not a glued reply.
	for _, in := range []string{"—!", "—2"} {
		got, _ := runPara(in)
		if got != in {
			t.Errorf("in %q changed to %q", in, got)
		}
	}
}

func TestDashRange(t *testing.T) {
	cases := []struct{ in, want string }{
		{"1941-1945 годы", "1941–1945 годы"},
		{"страницы 5-7", "страницы 5–7"},
		{"Т-34", "Т-34"},          // letter-digit compound
		{"5-летний", "5-летний"},  // digit-letter compound
		{"тел 12-34-56", "тел 12-34-56"}, // phone: two hyphens
		{"дата 2020-01-02", "дата 2020-01-02"}, // ISO date: two hyphens
	}
	for _, c := range cases {
		got, _ := runPara(c.in)
		if got != c.want {
			t.Errorf("in %q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNbspUnitsAmbiguousLetter(t *testing.T) {
	// "в" without a trailing dot is the preposition here, not the unit век/вольт:
	// the pier number must not be glued to it.
	got, _ := runPara("на Пирсе 66 в Форте")
	if strings.Contains(got, "66"+nbsp+"в") {
		t.Errorf("number glued to preposition: %q", got)
	}
	// A dotted single-letter abbreviation after a number still gets the nbsp.
	got2, _ := runPara("это был 2024 г. точно")
	if !strings.Contains(got2, "2024"+nbsp+"г.") {
		t.Errorf("dotted abbreviation not glued: %q", got2)
	}
	// Multi-letter units are unambiguous and unaffected.
	got3, _ := runPara("вес 5 кг ровно")
	if !strings.Contains(got3, "5"+nbsp+"кг") {
		t.Errorf("multi-letter unit not glued: %q", got3)
	}
}

func TestRuleToggleDisablesQuotes(t *testing.T) {
	// Engine with every rule except quotes: straight quotes stay straight.
	eng := NewEngineFor(func(id string) bool { return id != "quotes" })
	para := &model.Paragraph{Inlines: []model.Inline{&model.Text{Value: `"привет"`}}}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{Content: []model.Block{para}}}}}}
	eng.Run(book)
	if v := para.Inlines[0].(*model.Text).Value; !strings.Contains(v, `"`) {
		t.Errorf("quotes were converted despite being disabled: %q", v)
	}
}

func TestBFindingsLevels(t *testing.T) {
	_, fs := runPara(`- "в лесу"`)
	levels := map[string]Confidence{}
	for _, f := range fs {
		levels[f.RuleID] = f.Level
	}
	for _, id := range []string{"quotes", "dialog-dash", "nbsp-prep"} {
		if lvl, ok := levels[id]; !ok {
			t.Errorf("expected finding from %s", id)
		} else if lvl != ConfB {
			t.Errorf("%s level = %v, want B", id, lvl)
		}
	}
}
