package rules

import (
	"strings"
	"unicode"

	"litagent/core/model"
)

// Language profiles. LangUniversal applies only language-neutral rules.
const (
	LangRU        = "ru"
	LangEN        = "en"
	LangUniversal = "universal"
)

// englishStopWords are frequent English function words used to distinguish
// English from other Latin-script languages when metadata has no language.
var englishStopWords = map[string]bool{
	"the": true, "and": true, "of": true, "to": true, "is": true,
	"that": true, "in": true, "it": true, "you": true, "was": true,
	"for": true, "on": true, "with": true, "as": true, "this": true,
}

// DetectLang picks the typography profile for a book and resolves a missing
// metadata language when text statistics clearly identify Russian or English:
// ru → LangRU, en → LangEN, any other declared language or unclear text →
// LangUniversal.
func DetectLang(b *model.Book) string {
	if b == nil {
		return LangUniversal
	}
	raw := strings.ToLower(strings.TrimSpace(b.Meta.Lang))
	tag := raw
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	switch tag {
	case LangRU:
		return LangRU
	case LangEN:
		return LangEN
	case "", "und":
		// missing language: detect from text below
	default:
		return LangUniversal
	}

	cyr, lat, stop, words := scriptStats(b)
	if cyr > lat {
		b.Meta.Lang = LangRU
		return LangRU
	}
	if lat > cyr && stop >= 3 && float64(stop)/float64(words) >= 0.05 {
		b.Meta.Lang = LangEN
		return LangEN
	}
	return LangUniversal
}

func scriptStats(b *model.Book) (cyr, lat, stop, words int) {
	walkBook(b, func(inlines []model.Inline, _ string) {
		var rec func([]model.Inline)
		rec = func(xs []model.Inline) {
			for _, x := range xs {
				switch n := x.(type) {
				case *model.Text:
					c, l, st, w := countTextScript(n.Value)
					cyr += c
					lat += l
					stop += st
					words += w
				case *model.Styled:
					rec(n.Children)
				case *model.Link:
					rec(n.Children)
				}
			}
		}
		rec(inlines)
	})
	return
}

func countTextScript(s string) (cyr, lat, stop, words int) {
	var word []rune
	flush := func() {
		if len(word) == 0 {
			return
		}
		words++
		if englishStopWords[strings.ToLower(string(word))] {
			stop++
		}
		word = word[:0]
	}
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Cyrillic, r):
			cyr++
			flush()
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			lat++
			word = append(word, r)
		default:
			flush()
		}
	}
	flush()
	return
}
