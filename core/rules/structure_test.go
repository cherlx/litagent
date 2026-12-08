package rules

import (
	"testing"

	"litagent/core/model"
)

// missingImageBook has one real image, one missing block image and a cover
// that points nowhere.
func missingImageBook() *model.Book {
	return &model.Book{
		Meta:     model.Metadata{CoverHref: "gone-cover.png"},
		Binaries: []model.Binary{{ID: "ok.png", ContentType: "image/png"}},
		Bodies: []*model.Body{{Sections: []*model.Section{{
			ID:    "ch1",
			Title: []model.Block{&model.Paragraph{Inlines: []model.Inline{&model.Text{Value: "Глава"}}}},
			Content: []model.Block{
				&model.Image{Href: "ok.png"},
				&model.Image{Href: "gone.png"},
			},
		}}}},
	}
}

func TestMissingImagesRuleApplies(t *testing.T) {
	b := missingImageBook()
	fs := DefaultEngine().Run(b)

	var found *Finding
	n := 0
	for i := range fs {
		if fs[i].RuleID == "missing-images" {
			n++
			found = &fs[i]
		}
	}
	if n != 2 {
		t.Fatalf("missing-images findings = %d, want 2 (image + cover): %+v", n, fs)
	}
	if found.Level != ConfA {
		t.Errorf("level = %v, want A", found.Level)
	}
	if got := b.Bodies[0].Sections[0].Content; len(got) != 1 {
		t.Errorf("missing image not removed: %d blocks left", len(got))
	}
	if b.Meta.CoverHref != "" {
		t.Errorf("cover not cleared: %q", b.Meta.CoverHref)
	}
}

func TestMissingImagesRuleCanBeDisabled(t *testing.T) {
	b := missingImageBook()
	eng := NewEngineFor(func(id string) bool { return id != "missing-images" })
	if fs := eng.Run(b); len(fs) != 0 {
		t.Fatalf("disabled rule reported findings: %+v", fs)
	}
	if got := b.Bodies[0].Sections[0].Content; len(got) != 2 {
		t.Errorf("disabled rule changed the book: %d blocks left", len(got))
	}
	if b.Meta.CoverHref != "gone-cover.png" {
		t.Errorf("disabled rule cleared the cover: %q", b.Meta.CoverHref)
	}
}

func TestMissingImagesInCatalog(t *testing.T) {
	for _, m := range Catalog() {
		if m.ID == "missing-images" {
			if m.Level != ConfA {
				t.Errorf("catalog level = %v, want A", m.Level)
			}
			return
		}
	}
	t.Error("missing-images not in the catalog")
}
