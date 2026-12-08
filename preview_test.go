package main

import (
	"fmt"
	"strings"
	"testing"

	"litagent/core/model"
)

func previewPara(s string) *model.Paragraph {
	return &model.Paragraph{Inlines: []model.Inline{&model.Text{Value: s}}}
}

func previewTitle(s string) []model.Block {
	return []model.Block{previewPara(s)}
}

func TestBuildPreviewPages_FrontMatter(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{
		Title:    previewTitle("Стивен Фрай"),
		Epigraph: []model.Block{previewPara("Эпиграф текст")},
		Sections: []*model.Section{{
			Title:   previewTitle("Часть первая"),
			Content: []model.Block{previewPara("Текст части")},
		}},
	}}}

	pages, toc := buildPreviewPages(book)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	if !strings.Contains(pages[0].html, "Стивен Фрай") || !strings.Contains(pages[0].html, "Эпиграф текст") {
		t.Errorf("front-matter page missing title/epigraph:\n%s", pages[0].html)
	}
	if strings.Contains(pages[0].html, "Часть первая") {
		t.Errorf("front-matter page should not contain the section's own title:\n%s", pages[0].html)
	}
	if !strings.Contains(pages[1].html, "Часть первая") || !strings.Contains(pages[1].html, "Текст части") {
		t.Errorf("section page missing its own content:\n%s", pages[1].html)
	}
	if len(toc) != 2 {
		t.Fatalf("toc = %d, want 2", len(toc))
	}
	if toc[0].title != "Стивен Фрай" || toc[0].page != 0 || toc[0].level != 0 {
		t.Errorf("toc[0] = %+v", toc[0])
	}
	if toc[1].title != "Часть первая" || toc[1].page != 1 || toc[1].level != 0 {
		t.Errorf("toc[1] = %+v", toc[1])
	}
}

// TestBuildPreviewPages_ContainerThenChildren is the regression test for the
// originally-reported bug: a wrapper section with no own content and several
// nested chapters must NOT dump every chapter onto one page.
func TestBuildPreviewPages_SectionImage(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		ID:    "ch1",
		Title: previewTitle("Глава"),
		Image: &model.Image{Href: "pic.png"},
		Content: []model.Block{
			previewPara("Текст."),
		},
	}}}}}
	pages, _ := buildPreviewPages(book)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if !strings.Contains(pages[0].html, "[изображение]") {
		t.Errorf("section image not previewed: %q", pages[0].html)
	}
}

func TestBuildPreviewPages_ContainerThenChildren(t *testing.T) {
	wrapper := &model.Section{
		Title: previewTitle("Часть первая"),
		Children: []*model.Section{
			{Title: previewTitle("Глава 1"), Content: []model.Block{previewPara("Текст главы один")}},
			{Title: previewTitle("Глава 2"), Content: []model.Block{previewPara("Текст главы два")}},
		},
	}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{wrapper}}}}

	pages, toc := buildPreviewPages(book)
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(pages))
	}

	p0 := pages[0].html
	if !strings.Contains(p0, "Часть первая") {
		t.Errorf("page 0 missing wrapper title:\n%s", p0)
	}
	if strings.Contains(p0, "Глава 1") || strings.Contains(p0, "Текст главы один") ||
		strings.Contains(p0, "Глава 2") || strings.Contains(p0, "Текст главы два") {
		t.Errorf("page 0 should not contain any child chapter content:\n%s", p0)
	}

	p1 := pages[1].html
	if !strings.Contains(p1, "Глава 1") || !strings.Contains(p1, "Текст главы один") {
		t.Errorf("page 1 missing chapter 1 content:\n%s", p1)
	}
	if strings.Contains(p1, "Глава 2") {
		t.Errorf("page 1 should not contain chapter 2:\n%s", p1)
	}

	p2 := pages[2].html
	if !strings.Contains(p2, "Глава 2") || !strings.Contains(p2, "Текст главы два") {
		t.Errorf("page 2 missing chapter 2 content:\n%s", p2)
	}
	if strings.Contains(p2, "Глава 1") {
		t.Errorf("page 2 should not contain chapter 1:\n%s", p2)
	}

	want := []previewTOCEntry{
		{level: 0, title: "Часть первая", page: 0},
		{level: 1, title: "Глава 1", page: 1},
		{level: 1, title: "Глава 2", page: 2},
	}
	if len(toc) != len(want) {
		t.Fatalf("toc = %d entries, want %d", len(toc), len(want))
	}
	for i := range want {
		if toc[i] != want[i] {
			t.Errorf("toc[%d] = %+v, want %+v", i, toc[i], want[i])
		}
	}
}

// TestBuildPreviewPages_LargeSectionIsOnePage: a long chapter is not split into
// sub-pages — opening it shows the whole section.
func TestBuildPreviewPages_LargeSectionIsOnePage(t *testing.T) {
	const n = 1000
	content := make([]model.Block, n)
	for i := range n {
		content[i] = previewPara(fmt.Sprintf("para-%04d", i))
	}
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		Title:   previewTitle("Большая глава"),
		Content: content,
	}}}}}

	pages, toc := buildPreviewPages(book)
	if len(pages) != 1 || len(toc) != 1 {
		t.Fatalf("pages = %d, toc = %d, want 1/1", len(pages), len(toc))
	}
	if !strings.Contains(pages[0].html, "para-0000") {
		t.Error("first paragraph missing")
	}
	if !strings.Contains(pages[0].html, "para-0999") {
		t.Error("last paragraph missing")
	}
}

func TestBuildPreviewPages_UntitledSection(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{{
		Content: []model.Block{previewPara("без заголовка")},
	}}}}}

	_, toc := buildPreviewPages(book)
	if len(toc) != 1 || toc[0].title != "Без названия" {
		t.Fatalf("toc = %+v, want one 'Без названия' entry", toc)
	}
}

func TestPreviewInfoIncludesTOC(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{
		{Title: previewTitle("Глава 1"), Content: []model.Block{previewPara("раз")}},
		{Title: previewTitle("Глава 2"), Content: []model.Block{previewPara("два")}},
	}}}}

	a := NewApp()
	a.book = book
	a.previewPages, a.previewTOC = buildPreviewPages(book)

	info, err := a.PreviewInfo()
	if err != nil {
		t.Fatalf("PreviewInfo: %v", err)
	}
	if info.PageCount != 2 {
		t.Errorf("pageCount = %d, want 2", info.PageCount)
	}
	if len(info.TOC) != 2 {
		t.Fatalf("toc = %d, want 2", len(info.TOC))
	}
	if info.TOC[1].Title != "Глава 2" || info.TOC[1].Page != 1 || info.TOC[1].Level != 0 {
		t.Errorf("toc[1] = %+v", info.TOC[1])
	}
	if info.Page.Title != "Глава 1" {
		t.Errorf("page title = %q, want Глава 1", info.Page.Title)
	}
}

func TestPreviewInfoAndPage_NoBookOpen(t *testing.T) {
	a := NewApp()
	if _, err := a.PreviewInfo(); err == nil {
		t.Error("expected error from PreviewInfo with no book open")
	}
	if _, err := a.PreviewPage(0); err == nil {
		t.Error("expected error from PreviewPage with no book open")
	}
}

func TestPreviewPage_OutOfRange(t *testing.T) {
	book := &model.Book{Bodies: []*model.Body{{Sections: []*model.Section{
		{Content: []model.Block{previewPara("раз")}},
	}}}}
	a := NewApp()
	a.book = book
	a.previewPages, a.previewTOC = buildPreviewPages(book)

	if _, err := a.PreviewPage(5); err == nil {
		t.Error("expected error for out-of-range page index")
	}
	if _, err := a.PreviewPage(-1); err == nil {
		t.Error("expected error for negative page index")
	}
}
