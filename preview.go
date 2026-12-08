package main

import (
	"html"
	"strings"

	"litagent/core/model"
)

// previewPage is one preview unit: the rendered HTML of a whole section.
type previewPage struct {
	title string
	html  string
}

// previewTOCEntry is one line of the preview table of contents.
type previewTOCEntry struct {
	level int // nesting depth, 0 = top-level section
	title string
	page  int // 0-based page index
}

// buildPreviewPages flattens a (corrected) book into preview pages and a table
// of contents: a front-matter page per body that has its own title or epigraph,
// followed by one page per top-level section, each recursively followed by its
// children's pages. A page holds its section's own content in full; nested
// sections are separate pages, never inlined into an ancestor. Footnotes
// (book.Notes) are not paginated here — EPUB export keeps them in a separate
// notes.xhtml, and preview stays scoped to the narrative body.
func buildPreviewPages(book *model.Book) ([]previewPage, []previewTOCEntry) {
	var pages []previewPage
	var toc []previewTOCEntry
	for _, body := range book.Bodies {
		if len(body.Title) > 0 || len(body.Epigraph) > 0 {
			var epi [][]model.Block
			if len(body.Epigraph) > 0 {
				epi = [][]model.Block{body.Epigraph}
			}
			pages, toc = appendSectionPage(pages, toc, 0, body.Title, epi, body.Image, nil, nil)
		}
		for _, sec := range body.Sections {
			pages, toc = flattenSection(sec, 0, pages, toc)
		}
	}
	return pages, toc
}

// flattenSection appends sec's own page, then each child section's page(s) in
// document order.
func flattenSection(sec *model.Section, level int, pages []previewPage, toc []previewTOCEntry) ([]previewPage, []previewTOCEntry) {
	pages, toc = appendSectionPage(pages, toc, level, sec.Title, sec.Epigraphs, sec.Image, sec.Annotation, sec.Content)
	for _, c := range sec.Children {
		pages, toc = flattenSection(c, level+1, pages, toc)
	}
	return pages, toc
}

// appendSectionPage renders one section/body page — header (title + epigraphs +
// image + annotation) followed by its content — and appends the matching TOC
// entry. The order mirrors the EPUB renderer (xhtml.go).
func appendSectionPage(pages []previewPage, toc []previewTOCEntry, level int, title []model.Block, epigraphs [][]model.Block, image *model.Image, annotation, content []model.Block) ([]previewPage, []previewTOCEntry) {
	label := previewBlocksText(title)
	if label == "" {
		label = "Без названия"
	}

	r := &previewRenderer{}
	r.writeHeader(title, epigraphs, image, annotation)
	r.blocks(content)

	toc = append(toc, previewTOCEntry{level: level, title: label, page: len(pages)})
	pages = append(pages, previewPage{title: label, html: r.w.String()})
	return pages, toc
}

type previewRenderer struct {
	w strings.Builder // rendered HTML
}

// writeHeader renders a section/body's title (as a single fixed heading — a
// per-depth h1..h6 no longer carries meaning), its epigraphs and its annotation.
func (r *previewRenderer) writeHeader(title []model.Block, epigraphs [][]model.Block, image *model.Image, annotation []model.Block) {
	if len(title) > 0 {
		r.w.WriteString("<h2>")
		for i, b := range title {
			if p, ok := b.(*model.Paragraph); ok {
				if i > 0 {
					r.w.WriteString("<br/>")
				}
				r.inlines(p.Inlines)
			}
		}
		r.w.WriteString("</h2>")
	}
	for _, ep := range epigraphs {
		r.w.WriteString(`<div class="epi">`)
		r.blocks(ep)
		r.w.WriteString("</div>")
	}
	if image != nil {
		r.block(image)
	}
	if len(annotation) > 0 {
		r.w.WriteString(`<div class="annotation">`)
		r.blocks(annotation)
		r.w.WriteString("</div>")
	}
}

func (r *previewRenderer) blocks(blocks []model.Block) {
	for _, b := range blocks {
		r.block(b)
	}
}

func (r *previewRenderer) block(b model.Block) {
	switch n := b.(type) {
	case *model.Paragraph:
		r.w.WriteString("<p>")
		r.inlines(n.Inlines)
		r.w.WriteString("</p>")
	case *model.Subtitle:
		r.w.WriteString(`<p class="sub">`)
		r.inlines(n.Inlines)
		r.w.WriteString("</p>")
	case *model.EmptyLine:
		r.w.WriteString(`<div class="el"></div>`)
	case *model.Poem:
		r.w.WriteString(`<div class="poem">`)
		for _, st := range n.Stanzas {
			for _, v := range st.Verses {
				r.w.WriteString(`<p class="v">`)
				r.inlines(v)
				r.w.WriteString("</p>")
			}
		}
		r.w.WriteString("</div>")
	case *model.Cite:
		r.w.WriteString("<blockquote>")
		r.blocks(n.Content)
		if len(n.TextAuthor) > 0 {
			r.w.WriteString(`<p class="author">`)
			r.inlines(n.TextAuthor)
			r.w.WriteString("</p>")
		}
		r.w.WriteString("</blockquote>")
	case *model.Epigraph:
		r.w.WriteString(`<div class="epi">`)
		r.blocks(n.Content)
		r.w.WriteString("</div>")
	case *model.TextAuthor:
		r.w.WriteString(`<p class="author">`)
		r.inlines(n.Inlines)
		r.w.WriteString("</p>")
	case *model.Image:
		r.w.WriteString(`<p class="img">[изображение]</p>`)
	}
}

func (r *previewRenderer) inlines(in []model.Inline) {
	for _, x := range in {
		switch n := x.(type) {
		case *model.Text:
			r.w.WriteString(html.EscapeString(n.Value))
		case *model.Styled:
			tag := previewTag(n.Kind)
			if tag != "" {
				r.w.WriteString("<" + tag + ">")
			}
			r.inlines(n.Children)
			if tag != "" {
				r.w.WriteString("</" + tag + ">")
			}
		case *model.Link:
			r.inlines(n.Children)
		}
	}
}

func previewTag(k model.StyleKind) string {
	switch k {
	case model.StyleStrong:
		return "b"
	case model.StyleEmphasis:
		return "i"
	case model.StyleStrikethrough:
		return "s"
	case model.StyleSub:
		return "sub"
	case model.StyleSup:
		return "sup"
	case model.StyleCode:
		return "code"
	default:
		return ""
	}
}

// previewBlocksText flattens title/heading blocks to a plain label string.
// Duplicated (rather than imported) from core/epub/plan.go's blocksText to
// keep the preview feature independent of the epub package.
func previewBlocksText(blocks []model.Block) string {
	var parts []string
	for _, b := range blocks {
		switch n := b.(type) {
		case *model.Paragraph:
			if s := previewInlinesText(n.Inlines); s != "" {
				parts = append(parts, s)
			}
		case *model.Subtitle:
			if s := previewInlinesText(n.Inlines); s != "" {
				parts = append(parts, s)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func previewInlinesText(in []model.Inline) string {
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
	return strings.TrimSpace(sb.String())
}
