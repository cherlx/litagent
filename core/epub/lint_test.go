package epub

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func text(s string) []model.Inline { return []model.Inline{&model.Text{Value: s}} }

func issuesContain(issues []Issue, substr string) bool {
	for _, i := range issues {
		if strings.Contains(i.Message, substr) {
			return true
		}
	}
	return false
}

func TestLintEmptyBook(t *testing.T) {
	issues := Lint(&model.Book{})
	if len(issues) == 0 || issues[0].Severity != "error" {
		t.Fatalf("empty book not reported as an error: %v", issues)
	}
}

func TestLintUntitledAndEmptyChapters(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{
		{ID: "a", Content: []model.Block{&model.Paragraph{Inlines: text("текст")}}},
		{ID: "b", Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}}},
	}}}}
	issues := Lint(book)
	if !issuesContain(issues, "без названия") {
		t.Errorf("untitled chapter not reported: %v", issues)
	}
	if !issuesContain(issues, "Пустых глав") {
		t.Errorf("empty chapter not reported: %v", issues)
	}
}

func TestLintNotesAndLinks(t *testing.T) {
	noteref := &model.Link{Href: "#n1", Note: true, Children: text("1")}
	book := &model.Book{
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "ch1",
			Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{
				noteref,
				&model.Link{Href: "#missing", Children: text("битая")},
			}}},
		}}}},
		Notes: &model.Body{Sections: []*model.Section{
			{ID: "n1", Content: []model.Block{&model.Paragraph{Inlines: text("сноска")}}},
			{ID: "n2", Content: []model.Block{&model.Paragraph{Inlines: text("лишняя")}}},
		}},
	}
	issues := Lint(book)
	if !issuesContain(issues, "ссылок в никуда") {
		t.Errorf("dangling internal link not reported: %v", issues)
	}
	if !issuesContain(issues, "без ссылок в тексте") {
		t.Errorf("orphan footnote not reported: %v", issues)
	}
}

func TestLintBrokenNoteref(t *testing.T) {
	book := &model.Book{
		Bodies: []*model.Body{{Sections: []*model.Section{{
			Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{
				&model.Link{Href: "#nope", Note: true, Children: text("1")},
			}}},
		}}}},
	}
	if issues := Lint(book); !issuesContain(issues, "Сносок без цели") {
		t.Errorf("broken noteref not reported: %v", issues)
	}
}

func TestLintImages(t *testing.T) {
	book := &model.Book{
		Binaries: []model.Binary{
			{ID: "used.png", ContentType: "image/png"},
			{ID: "unused.png", ContentType: "image/png"},
			{ID: "cover.jpg", ContentType: "image/jpeg"},
		},
		Meta: model.Metadata{CoverHref: "cover.jpg"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
			Content: []model.Block{
				&model.Paragraph{Inlines: []model.Inline{&model.InlineImage{Href: "used.png"}}},
				&model.Paragraph{Inlines: []model.Inline{&model.InlineImage{Href: "ghost.png"}}},
			},
		}}}},
	}
	issues := Lint(book)
	if !issuesContain(issues, "Изображений без файла") {
		t.Errorf("missing image not reported: %v", issues)
	}
	if !issuesContain(issues, "Неиспользуемых изображений") {
		t.Errorf("unused image not reported: %v", issues)
	}
}

func TestLintDuplicateIDsAndISBN(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{ISBN: "978-5-00000"},
		Bodies: []*model.Body{{Sections: []*model.Section{
			{ID: "dup", Title: []model.Block{&model.Paragraph{Inlines: text("А")}},
				Content: []model.Block{&model.Paragraph{Inlines: text("текст")}}},
			{ID: "dup", Title: []model.Block{&model.Paragraph{Inlines: text("Б")}},
				Content: []model.Block{&model.Paragraph{Inlines: text("текст")}}},
		}}},
	}
	issues := Lint(book)
	if !issuesContain(issues, "Повторяющихся id") {
		t.Errorf("duplicate id not reported: %v", issues)
	}
	if !issuesContain(issues, "ISBN") {
		t.Errorf("bad ISBN not reported: %v", issues)
	}
}

func TestLintSectionImages(t *testing.T) {
	book := &model.Book{
		Binaries: []model.Binary{{ID: "sec.png", ContentType: "image/png"}},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "ch1",
			Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
			Image: &model.Image{Href: "sec.png"},
		}}}},
	}
	issues := Lint(book)
	if issuesContain(issues, "Неиспользуемых изображений") {
		t.Errorf("section image reported as unused: %v", issues)
	}
	if issuesContain(issues, "Изображений без файла") {
		t.Errorf("section image with a binary reported missing: %v", issues)
	}
}

func TestLintSectionImageMissingBinary(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		ID:    "ch1",
		Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
		Image: &model.Image{Href: "ghost.png"},
	}}}}}
	if issues := Lint(book); !issuesContain(issues, "Изображений без файла") {
		t.Errorf("section image without a binary not reported: %v", issues)
	}
}

func TestLintSectionEpigraphAndAnnotation(t *testing.T) {
	book := &model.Book{
		Binaries: []model.Binary{{ID: "ann.png", ContentType: "image/png"}},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "ch1",
			Title: []model.Block{&model.Paragraph{Inlines: text("Глава")}},
			Epigraphs: [][]model.Block{{
				&model.Paragraph{Inlines: []model.Inline{
					&model.Link{Href: "#nowhere", Children: text("битая")},
				}},
			}},
			Annotation: []model.Block{
				&model.Paragraph{Inlines: []model.Inline{&model.InlineImage{Href: "ann.png"}}},
			},
			Content: []model.Block{&model.Paragraph{Inlines: text("Текст.")}},
		}}}},
	}
	issues := Lint(book)
	if !issuesContain(issues, "ссылок в никуда") {
		t.Errorf("dangling link inside a section epigraph not reported: %v", issues)
	}
	if issuesContain(issues, "Неиспользуемых изображений") {
		t.Errorf("annotation image reported as unused: %v", issues)
	}
}

func TestLintCleanBook(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		ID:      "ch1",
		Title:   []model.Block{&model.Paragraph{Inlines: text("Глава")}},
		Content: []model.Block{&model.Paragraph{Inlines: text("Текст.")}},
	}}}}}
	if issues := Lint(book); len(issues) != 0 {
		t.Errorf("clean book flagged: %v", issues)
	}
}
