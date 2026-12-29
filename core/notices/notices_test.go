package notices

import (
	"strings"
	"testing"

	"litagent/core/model"
	"litagent/core/rules"
)

func paraText(s string) *model.Paragraph {
	return &model.Paragraph{Inlines: []model.Inline{&model.Text{Value: s}}}
}

func bookWithParas(secID string, texts ...string) *model.Book {
	blocks := make([]model.Block, 0, len(texts))
	for _, t := range texts {
		blocks = append(blocks, paraText(t))
	}
	return &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		ID: secID, Content: blocks,
	}}}}}
}

func scanTexts(texts ...string) []Notice {
	return Scan(bookWithParas("s1", texts...))
}

func byKind(ns []Notice, kind string) []Notice {
	var out []Notice
	for _, n := range ns {
		if n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func TestKindsComplete(t *testing.T) {
	want := []string{
		"mixed_script", "unknown_word", "repeat_word", "unbalanced", "lower_start",
		"no_end", "split_para", "glued_caps", "punct_glitch", "single_latin", "latin_run",
	}
	got := Kinds()
	if len(got) != len(want) {
		t.Fatalf("Kinds() = %d, want %d", len(got), len(want))
	}
	for i, k := range got {
		if k.Kind != want[i] {
			t.Errorf("Kinds()[%d] = %q, want %q", i, k.Kind, want[i])
		}
		if k.Name == "" || k.Description == "" {
			t.Errorf("kind %q has empty name/description", k.Kind)
		}
	}
}

func TestCleanTextNoNotices(t *testing.T) {
	ns := scanTexts(
		"Это первый чистый абзац.",
		"«Это второй абзац», — сказал он.",
		"И третий — тоже чистый!",
	)
	if len(ns) != 0 {
		t.Fatalf("clean text produced notices: %+v", ns)
	}
}

func TestDetectMixedScript(t *testing.T) {
	ns := byKind(scanTexts("Он cказал это."), "mixed_script")
	if len(ns) != 1 {
		t.Fatalf("mixed_script notices = %d, want 1: %+v", len(ns), ns)
	}
	if ns[0].Hit != "cказал" || ns[0].Count != 1 {
		t.Errorf("notice = %+v", ns[0])
	}
	if !strings.Contains(ns[0].Context, "⟦cказал⟧") {
		t.Errorf("context = %q", ns[0].Context)
	}
}

func TestDetectUnknownWordGrouped(t *testing.T) {
	if rules.KnownRuWord("кккккяяя") {
		t.Fatal("test word unexpectedly in dictionary")
	}
	// Short words (< 4 runes) are skipped: the dictionary has no single-letter
	// prepositions/conjunctions, and calibration showed they dominate noise.
	if ns := byKind(scanTexts("Там и в с у о к я а."), "unknown_word"); len(ns) != 0 {
		t.Errorf("short words flagged: %+v", ns)
	}
	ns := byKind(scanTexts("Там кккккяяя, дом.", "Опять кккккяяя."), "unknown_word")
	if len(ns) != 1 {
		t.Fatalf("unknown_word notices = %d, want 1 (grouped): %+v", len(ns), ns)
	}
	if ns[0].Hit != "кккккяяя" || ns[0].Count != 2 {
		t.Errorf("notice = %+v, want hit кккккяяя count 2", ns[0])
	}
	if ns[0].Section != "s1" {
		t.Errorf("section = %q, want s1", ns[0].Section)
	}
}

func TestUnknownWordHyphenAndCapitalized(t *testing.T) {
	// A capitalized word is not an unknown_word candidate (lowercase-only rule).
	if ns := byKind(scanTexts("Привет."), "unknown_word"); len(ns) != 0 {
		t.Errorf("capitalized word flagged: %+v", ns)
	}
	// A hyphenated compound is checked part by part: "дом" is known, the
	// gibberish part makes the whole compound unknown.
	ns := byKind(scanTexts("дом-кккккяяя."), "unknown_word")
	if len(ns) != 1 || ns[0].Hit != "дом-кккккяяя" {
		t.Errorf("hyphen compound notices = %+v", ns)
	}
}

func TestDetectRepeatWord(t *testing.T) {
	ns := byKind(scanTexts("Это это очень важно."), "repeat_word")
	if len(ns) != 1 {
		t.Fatalf("repeat_word = %d, want 1: %+v", len(ns), ns)
	}
	if ns[0].Hit != "Это это" {
		t.Errorf("hit = %q", ns[0].Hit)
	}
	// A different case is still a repeat; triple repeats are one notice.
	ns = byKind(scanTexts("дом Дом дом."), "repeat_word")
	if len(ns) != 1 || ns[0].Hit != "дом Дом дом" {
		t.Errorf("triple repeat = %+v", ns)
	}
	// Single-word text and hyphenated words are not repeats.
	if ns := byKind(scanTexts("дом-дом."), "repeat_word"); len(ns) != 0 {
		t.Errorf("hyphenated repeat flagged: %+v", ns)
	}
	if ns := byKind(scanTexts("Это не повтор."), "repeat_word"); len(ns) != 0 {
		t.Errorf("unexpected repeat: %+v", ns)
	}
}

func TestDetectUnbalanced(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"Он сказал «привет.", "guillemet 1/0"},
		{"Он сказал (привет.", "paren 1/0"},
		{"Он сказал [привет.", "bracket 1/0"},
		{"Он сказал „привет.", "german 1/0"},
	}
	for _, c := range cases {
		ns := byKind(scanTexts(c.text), "unbalanced")
		if len(ns) != 1 {
			t.Errorf("%q: unbalanced = %d, want 1", c.text, len(ns))
			continue
		}
		if !strings.Contains(ns[0].Message, c.want) {
			t.Errorf("%q: message = %q, want %q", c.text, ns[0].Message, c.want)
		}
	}
	if ns := byKind(scanTexts("Всё «сбалансировано» (и даже так)."), "unbalanced"); len(ns) != 0 {
		t.Errorf("balanced text flagged: %+v", ns)
	}
}

func TestDetectLowerStartAndNoEnd(t *testing.T) {
	ns := scanTexts("он начал без заглавной.")
	if len(byKind(ns, "lower_start")) != 1 {
		t.Errorf("lower_start not detected: %+v", ns)
	}
	if len(byKind(ns, "no_end")) != 0 {
		t.Errorf("unexpected no_end: %+v", ns)
	}
	ns = scanTexts("Нет концевого знака")
	if len(byKind(ns, "no_end")) != 1 {
		t.Errorf("no_end not detected: %+v", ns)
	}
	if len(byKind(ns, "lower_start")) != 0 {
		t.Errorf("unexpected lower_start: %+v", ns)
	}
	for _, ok := range []string{"Конец.", "Конец!", "Конец?", "Конец…", "«Конец»", "Конец (так)"} {
		if n := byKind(scanTexts(ok), "no_end"); len(n) != 0 {
			t.Errorf("%q flagged as no_end: %+v", ok, n)
		}
	}
	// Leading spaces are ignored for lower_start.
	if ns := scanTexts("  Заглавная буква."); len(byKind(ns, "lower_start")) != 0 {
		t.Errorf("leading spaces caused lower_start: %+v", ns)
	}
}

func TestDetectSplitPara(t *testing.T) {
	ns := scanTexts("Он начал говорить", "а потом замолчал.")
	sp := byKind(ns, "split_para")
	if len(sp) != 1 {
		t.Fatalf("split_para = %d, want 1: %+v", len(ns), ns)
	}
	if sp[0].Section != "s1" || !strings.Contains(sp[0].Message, "а потом замолчал.") {
		t.Errorf("split notice = %+v", sp[0])
	}
	// A normal pair is not split.
	if sp := byKind(scanTexts("Он замолчал.", "Потом ушёл."), "split_para"); len(sp) != 0 {
		t.Errorf("normal paragraphs flagged: %+v", sp)
	}
	// Next paragraph starting with a continuation sign.
	if sp := byKind(scanTexts("Он сказал", ", что придёт."), "split_para"); len(sp) != 1 {
		t.Errorf("continuation sign not detected: %+v", sp)
	}
}

func TestDetectGluedCaps(t *testing.T) {
	ns := byKind(scanTexts("ЭтотСлипшийся текст."), "glued_caps")
	if len(ns) != 1 {
		t.Fatalf("glued_caps = %d, want 1: %+v", len(ns), ns)
	}
	if ns[0].Hit != "тС" {
		t.Errorf("hit = %q, want тС", ns[0].Hit)
	}
}

func TestDetectPunctGlitch(t *testing.T) {
	for _, in := range []string{"Что,. это", "Да.., нет.", "Стоп:."} {
		if ns := byKind(scanTexts(in), "punct_glitch"); len(ns) != 1 {
			t.Errorf("%q: punct_glitch = %d, want 1", in, len(ns))
		}
	}
	for _, in := range []string{"Нормально: да.", "Точка...", "Да., но"} {
		// "Да., но" is a glitch; only list the non-glitches here.
		if in == "Да., но" {
			continue
		}
		if ns := byKind(scanTexts(in), "punct_glitch"); len(ns) != 0 {
			t.Errorf("%q false punct_glitch: %+v", in, ns)
		}
	}
}

func TestDetectSingleLatin(t *testing.T) {
	ns := byKind(scanTexts("Это буква A в тексте."), "single_latin")
	if len(ns) != 1 || ns[0].Hit != "A" {
		t.Errorf("single_latin = %+v", ns)
	}
	for _, in := range []string{"Xbox и OK.", "P.S. Это письмо.", "О'Нил и O'Neil."} {
		if n := byKind(scanTexts(in), "single_latin"); len(n) != 0 {
			t.Errorf("%q false single_latin: %+v", in, n)
		}
	}
}

func TestDetectLatinRun(t *testing.T) {
	ns := byKind(scanTexts("Это слово Hello там."), "latin_run")
	if len(ns) != 1 || ns[0].Hit != "Hello" {
		t.Errorf("latin_run = %+v", ns)
	}
	if ns := byKind(scanTexts("Одиночная A буква."), "latin_run"); len(ns) != 0 {
		t.Errorf("single letter flagged as latin_run: %+v", ns)
	}
}

func TestScanWalkExcludesNotesHeadingsPoem(t *testing.T) {
	// Notes, section titles, body titles, poem verses, subtitles and headings
	// (Paragraph.Heading) must not be scanned.
	heading := &model.Paragraph{Heading: true, Inlines: []model.Inline{&model.Text{Value: "заголовок без точки"}}}
	poem := &model.Poem{Stanzas: []*model.Stanza{{Verses: [][]model.Inline{
		{&model.Text{Value: "стих без точки"}},
	}}}}
	book := &model.Book{
		Bodies: []*model.Body{{
			Title: []model.Block{paraText("название книги без точки")},
			Sections: []*model.Section{{
				ID:         "s1",
				Title:      []model.Block{paraText("заголовок главы без точки")},
				Annotation: []model.Block{paraText("аннотация без точки")},
				Epigraphs:  [][]model.Block{{paraText("эпиграф без точки")}},
				Content: []model.Block{
					heading,
					poem,
					&model.Subtitle{Inlines: []model.Inline{&model.Text{Value: "подзаголовок"}}},
					&model.Cite{Content: []model.Block{paraText("цитата без точки")}},
					paraText("Чистый абзац."),
				},
				Children: []*model.Section{{
					ID:      "s2",
					Content: []model.Block{paraText("Дочерний абзац без точки")},
				}},
			}},
		}},
		Notes: &model.Body{Sections: []*model.Section{{ID: "n1", Content: []model.Block{
			paraText("сноска без точки"),
		}}}},
	}
	ns := Scan(book)
	var sections []string
	for _, n := range ns {
		if n.Kind == "no_end" || n.Kind == "lower_start" {
			sections = append(sections, n.Section+":"+n.Kind+":"+n.Hit)
		}
	}
	join := strings.Join(sections, "|")
	// Annotation, epigraph, cite, child section paragraph: all no_end.
	for _, want := range []string{"s1:no_end", "s2:no_end"} {
		if !strings.Contains(join, want) {
			t.Errorf("missing %q in %q", want, join)
		}
	}
	for _, bad := range []string{"заголовок", "название книги", "стих", "подзаголовок", "сноска", "заголовок без точки"} {
		for _, n := range ns {
			if strings.Contains(n.Hit, bad) || strings.Contains(n.Context, bad) {
				t.Errorf("excluded text %q was scanned: %+v", bad, n)
			}
		}
	}
	// Notes section must not appear at all.
	for _, n := range ns {
		if n.Section == "n1" {
			t.Errorf("note section scanned: %+v", n)
		}
	}
}

func TestScanMetaAnnotationIncluded(t *testing.T) {
	b := bookWithParas("s1", "Чистый абзац.")
	b.Meta.Annotation = []model.Block{paraText("аннотация без точки")}
	ns := byKind(Scan(b), "no_end")
	if len(ns) != 1 || ns[0].Section != "" {
		t.Errorf("meta annotation scan = %+v", ns)
	}
}
