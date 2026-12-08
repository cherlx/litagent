package epub

import (
	"fmt"
	"regexp"
	"strings"

	"litagent/core/model"
)

// Issue is a non-fatal problem found in the parsed book, shown before export.
type Issue struct {
	Severity string // "error" blocks export, "warning" is informational
	Message  string
}

// Lint checks the book model for defects that would produce a broken or
// confusing EPUB. It only reports what the model can decide; it is not a
// replacement for epubcheck on the built file.
func Lint(book *model.Book) []Issue {
	l := &lintState{
		ids:            map[string]bool{},
		notes:          map[string]bool{},
		refs:           map[string]bool{},
		noterefTargets: map[string]bool{},
		linkTargets:    map[string]bool{},
		binaries:       map[string]bool{},
		used:           map[string]bool{},
		missing:        map[string]bool{},
	}
	for _, b := range book.Binaries {
		l.binaries[b.ID] = true
	}
	if book.Notes != nil {
		for _, n := range book.Notes.Sections {
			if n.ID != "" {
				l.notes[n.ID] = true
			}
		}
	}

	total := 0
	for _, b := range book.Bodies {
		l.blocks(b.Title)
		l.blocks(b.Epigraph)
		if b.Image != nil {
			l.image(b.Image)
		}
		for _, s := range b.Sections {
			total += l.walkSection(s, true)
		}
	}
	if book.Notes != nil {
		for _, s := range book.Notes.Sections {
			l.walkSection(s, false)
		}
	}

	// Link targets are resolved after the whole book is walked: footnotes may
	// live in files that come much later in reading order.
	for target := range l.noterefTargets {
		if !l.notes[target] && !l.ids[target] {
			l.brokenNoterefs++
		}
	}
	for target := range l.linkTargets {
		if !l.ids[target] {
			l.brokenLinks++
		}
	}

	var issues []Issue
	add := func(sev, format string, args ...any) {
		issues = append(issues, Issue{Severity: sev, Message: fmt.Sprintf(format, args...)})
	}
	if total == 0 {
		add("error", "В книге нет ни одной главы — собирать нечего.")
	}
	if l.untitled > 0 {
		add("warning", "Глав без названия: %d — в оглавлении они будут «Без названия».", l.untitled)
	}
	if l.empty > 0 {
		add("warning", "Пустых глав: %d.", l.empty)
	}
	if l.dupIDs > 0 {
		add("warning", "Повторяющихся id: %d — ссылки могут вести не туда.", l.dupIDs)
	}
	if len(l.missing) > 0 {
		add("warning", "Изображений без файла: %d.", len(l.missing))
	}
	if l.brokenNoterefs > 0 {
		add("warning", "Сносок без цели: %d.", l.brokenNoterefs)
	}
	if l.brokenLinks > 0 {
		add("warning", "Внутренних ссылок в никуда: %d.", l.brokenLinks)
	}
	if orphan := l.orphanNotes(); orphan > 0 {
		add("warning", "Сносок без ссылок в тексте: %d.", orphan)
	}
	if unused := l.unusedImages(book.Meta.CoverHref); unused > 0 {
		add("warning", "Неиспользуемых изображений: %d.", unused)
	}
	if book.Meta.CoverHref != "" && !l.binaries[book.Meta.CoverHref] {
		add("warning", "Обложка %q не найдена среди изображений — в сборку не попадёт.", book.Meta.CoverHref)
	}
	if book.Meta.ISBN != "" && !validISBN(book.Meta.ISBN) {
		add("warning", "ISBN %q выглядит некорректно — проверьте значение.", book.Meta.ISBN)
	}
	return issues
}

type lintState struct {
	ids, notes, refs    map[string]bool
	noterefTargets      map[string]bool
	linkTargets         map[string]bool
	binaries, used      map[string]bool
	missing             map[string]bool
	untitled, empty     int
	dupIDs, brokenLinks int
	brokenNoterefs      int
}

func (l *lintState) id(id string) {
	if id == "" {
		return
	}
	if l.ids[id] {
		l.dupIDs++
	}
	l.ids[id] = true
}

// image records an image reference as used and flags a missing binary.
func (l *lintState) image(img *model.Image) {
	l.used[img.Href] = true
	if !l.binaries[img.Href] {
		l.missing[img.Href] = true
	}
}

// walkSection records one section and its subtree, returning the number of
// sections visited.
func (l *lintState) walkSection(s *model.Section, top bool) int {
	total := 1
	l.id(s.ID)
	if top && len(s.Title) == 0 && len(s.Content) > 0 {
		l.untitled++
	}
	if len(s.Title) > 0 && len(s.Content) == 0 && len(s.Children) == 0 && s.Image == nil {
		l.empty++
	}
	l.blocks(s.Title)
	for _, ep := range s.Epigraphs {
		l.blocks(ep)
	}
	l.blocks(s.Annotation)
	if s.Image != nil {
		l.image(s.Image)
	}
	l.blocks(s.Content)
	for _, c := range s.Children {
		total += l.walkSection(c, false)
	}
	return total
}

func (l *lintState) blocks(bs []model.Block) {
	for _, b := range bs {
		switch n := b.(type) {
		case *model.Paragraph:
			l.id(n.ID)
			l.inlines(n.Inlines)
		case *model.Subtitle:
			l.inlines(n.Inlines)
		case *model.TextAuthor:
			l.inlines(n.Inlines)
		case *model.Cite:
			l.blocks(n.Content)
		case *model.Epigraph:
			l.blocks(n.Content)
			l.inlines(n.TextAuthor)
		case *model.Annotation:
			l.blocks(n.Content)
		case *model.Poem:
			l.blocks(n.Title)
			l.blocks(n.Epigraph)
			for _, st := range n.Stanzas {
				l.blocks(st.Title)
				l.inlines(st.Subtitle)
				for _, v := range st.Verses {
					l.inlines(v)
				}
			}
			l.inlines(n.TextAuthor)
		case *model.Table:
			for _, row := range n.Rows {
				for _, cell := range row.Cells {
					l.inlines(cell.Inlines)
				}
			}
		case *model.Image:
			l.image(n)
		}
	}
}

func (l *lintState) inlines(xs []model.Inline) {
	for _, x := range xs {
		switch n := x.(type) {
		case *model.Link:
			if n.Note {
				if target := strings.TrimPrefix(n.Href, "#"); target != "" {
					l.refs[target] = true
					l.noterefTargets[target] = true
				}
			} else if strings.HasPrefix(n.Href, "#") {
				l.linkTargets[strings.TrimPrefix(n.Href, "#")] = true
			}
			l.inlines(n.Children)
		case *model.InlineImage:
			l.used[n.Href] = true
			if !l.binaries[n.Href] {
				l.missing[n.Href] = true
			}
		case *model.Styled:
			l.inlines(n.Children)
		}
	}
}

// orphanNotes counts footnotes that no noteref points at.
func (l *lintState) orphanNotes() int {
	n := 0
	for id := range l.notes {
		if !l.refs[id] {
			n++
		}
	}
	return n
}

// unusedImages counts image binaries that no block or inline references.
func (l *lintState) unusedImages(cover string) int {
	n := 0
	for id := range l.binaries {
		if id == cover {
			continue
		}
		if !l.used[id] {
			n++
		}
	}
	return n
}

var isbnCleanRe = regexp.MustCompile(`[^0-9Xx]`)

func validISBN(s string) bool {
	clean := strings.ToUpper(isbnCleanRe.ReplaceAllString(s, ""))
	return len(clean) == 10 || len(clean) == 13
}
