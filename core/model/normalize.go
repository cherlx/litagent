package model

import "golang.org/x/text/unicode/norm"

// Normalize returns s in Unicode NFC form (no-op when it already is).
func Normalize(s string) string {
	if norm.NFC.IsNormalString(s) {
		return s
	}
	return norm.NFC.String(s)
}

// Normalize puts the parsed book into NFC: text runs, image alternative text
// and human-readable metadata. Identifiers, links and style names are left
// untouched so hrefs keep resolving.
func (b *Book) Normalize() {
	b.Meta.normalize()
	for _, body := range b.Bodies {
		body.normalize()
	}
	if b.Notes != nil {
		b.Notes.normalize()
	}
}

func (m *Metadata) normalize() {
	m.Title = Normalize(m.Title)
	m.Publisher = Normalize(m.Publisher)
	m.City = Normalize(m.City)
	m.OriginalName = Normalize(m.OriginalName)
	for i := range m.Authors {
		m.Authors[i] = normalizePerson(m.Authors[i])
	}
	for i := range m.Translators {
		m.Translators[i] = normalizePerson(m.Translators[i])
	}
	for i := range m.Keywords {
		m.Keywords[i] = Normalize(m.Keywords[i])
	}
	if m.Sequence != nil {
		m.Sequence.Name = Normalize(m.Sequence.Name)
	}
	normalizeBlocks(m.Annotation)
}

func normalizePerson(p Person) Person {
	p.First = Normalize(p.First)
	p.Middle = Normalize(p.Middle)
	p.Last = Normalize(p.Last)
	p.Nick = Normalize(p.Nick)
	return p
}

func (b *Body) normalize() {
	normalizeBlocks(b.Title)
	normalizeBlocks(b.Epigraph)
	normalizeImage(b.Image)
	for _, sec := range b.Sections {
		sec.normalize()
	}
}

func (s *Section) normalize() {
	normalizeBlocks(s.Title)
	for i := range s.Epigraphs {
		normalizeBlocks(s.Epigraphs[i])
	}
	normalizeImage(s.Image)
	normalizeBlocks(s.Annotation)
	normalizeBlocks(s.Content)
	for _, child := range s.Children {
		child.normalize()
	}
}

func normalizeBlocks(blocks []Block) {
	for _, b := range blocks {
		normalizeBlock(b)
	}
}

func normalizeBlock(b Block) {
	switch n := b.(type) {
	case *Paragraph:
		normalizeInlines(n.Inlines)
	case *Subtitle:
		normalizeInlines(n.Inlines)
	case *TextAuthor:
		normalizeInlines(n.Inlines)
	case *Cite:
		normalizeBlocks(n.Content)
		normalizeInlines(n.TextAuthor)
	case *Epigraph:
		normalizeBlocks(n.Content)
		normalizeInlines(n.TextAuthor)
	case *Annotation:
		normalizeBlocks(n.Content)
	case *Poem:
		normalizeBlocks(n.Title)
		normalizeBlocks(n.Epigraph)
		normalizeInlines(n.TextAuthor)
		for _, st := range n.Stanzas {
			normalizeBlocks(st.Title)
			normalizeInlines(st.Subtitle)
			for _, verse := range st.Verses {
				normalizeInlines(verse)
			}
		}
	case *Table:
		for i := range n.Rows {
			for j := range n.Rows[i].Cells {
				normalizeInlines(n.Rows[i].Cells[j].Inlines)
			}
		}
	case *Image:
		normalizeImage(n)
	}
}

func normalizeInlines(in []Inline) {
	for _, x := range in {
		switch n := x.(type) {
		case *Text:
			n.Value = Normalize(n.Value)
		case *Styled:
			normalizeInlines(n.Children)
		case *Link:
			normalizeInlines(n.Children)
		case *InlineImage:
			n.Alt = Normalize(n.Alt)
		}
	}
}

func normalizeImage(img *Image) {
	if img == nil {
		return
	}
	img.Alt = Normalize(img.Alt)
	img.Title = Normalize(img.Title)
}
