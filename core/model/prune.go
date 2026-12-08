package model

// DropMissingImages removes image references whose binary is absent from the
// book and returns the removed hrefs in document order. coverCleared reports
// whether the cover pointer was dropped as well.
//
// The EPUB renderer already skips such images, so the built file does not
// change; pruning keeps the model honest (no dead elements, no bogus
// "[изображение]" placeholders in the preview, no phantom cover in the summary).
func (b *Book) DropMissingImages() (refs []string, coverCleared bool) {
	have := make(map[string]bool, len(b.Binaries))
	for _, bin := range b.Binaries {
		have[bin.ID] = true
	}
	p := &imagePruner{have: have}
	for _, body := range b.Bodies {
		body.Title = p.blocks(body.Title)
		body.Epigraph = p.blocks(body.Epigraph)
		if body.Image != nil && p.drop(body.Image.Href) {
			body.Image = nil
		}
		for _, sec := range body.Sections {
			p.section(sec)
		}
	}
	if href := b.Meta.CoverHref; href != "" && !have[href] {
		b.Meta.CoverHref = ""
		coverCleared = true
	}
	return p.refs, coverCleared
}

type imagePruner struct {
	have map[string]bool
	refs []string
}

// drop reports whether an image reference points nowhere. An empty href is not
// an image reference at all, so it is left alone.
func (p *imagePruner) drop(href string) bool {
	if href == "" || p.have[href] {
		return false
	}
	p.refs = append(p.refs, href)
	return true
}

func (p *imagePruner) section(s *Section) {
	s.Title = p.blocks(s.Title)
	for i := range s.Epigraphs {
		s.Epigraphs[i] = p.blocks(s.Epigraphs[i])
	}
	if s.Image != nil && p.drop(s.Image.Href) {
		s.Image = nil
	}
	s.Annotation = p.blocks(s.Annotation)
	s.Content = p.blocks(s.Content)
	for _, child := range s.Children {
		p.section(child)
	}
}

// blocks covers every block container the same way normalizeBlock does.
func (p *imagePruner) blocks(in []Block) []Block {
	out := in[:0]
	for _, blk := range in {
		switch n := blk.(type) {
		case *Paragraph:
			n.Inlines = p.inlines(n.Inlines)
		case *Subtitle:
			n.Inlines = p.inlines(n.Inlines)
		case *TextAuthor:
			n.Inlines = p.inlines(n.Inlines)
		case *Cite:
			n.Content = p.blocks(n.Content)
			n.TextAuthor = p.inlines(n.TextAuthor)
		case *Epigraph:
			n.Content = p.blocks(n.Content)
			n.TextAuthor = p.inlines(n.TextAuthor)
		case *Annotation:
			n.Content = p.blocks(n.Content)
		case *Poem:
			n.Title = p.blocks(n.Title)
			n.Epigraph = p.blocks(n.Epigraph)
			n.TextAuthor = p.inlines(n.TextAuthor)
			for _, st := range n.Stanzas {
				st.Title = p.blocks(st.Title)
				st.Subtitle = p.inlines(st.Subtitle)
				for i := range st.Verses {
					st.Verses[i] = p.inlines(st.Verses[i])
				}
			}
		case *Table:
			for i := range n.Rows {
				for j := range n.Rows[i].Cells {
					n.Rows[i].Cells[j].Inlines = p.inlines(n.Rows[i].Cells[j].Inlines)
				}
			}
		case *Image:
			if p.drop(n.Href) {
				continue
			}
		}
		out = append(out, blk)
	}
	return out
}

func (p *imagePruner) inlines(in []Inline) []Inline {
	out := in[:0]
	for _, x := range in {
		switch n := x.(type) {
		case *Styled:
			n.Children = p.inlines(n.Children)
		case *Link:
			n.Children = p.inlines(n.Children)
		case *InlineImage:
			if p.drop(n.Href) {
				continue
			}
		}
		out = append(out, x)
	}
	return out
}
