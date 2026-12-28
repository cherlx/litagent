package rules

import (
	"unicode"

	"litagent/core/model"
)

// English quotation marks: outer “…”, nested ‘…’. Existing curly quotes update
// nesting depth; apostrophes inside words (don’t) do not.
const (
	lsquo = '‘' // U+2018 inner open
	rsquo = '’' // U+2019 inner close / apostrophe
)

var ruleQuotesEn = containerRule{
	id: "quotes-en", name: "Английские кавычки “…”", category: "typography", level: ConfB,
	apply: func(inlines []model.Inline) []Finding {
		st := &quoteStateEn{}
		m := meta{id: "quotes-en", category: "typography", level: ConfB}
		var all []Finding
		var rec func([]model.Inline)
		rec = func(xs []model.Inline) {
			for _, x := range xs {
				switch n := x.(type) {
				case *model.Text:
					ns, fs := st.process(m, n.Value)
					all = append(all, fs...)
					n.Value = ns
				case *model.Styled:
					rec(n.Children)
				case *model.Link:
					rec(n.Children)
				}
			}
		}
		rec(inlines)
		return all
	},
}

type quoteStateEn struct {
	depth int
	prev  rune
}

func (st *quoteStateEn) process(m meta, s string) (string, []Finding) {
	runes := []rune(s)
	// fixed mirrors the text with the replacements made so far (see quotes.go).
	fixed := make([]rune, len(runes))
	copy(fixed, runes)
	out := make([]rune, 0, len(runes))
	var fs []Finding
	for i, r := range runes {
		var prev, next rune
		if i > 0 {
			prev = runes[i-1]
		}
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		repl, changed := st.convert(r, prev, next)
		if changed {
			f := m.find(string(r), string(repl), runeContext(runes, i, i+1))
			fixed[i] = repl
			fs = append(fs, f.withAfterContext(runeContextRepl(fixed, i, i+1, string(repl))))
		}
		out = append(out, repl)
		st.prev = repl
	}
	return string(out), fs
}

func (st *quoteStateEn) convert(r, prev, next rune) (rune, bool) {
	switch r {
	case '"':
		if st.isOpening() {
			glyph := ldquo
			if st.depth%2 == 1 {
				glyph = lsquo
			}
			st.depth++
			return glyph, true
		}
		glyph := rdquo
		if st.depth > 0 && st.depth%2 == 0 {
			glyph = rsquo
		}
		if st.depth > 0 {
			st.depth--
		}
		return glyph, true
	case ldquo, lsquo:
		st.depth++
		return r, false
	case rdquo:
		if st.depth > 0 {
			st.depth--
		}
		return r, false
	case rsquo:
		// An apostrophe inside a word does not open or close a quote.
		if unicode.IsLetter(prev) && unicode.IsLetter(next) {
			return r, false
		}
		if st.depth > 0 {
			st.depth--
		}
		return r, false
	default:
		return r, false
	}
}

func (st *quoteStateEn) isOpening() bool {
	if st.prev == 0 || unicode.IsSpace(st.prev) {
		return true
	}
	switch st.prev {
	case '(', '[', '{', '<', ldquo, lsquo, '—', '–', '-', '/', '*':
		return true
	}
	return false
}

// sp-after-close-en: a missing space after a closing double quote or bracket
// glued to a following Latin letter (“Hi!”she → “Hi!” she, (text)word → (text) word).
// ’ is deliberately excluded: it is the apostrophe in contractions (don’t).
var ruleSpAfterCloseEn = reRule(
	"sp-after-close-en", "Нет пробела после ” / )", "spacing", ConfB,
	`([)”])(\p{Latin})`, func(g []string) string { return g[1] + " " + g[2] },
)

// nbsp-honorific-en: a non-breaking space after common English titles
// (Mr. Smith, Dr. Jones, St. Paul) so they never end a line alone.
var ruleNbspHonorificEn = reRule(
	"nbsp-honorific-en", "Неразрывный пробел после титула (Mr., Dr.)", "typography", ConfB,
	`\b(Mr|Mrs|Ms|Dr|Prof|St|Mt)\.[ \x{00A0}]+`, func(g []string) string { return g[1] + "." + nbsp },
)
