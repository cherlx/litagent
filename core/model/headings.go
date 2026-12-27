package model

import (
	"regexp"
	"strings"
)

// chapterRe matches a leading chapter/part keyword in Russian or English.
// Go's \b is ASCII-only, so a following whitespace, dot or end is used.
var chapterRe = regexp.MustCompile(`(?i)^(глава|часть|том|книга|пролог|эпилог|приложение|chapter|part|book|prologue|epilogue|appendix)(\s|\.|$)`)

// IsChapterLabel reports whether text is a standalone chapter/part label such
// as "Chapter 1" or "Глава 2" (not a sentence that merely starts with one).
func IsChapterLabel(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" || len([]rune(t)) > 40 || !chapterRe.MatchString(t) {
		return false
	}
	r := []rune(t)
	return !strings.ContainsRune(".,;:!?…", r[len(r)-1])
}

// tocHeadingRe matches the visible heading of a plain-text table of contents.
var tocHeadingRe = regexp.MustCompile(`(?i)^(table of contents|contents|оглавление|содержание)$`)

// knownHeadings are short standalone section labels common in front/back
// matter that are not all-caps and have no chapter keyword.
var knownHeadings = map[string]bool{
	"copyright":           true,
	"dedication":          true,
	"acknowledgements":    true,
	"acknowledgments":     true,
	"about the author":    true,
	"about the publisher": true,
	"table of contents":   true,
	"contents":            true,
	"title page":          true,
	"epigraph":            true,
	"prologue":            true,
	"epilogue":            true,
	"foreword":            true,
	"preface":             true,
	"introduction":        true,
	"afterword":           true,
	"appendix":            true,
	"notes":               true,
	"index":               true,
	"об авторе":           true,
	"благодарности":       true,
	"аннотация":           true,
	"содержание":          true,
	"оглавление":          true,
	"от автора":           true,
	"предисловие":         true,
	"введение":            true,
	"примечания":          true,
}

// PrepareHeadings improves navigation for books whose sections have no explicit
// <title>: a leading short heading-like paragraph is promoted to the section
// title, and duplicate plain-text "Table of Contents" pages are dropped because
// the generated EPUB navigation document already provides a clickable TOC.
func PrepareHeadings(b *Book) {
	if b == nil {
		return
	}
	numeric := numericSequenceSections(b)
	for _, body := range b.Bodies {
		inferHeadings(body.Sections, numeric)
	}
	for _, body := range b.Bodies {
		body.Sections = dropPlainTOCs(body.Sections)
	}
}

// numericSequenceSections returns the untitled sections whose first paragraph is
// a bare chapter number and that belong to a consecutive run (n, n+1, ...) of
// at least two numbers. An isolated number or a stray year is left alone.
func numericSequenceSections(b *Book) map[*Section]bool {
	type candidate struct {
		s *Section
		n int
	}
	var cands []candidate
	var walk func([]*Section)
	walk = func(sections []*Section) {
		for _, s := range sections {
			if s == nil {
				continue
			}
			if idx := headingCandidateIndex(s); idx >= 0 {
				if p, ok := s.Content[idx].(*Paragraph); ok {
					if n, ok := bareNumber(InlinesText(p.Inlines)); ok {
						cands = append(cands, candidate{s: s, n: n})
					}
				}
			}
			walk(s.Children)
		}
	}
	for _, body := range b.Bodies {
		walk(body.Sections)
	}
	out := make(map[*Section]bool)
	for i := 0; i < len(cands); {
		j := i + 1
		for j < len(cands) && cands[j].n == cands[j-1].n+1 {
			j++
		}
		if j-i >= 2 {
			for k := i; k < j; k++ {
				out[cands[k].s] = true
			}
		}
		i = j
	}
	return out
}

func bareNumber(text string) (int, bool) {
	t := strings.TrimSpace(text)
	r := []rune(t)
	if len(r) == 0 || len(r) > 4 || !allDigits(r) {
		return 0, false
	}
	n := 0
	for _, c := range r {
		n = n*10 + int(c-'0')
	}
	return n, true
}

func inferHeadings(sections []*Section, numeric map[*Section]bool) {
	for _, s := range sections {
		inferSectionHeading(s, numeric)
		inferHeadings(s.Children, numeric)
	}
}

// headingCandidateIndex returns the index of the first non-empty block if it is
// a paragraph; anything else (image, poem, table, ...) means the section does
// not start with a heading-like paragraph.
func headingCandidateIndex(s *Section) int {
	if s == nil || len(s.Title) > 0 {
		return -1
	}
	for i, blk := range s.Content {
		switch blk.(type) {
		case *EmptyLine:
			continue
		case *Paragraph:
			return i
		}
		return -1
	}
	return -1
}

func inferSectionHeading(s *Section, numeric map[*Section]bool) {
	idx := headingCandidateIndex(s)
	if idx < 0 {
		return
	}
	p := s.Content[idx].(*Paragraph)
	text := InlinesText(p.Inlines)
	if !looksLikeHeading(text, numeric[s]) {
		return
	}
	s.Title = append(s.Title, p)
	s.Content = s.Content[idx+1:]
}

// InlinesText returns the plain text of inline nodes.
func InlinesText(in []Inline) string {
	var sb strings.Builder
	var walk func([]Inline)
	walk = func(xs []Inline) {
		for _, x := range xs {
			switch n := x.(type) {
			case *Text:
				sb.WriteString(n.Value)
			case *Styled:
				walk(n.Children)
			case *Link:
				walk(n.Children)
			}
		}
	}
	walk(in)
	return strings.TrimSpace(sb.String())
}

func looksLikeHeading(text string, numeric bool) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	r := []rune(t)
	if len(r) > 60 {
		return false
	}
	if strings.ContainsRune(".,;:!?…", r[len(r)-1]) {
		return false
	}
	if strings.ContainsAny(t, `"'«»“”„‘’`) {
		return false
	}
	if numeric {
		return true
	}
	if chapterRe.MatchString(t) {
		return true
	}
	norm := strings.ToLower(t)
	if knownHeadings[norm] {
		return true
	}
	if strings.HasPrefix(norm, "praise for ") || strings.HasPrefix(norm, "отзывы о книге") {
		return true
	}
	return false
}

func allDigits(r []rune) bool {
	if len(r) == 0 {
		return false
	}
	for _, c := range r {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func dropPlainTOCs(sections []*Section) []*Section {
	out := sections[:0]
	for _, s := range sections {
		s.Children = dropPlainTOCs(s.Children)
		if isPlainTOCSection(s) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func isPlainTOCSection(s *Section) bool {
	if s == nil || len(s.Children) > 0 || len(s.Epigraphs) > 0 || len(s.Annotation) > 0 || s.Image != nil {
		return false
	}
	var entries []Block
	if len(s.Title) > 0 {
		if !tocHeadingRe.MatchString(BlocksText(s.Title)) {
			return false
		}
		entries = s.Content
	} else {
		if len(s.Content) == 0 {
			return false
		}
		p, ok := s.Content[0].(*Paragraph)
		if !ok || !tocHeadingRe.MatchString(InlinesText(p.Inlines)) {
			return false
		}
		entries = s.Content[1:]
	}
	count := 0
	for _, blk := range entries {
		switch n := blk.(type) {
		case *EmptyLine:
			continue
		case *Paragraph:
			t := InlinesText(n.Inlines)
			if t == "" {
				continue
			}
			if len([]rune(t)) > 100 {
				return false
			}
			if inlinesHaveLink(n.Inlines) {
				return false
			}
			count++
		default:
			return false
		}
	}
	return count >= 3
}

func inlinesHaveLink(in []Inline) bool {
	for _, x := range in {
		switch n := x.(type) {
		case *Link:
			return true
		case *Styled:
			if inlinesHaveLink(n.Children) {
				return true
			}
		}
	}
	return false
}

// BlocksText flattens heading-like blocks (paragraphs and subtitles) into a
// single plain-text label.
func BlocksText(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		switch n := b.(type) {
		case *Paragraph:
			if t := InlinesText(n.Inlines); t != "" {
				parts = append(parts, t)
			}
		case *Subtitle:
			if t := InlinesText(n.Inlines); t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
