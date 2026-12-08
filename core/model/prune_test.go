package model

import "testing"

func paragraph(s string) *Paragraph {
	return &Paragraph{Inlines: []Inline{&Text{Value: s}}}
}

func TestDropMissingImages(t *testing.T) {
	book := &Book{
		Meta:     Metadata{CoverHref: "gone-cover"},
		Binaries: []Binary{{ID: "ok.png", ContentType: "image/png"}},
		Bodies: []*Body{{
			Title: []Block{&Image{Href: "gone-title"}},
			Sections: []*Section{{
				ID:    "ch1",
				Title: []Block{paragraph("Глава")},
				Epigraphs: [][]Block{{
					&Image{Href: "ok.png"},
				}},
				Image: &Image{Href: "gone-section"},
				Content: []Block{
					&Image{Href: "ok.png"},
					&Image{Href: "gone-block"},
					&Paragraph{Inlines: []Inline{
						&Text{Value: "до "},
						&InlineImage{Href: "gone-inline"},
						&Styled{Kind: StyleEmphasis, Children: []Inline{&InlineImage{Href: "gone-styled"}}},
						&Link{Href: "#x", Children: []Inline{&InlineImage{Href: "ok.png"}}},
					}},
					&Poem{Stanzas: []*Stanza{{Verses: [][]Inline{{&InlineImage{Href: "gone-verse"}}}}}},
					&Table{Rows: []TableRow{{Cells: []TableCell{{Inlines: []Inline{&InlineImage{Href: "gone-cell"}}}}}}},
				},
				Children: []*Section{{Image: &Image{Href: "gone-child"}}},
			}},
		}},
	}

	refs, coverCleared := book.DropMissingImages()

	want := map[string]bool{
		"gone-title": true, "gone-section": true, "gone-block": true,
		"gone-inline": true, "gone-styled": true, "gone-verse": true,
		"gone-cell": true, "gone-child": true,
	}
	if len(refs) != len(want) {
		t.Fatalf("refs = %v, want %d entries", refs, len(want))
	}
	for _, r := range refs {
		if !want[r] {
			t.Errorf("unexpected ref %q", r)
		}
	}
	if !coverCleared || book.Meta.CoverHref != "" {
		t.Errorf("cover not cleared: %q, %v", book.Meta.CoverHref, coverCleared)
	}

	// Everything that points at a real binary must survive.
	if book.Bodies[0].Sections[0].Epigraphs[0][0].(*Image).Href != "ok.png" {
		t.Error("valid epigraph image dropped")
	}
	if book.Bodies[0].Sections[0].Image != nil {
		t.Error("missing section image kept")
	}
	if len(book.Bodies[0].Sections[0].Epigraphs) != 1 {
		t.Error("epigraph container lost")
	}
}

func TestDropMissingImagesKeepsValidBook(t *testing.T) {
	book := &Book{
		Meta:     Metadata{CoverHref: "cover.png"},
		Binaries: []Binary{{ID: "cover.png"}},
		Bodies: []*Body{{Sections: []*Section{{
			Title:   []Block{paragraph("Глава")},
			Content: []Block{&Image{Href: "cover.png"}},
		}}}},
	}
	refs, coverCleared := book.DropMissingImages()
	if len(refs) != 0 || coverCleared {
		t.Errorf("valid book changed: refs %v, coverCleared %v", refs, coverCleared)
	}
	if book.Meta.CoverHref != "cover.png" {
		t.Error("cover cleared on a valid book")
	}
	if len(book.Bodies[0].Sections[0].Content) != 1 {
		t.Error("valid image dropped")
	}
}
