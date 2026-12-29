package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litagent/core/epub"
	"litagent/core/model"
	"litagent/core/rules"
)

const sampleFB2 = "core/fb2/testdata/sample.fb2"

// TestRunDropsMissingImagesAndKeepsWarning checks the ordering guarantee: the
// missing-images rule cleans the model, yet the lint warning (computed before
// the rules) still tells the user the source file was incomplete.
func TestRunDropsMissingImagesAndKeepsWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "img.fb2")
	const src = `<?xml version="1.0" encoding="utf-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description><title-info><book-title>Картинки</book-title><lang>ru</lang></title-info></description>
<body><section><title><p>Глава</p></title><p>Текст.</p><image l:href="#pic"/></section></body>
</FictionBook>`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	a.path = path
	res, err := a.run(rules.AllRuleIDs())
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !strings.Contains(strings.Join(res.Warnings, "\n"), "Изображений без файла") {
		t.Errorf("missing-images warning lost after pruning: %v", res.Warnings)
	}
	var stat *RuleStat
	for i := range res.Rules {
		if res.Rules[i].ID == "missing-images" {
			stat = &res.Rules[i]
		}
	}
	if stat == nil {
		t.Fatal("missing-images rule not reported")
	}
	if stat.Count != 1 || stat.Level != "A" || !stat.Enabled {
		t.Errorf("rule stat = %+v, want count 1, level A, enabled", *stat)
	}

	a.mu.Lock()
	pages := a.previewPages
	a.mu.Unlock()
	for _, p := range pages {
		if strings.Contains(p.html, "[изображение]") {
			t.Errorf("preview still shows a placeholder: %s", p.html)
		}
	}
}

func TestAppRunLoadsAndAnalyses(t *testing.T) {
	a := NewApp()
	a.path = sampleFB2

	res, err := a.run(rules.AllRuleIDs())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Meta.Title != "Пример книги" {
		t.Errorf("title = %q", res.Meta.Title)
	}
	if res.Meta.Author != "Лев Толстой" {
		t.Errorf("author = %q", res.Meta.Author)
	}
	if res.Meta.Sections != 2 {
		t.Errorf("sections = %d, want 2", res.Meta.Sections)
	}
	if !res.Meta.HasCover {
		t.Error("expected cover")
	}
	if len(res.Rules) != len(rules.AllRuleIDs()) {
		t.Errorf("rules = %d, want %d", len(res.Rules), len(rules.AllRuleIDs()))
	}
	for _, r := range res.Rules {
		if !r.Enabled {
			t.Errorf("rule %s should be enabled when all ids passed", r.ID)
		}
	}
	// The corrected book must be retained for export.
	if a.book == nil {
		t.Error("book not retained after run")
	}
}

func TestAppRunRespectsDisabledRules(t *testing.T) {
	a := NewApp()
	a.path = sampleFB2

	// Enable nothing: every rule disabled, zero corrections.
	res, err := a.run(nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Total != 0 {
		t.Errorf("total with no rules = %d, want 0", res.Total)
	}
	for _, r := range res.Rules {
		if r.Enabled {
			t.Errorf("rule %s should be disabled", r.ID)
		}
	}
}

func TestPreviewHTML(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		Title:   []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Глава первая"}}}},
		Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Это первый абзац."}}}},
	}}}}}

	a := NewApp()
	a.book = book
	a.previewPages, a.previewTOC = buildPreviewPages(book)

	info, err := a.PreviewInfo()
	if err != nil {
		t.Fatalf("PreviewInfo: %v", err)
	}
	htm := info.Page.HTML
	if !strings.Contains(htm, "Глава первая") {
		t.Errorf("preview missing chapter heading:\n%s", htm)
	}
	if !strings.Contains(htm, "<p>") || !strings.Contains(htm, "первый") {
		t.Errorf("preview missing paragraph text:\n%s", htm)
	}
}

func TestRunWithDefaultsUsesDetectedLanguageProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "en.fb2")
	const src = `<?xml version="1.0" encoding="utf-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description><title-info><book-title>English Book</book-title></title-info></description>
<body><section><title><p>Chapter</p></title><p>It is true that Mr. Smith said, "Hello" and "wait" - then left with the others, and it was for the best...</p></section></body>
</FictionBook>`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.path = path
	res, err := a.runWithDefaults()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Profile != rules.LangEN {
		t.Fatalf("profile = %q, want en", res.Profile)
	}
	if res.Meta.Lang != rules.LangEN {
		t.Errorf("detected meta lang = %q, want en", res.Meta.Lang)
	}
	enabled := map[string]bool{}
	for _, r := range res.Rules {
		enabled[r.ID] = r.Enabled
	}
	if !enabled["quotes-en"] || !enabled["nbsp-honorific-en"] {
		t.Errorf("English rules not enabled: %+v", res.Rules)
	}
	if enabled["quotes"] || enabled["nbsp-prep"] || enabled["dehyph"] {
		t.Errorf("Russian rules leaked into English profile: %+v", res.Rules)
	}
	if res.Total == 0 {
		t.Error("expected English corrections")
	}
	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	p := book.Bodies[0].Sections[0].Content[0].(*model.Paragraph)
	got := p.Inlines[0].(*model.Text).Value
	for _, want := range []string{`“Hello”`, `“wait”`, "Mr.\u00a0Smith", "wait” — then left with the others, and it was for the best…"} {
		if !strings.Contains(got, want) {
			t.Errorf("corrected text %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "«") {
		t.Errorf("English text got Russian quotes: %q", got)
	}
}

func TestRunRecoversTitlesAndDropsPlainTOC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "headings.fb2")
	const src = `<?xml version="1.0" encoding="utf-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0">
<description><title-info><book-title>Headings</book-title><lang>en</lang></title-info></description>
<body>
<section><p>Table of Contents</p><p>Chapter 1</p><p>Chapter 2</p><p>Chapter 3</p></section>
<section><p>1</p><p>It was a long and ordinary Tuesday in the office.</p></section>
<section><p>2</p><p>Second chapter body.</p></section>
<section><p>Chapter 3</p><p>Another chapter body.</p></section>
</body></FictionBook>`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	a.path = path
	res, err := a.run(nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	a.mu.Lock()
	secs := a.book.Bodies[0].Sections
	a.mu.Unlock()
	if len(secs) != 3 {
		t.Fatalf("sections = %d, want 3 (plain TOC dropped)", len(secs))
	}
	got := []string{}
	for _, s := range secs {
		txt := ""
		for _, b := range s.Title {
			if p, ok := b.(*model.Paragraph); ok {
				txt += model.InlinesText(p.Inlines)
			}
		}
		got = append(got, txt)
	}
	if got[0] != "1" || got[1] != "2" || got[2] != "Chapter 3" {
		t.Errorf("titles = %v, want [1 2 Chapter 3]", got)
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "Глав без названия") {
			t.Errorf("unexpected untitled warning after recovery: %s", w)
		}
	}
}

func TestSelfCheckPassesOnBuiltBook(t *testing.T) {
	a := NewApp()
	a.path = sampleFB2
	if _, err := a.run(rules.AllRuleIDs()); err != nil {
		t.Fatalf("run: %v", err)
	}

	a.mu.Lock()
	book := a.book
	a.mu.Unlock()

	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := selfCheck(book, buf.Bytes()); err != nil {
		t.Errorf("self-check failed on a valid export: %v", err)
	}
}

func TestSelfCheckIgnoresEmptyParagraphsDroppedByBuilder(t *testing.T) {
	// An FB2 book often has stray empty <p> elements. The builder deliberately
	// drops unanchored empty paragraphs (DESIGN §3.9); the self-check must not
	// count them as lost content. Anchored empty paragraphs and real text still
	// count and have to survive the round-trip.
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		Title: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Глава"}}}},
		Content: []model.Block{
			&model.Paragraph{},
			&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: " \u00a0 "}}},
			&model.Paragraph{Heading: true},
			&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Настоящий абзац."}}},
			&model.Paragraph{ID: "keep", Inlines: []model.Inline{&model.Text{Value: " "}}},
		},
	}}}}}
	if got, _ := countBook(book); got != 3 {
		t.Fatalf("countBook = %d, want 3 (title + real paragraph + anchored empty)", got)
	}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := selfCheck(book, buf.Bytes()); err != nil {
		t.Errorf("self-check rejected a valid export with empty paragraphs: %v", err)
	}
}

func TestSelfCheckPassesOnUntitledSection(t *testing.T) {
	// An FB2 section without a title gets the synthetic "Без названия" label
	// in the EPUB TOC. Parsing the built EPUB back must not turn that label into
	// a real title paragraph, or the self-check fails with one extra paragraph.
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		Content: []model.Block{
			&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}},
		},
	}}}}}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := selfCheck(book, buf.Bytes()); err != nil {
		t.Errorf("self-check rejected an untitled section: %v", err)
	}
}

func TestSelfCheckDetectsLostStructure(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{
		{Title: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Глава"}}}},
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}}}},
	}}}}
	var buf bytes.Buffer
	if err := epub.Build(book, epub.Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	// A book with an extra section must not match the built bytes.
	book.Bodies[0].Sections = append(book.Bodies[0].Sections, &model.Section{
		Title:   []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Вторая"}}}},
		Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}}},
	})
	if _, err := selfCheck(book, buf.Bytes()); err == nil {
		t.Error("self-check accepted an export that lost a section")
	}
}

func TestAppRunMissingFile(t *testing.T) {
	a := NewApp()
	a.path = "does-not-exist.fb2"
	if _, err := a.run(rules.AllRuleIDs()); err == nil {
		t.Error("expected error for missing file")
	}
}
