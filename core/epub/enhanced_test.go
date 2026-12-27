package epub

import (
	"strings"
	"testing"

	"litagent/core/model"
)

const enhancedContainerXML = `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

func enhancedOPF(manifest, spine string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:title>Enhanced Test</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>` + manifest + `</manifest>
  <spine>` + spine + `</spine>
</package>`
}

func enhancedXHTML(body string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Untitled</title></head><body>` + body + `</body></html>`
}

func TestParseNCXEntries(t *testing.T) {
	ncx := `<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><navMap>
<navPoint id="p1"><navLabel><text>Part One</text></navLabel><content src="text/part1.xhtml"/>
  <navPoint id="c1"><navLabel><text>Chapter 1</text></navLabel><content src="text/ch1.xhtml#start"/></navPoint>
</navPoint>
<navPoint id="p2"><navLabel><text>Part Two</text></navLabel><content src="text/part2.xhtml"/></navPoint>
</navMap></ncx>`
	entries := parseNCX([]byte(ncx))
	want := []navEntry{
		{href: "text/part1.xhtml", label: "Part One"},
		{href: "text/ch1.xhtml#start", label: "Chapter 1"},
		{href: "text/part2.xhtml", label: "Part Two"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
	for i, w := range want {
		if entries[i].href != w.href || entries[i].label != w.label {
			t.Errorf("entry %d = %+v, want %+v", i, entries[i], w)
		}
	}
}

// TestRoleHeadingBecomesChapterTitle covers the iBooks Enhanced Edition
// layout: a blank spacer, a "Chapter N" paragraph and a role="heading" span.
// The two heading lines must become one real <h1> and the nav entry, not plain
// body paragraphs and "Без названия".
func TestRoleHeadingBecomesChapterTitle(t *testing.T) {
	files := map[string]string{
		"META-INF/container.xml": enhancedContainerXML,
		"OEBPS/content.opf": enhancedOPF(
			`<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
			 <item id="ch1" href="content1.xhtml" media-type="application/xhtml+xml"/>`,
			`<itemref idref="ch1"/>`,
		),
		"OEBPS/nav.xhtml": enhancedXHTML(`<nav epub:type="toc"><ol><li><a href="content1.xhtml">The Boy Who Lived</a></li></ol></nav>`),
		"OEBPS/content1.xhtml": enhancedXHTML(`<section id="ch1">
<p id="p0">&#xA0;</p>
<p id="p1">Chapter 1</p>
<p id="p2"><span role="heading">The Boy Who Lived</span></p>
<p id="p3">Mr. and Mrs. Dursley, of number four, Privet Drive, were proud to say that they were perfectly normal.</p>
</section>`),
	}

	book := parseTestEPUB(t, files)
	if len(book.Bodies) != 1 || len(book.Bodies[0].Sections) != 1 {
		t.Fatalf("unexpected structure: %+v", book.Bodies)
	}
	sec := book.Bodies[0].Sections[0]
	if got := model.BlocksText(sec.Title); got != "Chapter 1 The Boy Who Lived" {
		t.Fatalf("section title = %q", got)
	}
	if got := plainBlocks(sec.Content); got != "Mr. and Mrs. Dursley, of number four, Privet Drive, were proud to say that they were perfectly normal." {
		t.Errorf("content = %q (heading duplicated or body lost)", got)
	}
	for _, b := range sec.Content {
		if p, ok := b.(*model.Paragraph); ok && p.Heading {
			t.Errorf("heading leaked into content as a paragraph: %q", model.InlinesText(p.Inlines))
		}
	}

	out := readEPUB(t, book)
	chap := out["OEBPS/text/chap_0001.xhtml"]
	if !strings.Contains(chap, `<h1>Chapter 1<br/>The Boy Who Lived</h1>`) {
		t.Errorf("chapter heading is not a real two-line <h1>:\n%s", chap)
	}
	if strings.Count(chap, "The Boy Who Lived") != 2 { // <title> + <h1>
		t.Errorf("title text duplicated in chapter:\n%s", chap)
	}
	nav := out["OEBPS/nav.xhtml"]
	if !strings.Contains(nav, ">Chapter 1 The Boy Who Lived</a>") {
		t.Errorf("nav lost chapter title:\n%s", nav)
	}
	if strings.Contains(nav, "Без названия") {
		t.Errorf("nav has untitled entry:\n%s", nav)
	}
}

// TestNavFallbackDeadLinksAndImages covers the rest of the Enhanced Edition
// structure: titles from the source nav (deduplicating a plain heading), dead
// iBooks/JavaScript wrappers around images, and dropping the non-working
// in-book table of contents page now that generated nav is clickable.
func TestNavFallbackDeadLinksAndImages(t *testing.T) {
	files := map[string]string{
		"META-INF/container.xml": enhancedContainerXML,
		"OEBPS/content.opf": enhancedOPF(
			`<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
			 <item id="front" href="front.xhtml" media-type="application/xhtml+xml"/>
			 <item id="toc" href="tocpage.xhtml" media-type="application/xhtml+xml"/>
			 <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
			 <item id="pic" href="images/pic.png" media-type="image/png"/>`,
			`<itemref idref="front"/><itemref idref="toc"/><itemref idref="ch1"/>`,
		),
		"OEBPS/nav.xhtml": enhancedXHTML(`<nav epub:type="toc"><ol>
<li><a href="front.xhtml">Dedication</a></li>
<li><a href="tocpage.xhtml">Table of Contents</a></li>
<li><a href="ch1.xhtml">The Boy Who Lived</a></li>
</ol></nav>`),
		"OEBPS/front.xhtml": enhancedXHTML(`<p>Dedication</p><p>For everyone who loves stories.</p>`),
		"OEBPS/tocpage.xhtml": enhancedXHTML(`<p>Table of Contents</p><p>&#xA0;</p>
<p><a href="ibooks:///#chapterguid(n-1)">CHAPTER 1 THE BOY WHO LIVED</a></p>
<p><a href="ibooks:///#chapterguid(n-2)">CHAPTER 2 THE VANISHING GLASS</a></p>
<p><a href="ibooks:///#chapterguid(n-3)">CHAPTER 3 THE LETTERS FROM NO ONE</a></p>`),
		"OEBPS/ch1.xhtml": enhancedXHTML(`<p id="p0"><span role="heading">The Boy Who Lived</span></p>
<p id="pimg"><a href="ibooks:///#chapterguid(n-1)"><img class="s4" src="images/pic.png" alt=""/></a></p>
<object data-bundle-path="assets/widgets/scene.wdgt"><figure><a href="javascript:window.location='assets/widgets/scene.wdgt/index.html'"><img src="images/pic.png" alt=""/></a></figure></object>
<p id="p2">Body paragraph.</p>`),
		"OEBPS/images/pic.png": "png-bytes",
	}

	book := parseTestEPUB(t, files)
	model.PrepareHeadings(book)
	sections := book.Bodies[0].Sections
	if len(sections) != 2 {
		t.Fatalf("sections left = %d, want 2 (dead TOC page dropped): %+v", len(sections), sections)
	}
	if got := model.BlocksText(sections[0].Title); got != "Dedication" {
		t.Errorf("front title = %q, want nav fallback Dedication", got)
	}
	if got := plainBlocks(sections[0].Content); got != "For everyone who loves stories." {
		t.Errorf("front content = %q, plain heading must not be duplicated", got)
	}
	if got := model.BlocksText(sections[1].Title); got != "The Boy Who Lived" {
		t.Errorf("chapter title = %q, want role=heading title", got)
	}

	// Both dead wrappers are flattened into block images with their anchors.
	var images []*model.Image
	for _, b := range sections[1].Content {
		if img, ok := b.(*model.Image); ok {
			images = append(images, img)
		}
	}
	if len(images) != 2 {
		t.Fatalf("block images in chapter = %d, want 2", len(images))
	}
	if images[0].ID != "pimg" || images[1].ID != "" {
		t.Errorf("image anchors = %q/%q, want pimg and none", images[0].ID, images[1].ID)
	}
	if got := plainBlocks(sections[1].Content); got != "Body paragraph." {
		t.Errorf("chapter content = %q (heading must not leak)", got)
	}

	out := readEPUB(t, book)
	if _, ok := out["OEBPS/images/pic.png"]; !ok {
		t.Error("referenced image dropped from output")
	}
	nav := out["OEBPS/nav.xhtml"]
	for _, want := range []string{"Dedication", "The Boy Who Lived"} {
		if !strings.Contains(nav, want) {
			t.Errorf("nav missing %q:\n%s", want, nav)
		}
	}
	if strings.Contains(nav, "Table of Contents") {
		t.Errorf("dead TOC page left in nav:\n%s", nav)
	}
	foundImage := false
	for _, content := range out {
		if strings.Contains(content, "javascript:") || strings.Contains(content, "ibooks:") {
			t.Errorf("dead link leaked into output:\n%s", content)
		}
		if strings.Contains(content, `<div class="image" id="pimg"><img src="../images/pic.png" alt=""/></div>`) {
			foundImage = true
		}
	}
	if !foundImage {
		t.Error("image wrapped in a dead iBooks link was not rendered as a block image with its anchor")
	}
}
