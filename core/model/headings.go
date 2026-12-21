package model

import (
	"regexp"
	"strings"
	"unicode"
)

// chapterRe matches a leading chapter/part keyword in Russian or English.
// Go's \b is ASCII-only, so a following whitespace, dot or end is used.
var chapterRe = regexp.MustCompile(`(?i)^(глава|часть|том|книга|пролог|эпилог|приложение|chapter|part|book|prologue|epilogue|appendix)(\s|\.|$)`)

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
	for _, body := range b.Bodies {
		inferHeadings(body.Sections)
	}
	for _, body := range b.Bodies {
		body.Sections = dropPlainTOCs(body.Sections)
	}
}

func inferHeadings(sections []*Section) {
	for _, s := range sections {
		inferSectionHeading(s)
		inferHeadings(s.Children)
	}
}

func inferSectionHeading(s *Section) {
	if s == nil || len(s.Title) > 0 {
		return
	}
	idx := -1
	for i, blk := range s.Content {
		switch blk.(type) {
		case *EmptyLine:
			continue
		case *Paragraph:
			idx = i
		}
		break
	}
	if idx < 0 {
		return
	}
	p := s.Content[idx].(*Paragraph)
	text := InlinesText(p.Inlines)
	if !looksLikeHeading(text) {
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

func looksLikeHeading(text string) bool {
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
	if allDigits(r) && len(r) <= 4 {
		return true
	}
	if chapterRe.MatchString(t) {
		return true
	}
	if isAllCaps(r) {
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
		if !unicode.IsDigit(c) {
			return false
		}
	}
	return true
}

// isAllCaps reports whether r has at least two uppercase letters and no
// lowercase ones; digits, spaces and punctuation are allowed.
func isAllCaps(r []rune) bool {
	upper := 0
	for _, c := range r {
		if unicode.IsLower(c) {
			return false
		}
		if unicode.IsUpper(c) {
			upper++
		}
	}
	return upper >= 2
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
		if !tocHeadingRe.MatchString(blocksText(s.Title)) {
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
			count++
		default:
			return false
		}
	}
	return count >= 3
}

func blocksText(blocks []Block) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if p, ok := b.(*Paragraph); ok {
			if t := InlinesText(p.Inlines); t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
