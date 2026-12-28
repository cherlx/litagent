package epub

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"litagent/core/model"
)

const testContainerXML = `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`

func zipEPUB(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func parseTestEPUB(t *testing.T, files map[string]string) *model.Book {
	t.Helper()
	files["META-INF/container.xml"] = testContainerXML
	book, err := Parse(bytes.NewReader(zipEPUB(t, files)))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return book
}

func plainInlines(in []model.Inline) string {
	var sb strings.Builder
	var walk func([]model.Inline)
	walk = func(xs []model.Inline) {
		for _, x := range xs {
			switch n := x.(type) {
			case *model.Text:
				sb.WriteString(n.Value)
			case *model.Styled:
				walk(n.Children)
			case *model.Link:
				walk(n.Children)
			}
		}
	}
	walk(in)
	return sb.String()
}

func plainBlocks(blocks []model.Block) string {
	var parts []string
	for _, b := range blocks {
		switch n := b.(type) {
		case *model.Paragraph:
			parts = append(parts, plainInlines(n.Inlines))
		case *model.Subtitle:
			parts = append(parts, plainInlines(n.Inlines))
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// TestParseEPUBStructure covers the fields the EPUB builder needs to reproduce
// the source layout: nested sections, headings, noterefs, footnotes, images,
// inline formatting, blocks and source whitespace.
func TestParseEPUBStructure(t *testing.T) {
	files := map[string]string{
		"OEBPS/content.opf": `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:identifier id="isbn">urn:isbn:978-5-00000-000-0</dc:identifier>
    <meta refines="#isbn" property="identifier-type" scheme="onix:codelist5">15</meta>
    <dc:title>Тестовая книга</dc:title>
    <dc:language>ru</dc:language>
    <dc:creator>Лев Толстой</dc:creator>
    <dc:contributor id="t0">Иван Петров</dc:contributor>
    <meta refines="#t0" property="role" scheme="marc:relators">trl</meta>
    <dc:publisher>Издатель</dc:publisher>
    <dc:date>2020</dc:date>
    <dc:subject>проба</dc:subject>
    <dc:description>Аннотация книги.</dc:description>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="c1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
    <item id="cover-img" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>
    <item id="i1" href="images/i1.jpg" media-type="image/jpeg"/>
  </manifest>
  <spine>
    <itemref idref="c1"/>
    <itemref idref="notes"/>
  </spine>
  <guide>
    <reference type="notes" href="text/notes.xhtml"/>
  </guide>
</package>`,
		"OEBPS/text/ch1.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<body>
<section id="ch1">
<h1>Глава <br/>первая</h1>
<p id="p1">Текст с <em>курсивом</em> и сноской<a href="notes.xhtml#n1" epub:type="noteref">1</a>.</p>
<p id="p2">до<strong> жирный</strong> после</p>
<div class="image"><img src="../images/i1.jpg" alt="Илл"/></div>
<div class="epigraph"><p>Эпиграф</p><p class="text-author">Автор</p></div>
<div class="empty-line"></div>
<section id="sub1">
<h2>Подглава</h2>
<p>Второй текст.</p>
</section>
</section>
</body>
</html>`,
		"OEBPS/text/notes.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<body>
<aside epub:type="footnote" id="n1"><p class="note-title">1</p><p>Сноска <em>курсивом</em>.</p></aside>
<aside epub:type="footnote" id="n2"><p class="note-title">2</p><p>Вторая.</p></aside>
</body>
</html>`,
		"OEBPS/images/cover.jpg": "cover",
		"OEBPS/images/i1.jpg":    "image",
	}

	book := parseTestEPUB(t, files)

	// --- metadata ---
	m := book.Meta
	if m.Title != "Тестовая книга" || m.Lang != "ru" {
		t.Errorf("metadata title/lang = %q/%q", m.Title, m.Lang)
	}
	if m.ISBN != "978-5-00000-000-0" {
		t.Errorf("ISBN = %q, want identifier typed as ISBN", m.ISBN)
	}
	if m.DocID != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("DocID = %q, want source book uuid", m.DocID)
	}
	if len(m.Keywords) != 1 || m.Keywords[0] != "проба" {
		t.Errorf("keywords = %v", m.Keywords)
	}
	if len(m.Annotation) != 1 || plainBlocks(m.Annotation) != "Аннотация книги." {
		t.Errorf("annotation = %v", m.Annotation)
	}
	if len(m.Translators) != 1 || m.Translators[0].Last != "Петров" {
		t.Errorf("translators = %+v", m.Translators)
	}
	if m.CoverHref != "cover-img" {
		t.Errorf("cover = %q", m.CoverHref)
	}
	if len(book.Binaries) != 2 {
		t.Errorf("binaries = %d, want 2", len(book.Binaries))
	}

	// --- structure ---
	if len(book.Bodies) != 1 || len(book.Bodies[0].Sections) != 1 {
		t.Fatalf("bodies/sections = %d/%d, want 1/1", len(book.Bodies), len(book.Bodies[0].Sections))
	}
	ch := book.Bodies[0].Sections[0]
	if ch.ID != "ch1" {
		t.Errorf("section id = %q", ch.ID)
	}
	if got := plainBlocks(ch.Title); got != "Глава первая" {
		t.Errorf("chapter title = %q", got)
	}
	if len(ch.Children) != 1 || plainBlocks(ch.Children[0].Title) != "Подглава" {
		t.Errorf("subchapter not preserved: %+v", ch.Children)
	}

	var para, para2 *model.Paragraph
	for _, b := range ch.Content {
		if p, ok := b.(*model.Paragraph); ok {
			switch p.ID {
			case "p1":
				para = p
			case "p2":
				para2 = p
			}
		}
	}
	if para == nil || para2 == nil {
		t.Fatalf("paragraphs p1/p2 not found in %d blocks", len(ch.Content))
	}
	if got := plainInlines(para2.Inlines); got != "до жирный после" {
		t.Errorf("space inside <strong> lost: %q", got)
	}
	if got := plainInlines(para.Inlines); got != "Текст с курсивом и сноской1." {
		t.Errorf("paragraph text = %q (words glued?)", got)
	}
	var link *model.Link
	var emph bool
	for _, x := range para.Inlines {
		switch n := x.(type) {
		case *model.Link:
			link = n
		case *model.Styled:
			emph = emph || n.Kind == model.StyleEmphasis
		}
	}
	if link == nil || !link.Note || link.Href != "#n1" {
		t.Errorf("noteref = %+v", link)
	}
	if !emph {
		t.Error("emphasis lost")
	}

	var hasImage, hasEpigraph, hasEmpty bool
	for _, b := range ch.Content {
		switch b.(type) {
		case *model.Image:
			hasImage = true
		case *model.Epigraph:
			hasEpigraph = true
		case *model.EmptyLine:
			hasEmpty = true
		}
	}
	if !hasImage || !hasEpigraph || !hasEmpty {
		t.Errorf("blocks lost: image=%v epigraph=%v empty=%v", hasImage, hasEpigraph, hasEmpty)
	}

	// --- notes ---
	if book.Notes == nil || len(book.Notes.Sections) != 2 {
		t.Fatalf("notes = %+v", book.Notes)
	}
	n1 := book.Notes.Sections[0]
	if n1.ID != "n1" || plainBlocks(n1.Title) != "1" {
		t.Errorf("note id/title = %q/%q", n1.ID, plainBlocks(n1.Title))
	}
	if got := plainBlocks(n1.Content); got != "Сноска курсивом." {
		t.Errorf("note text = %q (space before </em> lost?)", got)
	}
}

// TestParseRoundTrip re-exports a built EPUB: navigation, footnotes, images,
// inline formatting and metadata must survive the second pass.
func TestParseRoundTrip(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{
			Title:     "Книга",
			Lang:      "ru",
			ISBN:      "978-5-00000-000-0",
			Authors:   []model.Person{{First: "Лев", Last: "Толстой"}},
			CoverHref: "cover.jpg",
		},
		Binaries: []model.Binary{
			{ID: "cover.jpg", ContentType: "image/jpeg", Data: []byte("cover")},
			{ID: "i1", ContentType: "image/png", Data: []byte("img")},
		},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "ch1",
			Title: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Глава первая"}}}},
			Content: []model.Block{
				&model.Paragraph{ID: "p1", Inlines: []model.Inline{
					&model.Text{Value: "слово "},
					&model.Styled{Kind: model.StyleEmphasis, Children: []model.Inline{&model.Text{Value: "курсив"}}},
					&model.Link{Href: "#n1", Note: true, Children: []model.Inline{&model.Text{Value: "1"}}},
				}},
				&model.Image{Href: "i1", Alt: "Илл"},
				&model.Paragraph{Heading: true, Inlines: []model.Inline{&model.Text{Value: "ПОДЗАГОЛОВОК"}}},
			},
			Children: []*model.Section{{
				ID:      "sub1",
				Title:   []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Подглава"}}}},
				Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}}},
			}},
		}}}},
		Notes: &model.Body{Name: "notes", Sections: []*model.Section{{
			ID:      "n1",
			Title:   []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "1"}}}},
			Content: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Сноска."}}}},
		}}},
	}

	var first bytes.Buffer
	if err := Build(book, Options{}, &first); err != nil {
		t.Fatalf("first build: %v", err)
	}
	parsed, err := Parse(bytes.NewReader(first.Bytes()))
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}

	// Structure restored from XHTML.
	if len(parsed.Bodies) != 1 || len(parsed.Bodies[0].Sections) != 1 {
		t.Fatalf("sections = %d", len(parsed.Bodies[0].Sections))
	}
	ch := parsed.Bodies[0].Sections[0]
	if got := plainBlocks(ch.Title); got != "Глава первая" {
		t.Errorf("chapter title = %q (headings not restored)", got)
	}
	if len(ch.Children) != 1 || plainBlocks(ch.Children[0].Title) != "Подглава" {
		t.Errorf("nested chapter lost: %+v", ch.Children)
	}
	if parsed.Notes == nil || len(parsed.Notes.Sections) != 1 || parsed.Notes.Sections[0].ID != "n1" {
		t.Fatalf("notes lost: %+v", parsed.Notes)
	}
	if parsed.Meta.ISBN != "978-5-00000-000-0" {
		t.Errorf("ISBN = %q", parsed.Meta.ISBN)
	}
	if parsed.Meta.CoverHref == "" || len(parsed.Binaries) != 2 {
		t.Errorf("cover/binaries = %q/%d", parsed.Meta.CoverHref, len(parsed.Binaries))
	}
	if parsed.Meta.DocID == "" {
		t.Error("source identifier not preserved")
	}

	// Second build: the TOC must have real titles, not "Без названия".
	files := readEPUB(t, parsed)
	nav := files["OEBPS/nav.xhtml"]
	for _, want := range []string{"Глава первая", "Подглава", "ПОДЗАГОЛОВОК"} {
		if !strings.Contains(nav, want) {
			t.Errorf("nav missing %q:\n%s", want, nav)
		}
	}
	if strings.Contains(nav, "Без названия") {
		t.Errorf("nav has placeholder titles:\n%s", nav)
	}

	// Footnotes and images survive the second pass. The footnote stays in the
	// chapter that cites it (local href) so Kindle can show it as a popup.
	var chap string
	for name, content := range files {
		switch {
		case strings.HasPrefix(name, "OEBPS/text/chap_"):
			chap += content
			if strings.Contains(content, "cover.jpg") {
				t.Errorf("cover page duplicated into %s", name)
			}
		case name == "OEBPS/text/notes.xhtml":
			t.Errorf("referenced footnote duplicated into notes.xhtml:\n%s", content)
		}
	}
	if !strings.Contains(chap, `epub:type="noteref"`) || !strings.Contains(chap, `href="#n1"`) {
		t.Errorf("local noteref lost:\n%s", chap)
	}
	if !strings.Contains(chap, `<aside epub:type="footnote" id="n1" class="note">`) || !strings.Contains(chap, "Сноска.") {
		t.Errorf("footnote aside lost from chapter:\n%s", chap)
	}
	if n := strings.Count(chap, `<aside epub:type="footnote"`); n != 1 {
		t.Errorf("footnote aside count = %d, want 1 (must not accumulate):\n%s", n, chap)
	}
	if !strings.Contains(chap, `id="noteref-1"`) {
		t.Errorf("noteref anchor missing:\n%s", chap)
	}
	if n := strings.Count(chap, `class="backlink"`); n != 1 {
		t.Errorf("backlink count = %d, want 1 (must not accumulate):\n%s", n, chap)
	}
	if !strings.Contains(chap, `class="backlink" epub:type="noteref" href="#noteref-1">1.</a> Сноска.`) {
		t.Errorf("footnote does not open with its number link back:\n%s", chap)
	}
	if strings.Contains(chap, "↩") || strings.Contains(chap, `<p class="backlink">`) {
		t.Errorf("unexpected trailing backlink:\n%s", chap)
	}
	if !strings.Contains(chap, `слово <em>курсив</em>`) {
		t.Errorf("inline emphasis or space around it lost:\n%s", chap)
	}
	var imgPath string
	for name := range files {
		if strings.HasPrefix(name, "OEBPS/images/") && strings.HasSuffix(name, "i1.png") {
			imgPath = name
		}
	}
	if imgPath == "" {
		t.Fatalf("inline image not re-exported: %v", keys(files))
	}
	if !strings.Contains(chap, strings.TrimPrefix(imgPath, "OEBPS/")) {
		t.Errorf("image reference lost:\n%s", chap)
	}
}

// TestUntitledSectionKeepsNoPlaceholderTitle guards re-importing an EPUB built
// from an untitled section: the synthetic "Без названия" TOC label must not
// become a real title paragraph, otherwise re-export adds a heading and the
// export self-check counts one extra paragraph.
func TestUntitledSectionKeepsNoPlaceholderTitle(t *testing.T) {
	book := &model.Book{
		Bodies: []*model.Body{{Sections: []*model.Section{{
			Content: []model.Block{
				&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Текст."}}},
			},
		}}}},
	}
	var first bytes.Buffer
	if err := Build(book, Options{}, &first); err != nil {
		t.Fatalf("first build: %v", err)
	}
	parsed, err := Parse(bytes.NewReader(first.Bytes()))
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if len(parsed.Bodies) != 1 || len(parsed.Bodies[0].Sections) != 1 {
		t.Fatalf("sections = %+v", parsed.Bodies)
	}
	sec := parsed.Bodies[0].Sections[0]
	if len(sec.Title) != 0 {
		t.Errorf("untitled section gained a title: %q", plainBlocks(sec.Title))
	}
	if got := len(sec.Content); got != 1 {
		t.Errorf("content blocks = %d, want 1", got)
	}
	files := readEPUB(t, parsed)
	for name, content := range files {
		if strings.HasPrefix(name, "OEBPS/text/chap_") && strings.Contains(content, ">Без названия</h") {
			t.Errorf("placeholder title rendered into %s:\n%s", name, content)
		}
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
