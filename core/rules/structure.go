package rules

import (
	"litagent/core/model"
)

const (
	idMissingImages   = "missing-images"
	nameMissingImages = "Ссылки на отсутствующие изображения"
)

// dropMissingImages removes image references whose binary is absent from the
// file (a cover page pointing nowhere, <image> tags without data). Level A:
// the EPUB renderer already skipped them, so the built file is unchanged and
// only the model (preview, cover summary) becomes honest.
func dropMissingImages(b *model.Book) []Finding {
	m := meta{id: idMissingImages, category: "structure", level: ConfA}
	cover := b.Meta.CoverHref
	refs, coverCleared := b.DropMissingImages()

	fs := make([]Finding, 0, len(refs)+1)
	for _, href := range refs {
		fs = append(fs, Finding{RuleID: m.id, Category: m.category, Level: m.level,
			Before: "изображение «" + href + "»", After: "удалено"})
	}
	if coverCleared {
		fs = append(fs, Finding{RuleID: m.id, Category: m.category, Level: m.level,
			Before: "обложка «" + cover + "»", After: "удалена"})
	}
	return fs
}
