package model

import "testing"

func TestNormalizeNFC(t *testing.T) {
	// "и" + combining breve is the decomposed form of "й".
	if got := Normalize("и\u0306"); got != "й" {
		t.Errorf("Normalize = %q, want NFC %q", got, "й")
	}
	if got := Normalize("й"); got != "й" {
		t.Errorf("Normalize changed an already-normalized string: %q", got)
	}
}

func TestBookNormalizeWalksContent(t *testing.T) {
	book := &Book{
		Meta: Metadata{Title: "и\u0306", Authors: []Person{{Last: "и\u0306"}}},
		Bodies: []*Body{{Sections: []*Section{{
			Title: []Block{&Paragraph{Inlines: []Inline{&Text{Value: "и\u0306"}}}},
			Content: []Block{
				&Paragraph{Inlines: []Inline{&Styled{Children: []Inline{&Text{Value: "и\u0306"}}}}},
				&Image{Alt: "и\u0306"},
			},
		}}}},
	}
	book.Normalize()

	if book.Meta.Title != "й" || book.Meta.Authors[0].Last != "й" {
		t.Errorf("metadata not normalized: %q/%q", book.Meta.Title, book.Meta.Authors[0].Last)
	}
	sec := book.Bodies[0].Sections[0]
	if sec.Title[0].(*Paragraph).Inlines[0].(*Text).Value != "й" {
		t.Error("title text not normalized")
	}
	styled := sec.Content[0].(*Paragraph).Inlines[0].(*Styled)
	if styled.Children[0].(*Text).Value != "й" {
		t.Error("styled text not normalized")
	}
	if sec.Content[1].(*Image).Alt != "й" {
		t.Error("image alt not normalized")
	}
}
