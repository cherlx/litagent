package epub

import (
	"strings"
	"testing"

	"litagent/core/model"
)

func txt(s string) *model.Text { return &model.Text{Value: s} }

func para(inlines ...model.Inline) *model.Paragraph {
	return &model.Paragraph{Inlines: inlines}
}

func noteLink(href, label string) *model.Link {
	return &model.Link{Href: href, Note: true, Children: []model.Inline{txt(label)}}
}

func noteSec(id, title, body string) *model.Section {
	return &model.Section{
		ID:      id,
		Title:   []model.Block{para(txt(title))},
		Content: []model.Block{para(txt(body))},
	}
}

// TestDropPagebreakMarkers verifies that reading-system page markers from the
// source EPUB are dropped on import and never reach the rebuilt book.
func TestDropPagebreakMarkers(t *testing.T) {
	files := map[string]string{
		"OEBPS/content.opf": `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:title>Pages</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="chap1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`,
		"OEBPS/nav.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>Contents</title></head>
<body>
<nav epub:type="toc"><ol><li><a href="text/ch1.xhtml">Chapter One</a></li></ol></nav>
<nav epub:type="page-list"><ol><li><a href="text/ch1.xhtml#pg1">1</a></li></ol></nav>
</body>
</html>`,
		"OEBPS/text/ch1.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>Chapter One</title></head>
<body>
<div epub:type="pagebreak" role="doc-pagebreak" id="pg0">PGMARK0</div>
<section id="ch1"><h1>Chapter One</h1>
<p>Before <span epub:type="pagebreak" role="doc-pagebreak" id="pg1" aria-label="1">PGMARK1</span> after.</p>
<p>Second <a epub:type="pagebreak" role="doc-pagebreak" id="pg2"></a>paragraph<span class="pagebreak">PGMARK2</span>.</p>
<aside epub:type="pagebreak" role="doc-pagebreak" id="pg3">PGMARK3</aside>
<div class="page-break" role="doc-pagebreak">PGMARK4</div>
<p>Final paragraph.</p>
</section>
</body>
</html>`,
	}

	book := parseTestEPUB(t, files)
	if len(book.Bodies) == 0 || len(book.Bodies[0].Sections) == 0 {
		t.Fatal("chapter section not parsed")
	}
	sec := book.Bodies[0].Sections[0]
	text := plainBlocks(sec.Title) + " " + plainBlocks(sec.Content)
	for _, want := range []string{"Chapter One", "Before", "after.", "Second", "paragraph", "Final paragraph."} {
		if !strings.Contains(text, want) {
			t.Errorf("chapter text lost %q: %q", want, text)
		}
	}
	if strings.Contains(text, "PGMARK") {
		t.Errorf("pagebreak marker leaked into model text: %q", text)
	}

	out := readEPUB(t, book)
	for name, content := range out {
		lower := strings.ToLower(content)
		for _, bad := range []string{"page-list", "pagebreak", "doc-pagebreak", "pgmark", `class="page-break"`} {
			if strings.Contains(lower, bad) {
				t.Errorf("%s contains page marker artefact %q:\n%s", name, bad, content)
			}
		}
	}
}

// TestFootnotesEmbeddedInCitingChapters checks that each cited footnote is
// embedded in the chapter that cites it (for Kindle popups), shared notes are
// embedded in every citing chapter, and orphan notes stay in notes.xhtml.
func TestFootnotesEmbeddedInCitingChapters(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{Title: "Notes", Lang: "ru"},
		Bodies: []*model.Body{{Sections: []*model.Section{
			{ID: "ch1", Title: []model.Block{para(txt("Глава 1"))}, Content: []model.Block{
				para(txt("Текст"), noteLink("#n1", "1"), txt(" и "), noteLink("#shared", "2"), txt(".")),
			}},
			{ID: "ch2", Title: []model.Block{para(txt("Глава 2"))}, Content: []model.Block{
				para(txt("Ещё"), noteLink("#n2", "3"), txt(" и "), noteLink("#shared", "4"), txt(".")),
			}},
		}}},
		Notes: &model.Body{Sections: []*model.Section{
			noteSec("n1", "1", "Сноска 1."),
			noteSec("n2", "2", "Сноска 2."),
			noteSec("shared", "3", "Общая сноска."),
			noteSec("orphan", "4", "Никем не вызванная."),
		}},
	}

	files := readEPUB(t, book)
	c1 := files["OEBPS/text/chap_0001.xhtml"]
	c2 := files["OEBPS/text/chap_0002.xhtml"]
	notes := files["OEBPS/text/notes.xhtml"]

	for _, want := range []string{
		`<sup><a href="#n1" epub:type="noteref" id="noteref-1">1</a></sup>`,
		`<aside epub:type="footnote" id="n1" class="note">`, "Сноска 1.",
		`href="#shared"`, `<aside epub:type="footnote" id="shared" class="note">`, "Общая сноска.",
		`class="backlink" epub:type="noteref" href="#noteref-1">1.</a> Сноска 1.`,
		`class="backlink" epub:type="noteref" href="#noteref-2">`,
	} {
		if !strings.Contains(c1, want) {
			t.Errorf("chapter 1 missing %q:\n%s", want, c1)
		}
	}
	if strings.Contains(c1, `id="n2"`) || strings.Contains(c1, "Сноска 2.") || strings.Contains(c1, "notes.xhtml") {
		t.Errorf("chapter 1 contains foreign note or external notes link:\n%s", c1)
	}

	for _, want := range []string{
		`<sup><a href="#n2" epub:type="noteref" id="noteref-3">3</a></sup>`,
		`<aside epub:type="footnote" id="n2" class="note">`, "Сноска 2.",
		`href="#shared"`, `<aside epub:type="footnote" id="shared" class="note">`,
		`class="backlink" epub:type="noteref" href="#noteref-3">2.</a> Сноска 2.`,
		`class="backlink" epub:type="noteref" href="#noteref-4">`,
	} {
		if !strings.Contains(c2, want) {
			t.Errorf("chapter 2 missing %q:\n%s", want, c2)
		}
	}
	if strings.Contains(c2, `id="n1"`) || strings.Contains(c2, "Сноска 1.") || strings.Contains(c2, "notes.xhtml") {
		t.Errorf("chapter 2 contains foreign note or external notes link:\n%s", c2)
	}

	if !strings.Contains(notes, `<aside epub:type="footnote" id="orphan" class="note">`) || !strings.Contains(notes, "Никем не вызванная.") {
		t.Errorf("orphan note lost from notes.xhtml:\n%s", notes)
	}
	for _, leaked := range []string{`id="n1"`, `id="n2"`, `id="shared"`, "Сноска 1.", "Сноска 2.", "Общая сноска."} {
		if strings.Contains(notes, leaked) {
			t.Errorf("referenced note leaked into notes.xhtml (%q):\n%s", leaked, notes)
		}
	}
	if strings.Contains(notes, `class="backlink"`) {
		t.Errorf("orphan note should not have a backlink:\n%s", notes)
	}

	// Re-parsing and rebuilding must not duplicate embedded notes or backlinks.
	reparsed := parseTestEPUB(t, files)
	ids := map[string]bool{}
	for _, n := range reparsed.Notes.Sections {
		ids[n.ID] = true
	}
	for _, id := range []string{"n1", "n2", "shared", "orphan"} {
		if !ids[id] {
			t.Errorf("roundtrip lost note %q (notes: %v)", id, ids)
		}
	}
	if len(reparsed.Notes.Sections) != 4 {
		t.Errorf("notes after roundtrip = %d, want 4 (no duplicates)", len(reparsed.Notes.Sections))
	}
	files2 := readEPUB(t, reparsed)
	for name, content := range files2 {
		if strings.HasPrefix(name, "OEBPS/text/chap_") {
			if n := strings.Count(content, `<aside epub:type="footnote"`); n != 2 {
				t.Errorf("%s aside count after roundtrip = %d, want 2:\n%s", name, n, content)
			}
			if n := strings.Count(content, `class="backlink"`); n != 2 {
				t.Errorf("%s backlink count after roundtrip = %d, want 2:\n%s", name, n, content)
			}
		}
	}
	if n := strings.Count(files2["OEBPS/text/notes.xhtml"], `<aside epub:type="footnote"`); n != 1 {
		t.Errorf("notes.xhtml aside count after roundtrip = %d, want 1", n)
	}
}

// TestDefaultBacklinkIsNotANoteTitle guards the roundtrip of a note without a
// number/title: litagent writes the "↩" fallback backlink, and re-parsing must
// not turn that presentation arrow into a note title (otherwise the export
// self-check sees an extra paragraph and blocks the file).
func TestDefaultBacklinkIsNotANoteTitle(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{Title: "Notes", Lang: "ru"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:      "ch1",
			Title:   []model.Block{para(txt("Глава"))},
			Content: []model.Block{para(txt("Текст"), noteLink("#n1", "1"), txt("."))},
		}}}},
		Notes: &model.Body{Sections: []*model.Section{{
			ID:      "n1",
			Content: []model.Block{para(txt("Сноска без номера."))},
		}}},
	}

	files := readEPUB(t, book)
	chapter := ""
	for name, content := range files {
		if strings.HasPrefix(name, "OEBPS/text/chap_") {
			chapter += content
		}
	}
	if !strings.Contains(chapter, `class="backlink" epub:type="noteref" href="#noteref-1">`+noteDefaultBacklink+`</a>`) {
		t.Fatalf("default backlink missing in chapter:\n%s", chapter)
	}

	reparsed := parseTestEPUB(t, files)
	if reparsed.Notes == nil || len(reparsed.Notes.Sections) != 1 {
		t.Fatalf("notes after roundtrip = %+v", reparsed.Notes)
	}
	n := reparsed.Notes.Sections[0]
	if len(n.Title) != 0 {
		t.Errorf("fallback backlink leaked into note title: %q", model.BlocksText(n.Title))
	}
	if got := model.BlocksText(n.Content); got != "Сноска без номера." {
		t.Errorf("note content = %q", got)
	}
}

// TestSplitChapterEmbedsFootnotesInOwnFile ensures that when an oversized
// chapter is split, a footnote stays in the XHTML file of the section that
// actually cites it.
func TestSplitChapterEmbedsFootnotesInOwnFile(t *testing.T) {
	long := strings.Repeat("Родительский текст. ", 20)
	book := &model.Book{
		Meta: model.Metadata{Title: "Split", Lang: "ru"},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "part",
			Title: []model.Block{para(txt("Часть"))},
			Content: []model.Block{
				para(txt(long), noteLink("#np", "1")),
			},
			Children: []*model.Section{{
				ID:    "child",
				Title: []model.Block{para(txt("Глава"))},
				Content: []model.Block{
					para(txt("Дочерний текст"), noteLink("#nc", "2"), txt(".")),
				},
			}},
		}}}},
		Notes: &model.Body{Sections: []*model.Section{
			noteSec("np", "1", "Сноска родителя."),
			noteSec("nc", "2", "Сноска ребёнка."),
		}},
	}

	files := readEPUBOpts(t, book, Options{SplitThresholdBytes: 80})
	parent := files["OEBPS/text/chap_0001.xhtml"]
	child := files["OEBPS/text/chap_0002.xhtml"]
	if parent == "" || child == "" {
		t.Fatalf("expected split into two chapter files, got %v", keys(files))
	}
	if !strings.Contains(parent, `href="#np"`) || !strings.Contains(parent, `<aside epub:type="footnote" id="np"`) {
		t.Errorf("parent footnote not embedded in parent file:\n%s", parent)
	}
	if strings.Contains(parent, `id="nc"`) || strings.Contains(parent, "Сноска ребёнка.") {
		t.Errorf("child footnote leaked into parent file:\n%s", parent)
	}
	if !strings.Contains(child, `href="#nc"`) || !strings.Contains(child, `<aside epub:type="footnote" id="nc"`) {
		t.Errorf("child footnote not embedded in child file:\n%s", child)
	}
	if strings.Contains(child, `id="np"`) || strings.Contains(child, "Сноска родителя.") {
		t.Errorf("parent footnote leaked into child file:\n%s", child)
	}
	if _, ok := files["OEBPS/text/notes.xhtml"]; ok {
		t.Error("referenced split footnotes duplicated into notes.xhtml")
	}
}
