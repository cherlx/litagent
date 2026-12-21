package epub

import (
	"bytes"
	"strings"
	"testing"

	"litagent/core/model"
)

func TestBuildDropsSourceStylesAndUnusedBinaries(t *testing.T) {
	book := &model.Book{
		Meta: model.Metadata{Title: "Clean", Lang: "en", CoverHref: "cover"},
		Bodies: []*model.Body{{
			Sections: []*model.Section{{
				ID: "ch1",
				Title: []model.Block{&model.Paragraph{
					Inlines: []model.Inline{&model.Text{Value: "Chapter"}},
				}},
				Content: []model.Block{
					&model.Paragraph{
						Style: "italic",
						Inlines: []model.Inline{
							&model.Text{Value: "Styled "},
							&model.Styled{Kind: model.StyleNamed, Name: "bold", Children: []model.Inline{
								&model.Text{Value: "text"},
							}},
						},
					},
					&model.Image{Href: "used", Alt: "Illustration"},
				},
			}},
		}},
		Binaries: []model.Binary{
			{ID: "cover", ContentType: "image/jpeg", Data: []byte("cover")},
			{ID: "used", ContentType: "image/png", Data: []byte("png")},
			{ID: "unused", ContentType: "image/png", Data: []byte("unused")},
			{ID: "font", ContentType: "application/x-font-ttf", Data: []byte("font")},
		},
	}

	files := readEPUB(t, book)
	chap := files["OEBPS/text/chap_0001.xhtml"]
	opf := files["OEBPS/content.opf"]

	if strings.Contains(chap, "st-") || strings.Contains(chap, "style=") {
		t.Errorf("source-only style leaked into XHTML:\n%s", chap)
	}
	if !strings.Contains(chap, "Styled text") && !strings.Contains(chap, "Styled </") {
		// Inline markup can split the text; just require both words present.
		if !strings.Contains(chap, "Styled") || !strings.Contains(chap, "text") {
			t.Errorf("text lost while unwrapping named style:\n%s", chap)
		}
	}
	if !strings.Contains(chap, "images/used.png") {
		t.Errorf("used image missing from XHTML:\n%s", chap)
	}
	if _, ok := files["OEBPS/images/unused.png"]; ok {
		t.Error("unused image exported")
	}
	if _, ok := files["OEBPS/images/font"]; ok {
		t.Error("non-image binary exported")
	}
	if !strings.Contains(opf, "images/used.png") || strings.Contains(opf, "unused") || strings.Contains(opf, "font") {
		t.Errorf("manifest contains unexpected images:\n%s", opf)
	}
	if _, ok := files["OEBPS/images/cover.jpg"]; !ok {
		t.Error("cover image missing")
	}
}

func TestDirtyEPUBIsRebuiltClean(t *testing.T) {
	files := map[string]string{
		"OEBPS/content.opf": `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:title>Dirty Book</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="chap1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="notes" href="text/notes.xhtml" media-type="application/xhtml+xml"/>
    <item id="css" href="style.css" media-type="text/css"/>
    <item id="font" href="fonts/body.ttf" media-type="font/ttf"/>
    <item id="used" href="images/used.png" media-type="image/png"/>
    <item id="unused" href="images/unused.png" media-type="image/png"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
    <itemref idref="notes"/>
  </spine>
</package>`,
		"OEBPS/nav.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>Contents</title></head>
<body><nav epub:type="toc"><ol><li><a href="text/ch1.xhtml">Chapter One</a></li></ol></nav></body>
</html>`,
		"OEBPS/style.css":         `p { font-family: "Body"; text-indent: 2em; } .bg { background: url(images/unused.png); }`,
		"OEBPS/fonts/body.ttf":    "not-a-real-font",
		"OEBPS/images/used.png":   "used-png",
		"OEBPS/images/unused.png": "unused-png",
		"OEBPS/text/ch1.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>Chapter One</title><style>p { color: red }</style></head>
<body>
<section id="ch1"><h1>Chapter One</h1>
<p class="st-italic" style="font-size: 20px; text-align: justify">First paragraph with <span class="st-bold" style="font-weight:bold">bold words</span>.</p>
<p style="margin-top:2em">Second paragraph with a footnote<a epub:type="noteref" href="#n1">1</a>.</p>
<div class="image"><img src="../images/used.png" alt="Used"/></div>
<script>alert(1)</script>
</section>
</body>
</html>`,
		"OEBPS/text/notes.xhtml": `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>Notes</title></head>
<body><aside epub:type="footnote" id="n1"><p class="note-title">1</p><p>Footnote text.</p></aside></body>
</html>`,
	}

	book := parseTestEPUB(t, files)
	var buf bytes.Buffer
	if err := Build(book, Options{}, &buf); err != nil {
		t.Fatalf("build: %v", err)
	}
	out := readEPUB(t, book)

	for name := range out {
		lower := strings.ToLower(name)
		for _, bad := range []string{".css", ".js", ".ttf", ".otf", ".woff", ".woff2"} {
			if strings.HasSuffix(lower, bad) {
				t.Errorf("dirty asset leaked into output: %s", name)
			}
		}
	}
	if _, ok := out["OEBPS/images/unused.png"]; ok {
		t.Error("unused source image leaked into output")
	}
	if _, ok := out["OEBPS/images/used.png"]; !ok {
		t.Error("used image disappeared from output")
	}
	for name, content := range out {
		if !strings.HasSuffix(strings.ToLower(name), ".xhtml") && !strings.HasSuffix(strings.ToLower(name), ".opf") {
			continue
		}
		for _, bad := range []string{"<style", "<script", "style=", `class="st-`} {
			if strings.Contains(strings.ToLower(content), bad) {
				t.Errorf("%s still contains %q", name, bad)
			}
		}
	}
	chap := out["OEBPS/text/chap_0001.xhtml"]
	for _, want := range []string{"Chapter One", "First paragraph", "bold words", "Second paragraph", "used.png"} {
		if !strings.Contains(chap, want) {
			t.Errorf("chapter lost %q:\n%s", want, chap)
		}
	}
	if !strings.Contains(out["OEBPS/content.opf"], "noteref-") && !strings.Contains(chap, `epub:type="noteref"`) {
		t.Errorf("footnote reference lost:\n%s", chap)
	}
	if !strings.Contains(out["OEBPS/nav.xhtml"], "Chapter One") {
		t.Errorf("navigation lost chapter title:\n%s", out["OEBPS/nav.xhtml"])
	}
	if !strings.Contains(chap, `epub:type="footnote"`) || !strings.Contains(chap, "Footnote text.") {
		t.Errorf("footnote not embedded in chapter:\n%s", chap)
	}
	if _, ok := out["OEBPS/text/notes.xhtml"]; ok {
		t.Error("referenced footnote duplicated into notes.xhtml")
	}
}
