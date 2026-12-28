package rules

import (
	"regexp"
	"strings"
)

// dehyph: a word split by a hyphen + whitespace (a line-break artefact). Gated
// by the embedded dictionary: if the joined form is a known Russian word it is
// auto-joined. Otherwise the pair is left untouched — an unknown join may be a
// real compound rather than a line break, and guessing there does more harm
// than good. A hyphen with NO following space (что-то, из-за) is a real
// compound and is never matched.
var dehyphRe = regexp.MustCompile(`(\p{L}+)-[ \t\r\n]+(\p{Ll}[\p{L}]*)`)

// suspendedHyphenRight are coordinating conjunctions that, following a "word- ",
// mark a *suspended* (hanging) hyphen — "трёх- и четырёхэтажный", "радио- и
// телепередачи" — where the hyphen stands for an omitted shared part. This is
// correct typography, not a line-break artefact, so such pairs are left intact.
var suspendedHyphenRight = map[string]bool{
	"и": true, "или": true, "либо": true, "ни": true, "да": true, "а": true, "но": true,
}

var ruleDehyph = fnRule(
	"dehyph", "Склейка переноса слова", "ocr", ConfB, dehyphFn,
)

func dehyphFn(m meta, s string) (string, []Finding) {
	locs := dehyphRe.FindAllStringSubmatchIndex(s, -1)
	if locs == nil {
		return s, nil
	}
	var b strings.Builder
	var fs []Finding
	last := 0
	for _, loc := range locs {
		ms, me := loc[0], loc[1]
		left := s[loc[2]:loc[3]]
		right := s[loc[4]:loc[5]]
		match := s[ms:me]
		joined := left + right
		b.WriteString(s[last:ms])
		if suspendedHyphenRight[strings.ToLower(right)] || !dictHas(joined) {
			// Suspended hyphen or an unknown join: keep the text as-is.
			b.WriteString(match)
			last = me
			continue
		}
		b.WriteString(joined)
		fs = append(fs, Finding{RuleID: m.id, Category: m.category, Level: ConfB,
			Before: match, After: joined, Context: contextAround(s, ms, me)}.
			withAfterContext(contextAroundRepl(s, ms, me, joined)))
		last = me
	}
	b.WriteString(s[last:])
	return b.String(), fs
}
