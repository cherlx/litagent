package main

import (
	"bytes"
	"strings"
	"testing"

	"litagent/core/epub"
	"litagent/core/model"
	"litagent/core/rules"
)

const sampleFB2 = "core/fb2/testdata/sample.fb2"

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
	if err := selfCheck(book, buf.Bytes()); err != nil {
		t.Errorf("self-check failed on a valid export: %v", err)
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
	if err := selfCheck(book, buf.Bytes()); err == nil {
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
