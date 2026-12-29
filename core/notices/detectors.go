package notices

import (
	"strings"
	"unicode"

	"litagent/core/rules"
)

const (
	contextWindow = 28
	// endChars are the characters that may legitimately end a paragraph
	// (same set as hp scan.py END_CHARS).
	endChars = ".!?…»”\")]"
	// splitStartChars are punctuation marks that look like the continuation of
	// a broken paragraph when they open the next paragraph.
	splitStartChars = ",;:!?)]»"
	// minUnknownWordRunes is the calibration result: the embedded dictionary
	// has no single-letter words (и, в, с, я, …), which produced ~93% of all
	// unknown_word hits on real books. Shorter words are skipped.
	minUnknownWordRunes = 4
)

func isCyrRune(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё'
}

func isLowerCyr(r rune) bool { return (r >= 'а' && r <= 'я') || r == 'ё' }
func isUpperCyr(r rune) bool { return (r >= 'А' && r <= 'Я') || r == 'Ё' }

func isLatinRune(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

func isWordLetter(r rune) bool { return isCyrRune(r) || isLatinRune(r) }

// contextAt returns up to contextWindow runes on each side of [start,end) with
// the span wrapped in ⟦…⟧ (rune indices).
func contextAt(runes []rune, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(runes) {
		end = len(runes)
	}
	if start > end {
		start = end
	}
	lo := start - contextWindow
	if lo < 0 {
		lo = 0
	}
	hi := end + contextWindow
	if hi > len(runes) {
		hi = len(runes)
	}
	return string(runes[lo:start]) + "⟦" + string(runes[start:end]) + "⟧" + string(runes[end:hi])
}

func trimBounds(runes []rune) (int, int) {
	i := 0
	for i < len(runes) && unicode.IsSpace(runes[i]) {
		i++
	}
	j := len(runes)
	for j > i && unicode.IsSpace(runes[j-1]) {
		j--
	}
	return i, j
}

func clipped(text string) string {
	r := []rune(text)
	if len(r) <= 120 {
		return text
	}
	return string(r[:120]) + "…"
}

func (s *scanner) add(kind, sec, context, hit, message string, count int) {
	s.notices = append(s.notices, Notice{
		Kind:    kind,
		Section: sec,
		Context: context,
		Hit:     hit,
		Message: message,
		Count:   count,
	})
}

func (s *scanner) scanParagraph(text, sec string) {
	r := []rune(text)
	s.detectMixedScript(r, sec)
	s.detectUnknownWords(r, sec)
	s.detectRepeatWords(r, sec)
	s.detectUnbalanced(text, sec)
	s.detectLowerStart(r, sec)
	s.detectNoEnd(r, sec)
	s.detectGluedCaps(r, sec)
	s.detectPunctGlitch(r, sec)
	s.detectSingleLatin(r, sec)
	s.detectLatinRun(r, sec)
}

// --- detectors -------------------------------------------------------------

// mixed_script: a whole word token containing both Cyrillic and Latin letters.
func (s *scanner) detectMixedScript(runes []rune, sec string) {
	for i := 0; i < len(runes); {
		if !isWordLetter(runes[i]) {
			i++
			continue
		}
		j := i
		cyr, lat := false, false
		for j < len(runes) && isWordLetter(runes[j]) {
			if isCyrRune(runes[j]) {
				cyr = true
			} else {
				lat = true
			}
			j++
		}
		if cyr && lat {
			s.add("mixed_script", sec, contextAt(runes, i, j), string(runes[i:j]),
				"В слове смешаны кириллица и латиница", 1)
		}
		i = j
	}
}

// unknown_word: a whole lowercase Russian word (or hyphenated compound) with at
// least one part missing from the embedded dictionary. Grouped by normalized
// word (ё=е), with the count of all occurrences and the first context.
func (s *scanner) detectUnknownWords(runes []rune, sec string) {
	n := len(runes)
	for i := 0; i < n; {
		if !isLowerCyr(runes[i]) {
			i++
			continue
		}
		// Do not start inside a larger word (e.g. the lowercase tail of "Привет").
		if i > 0 && isWordLetter(runes[i-1]) {
			i++
			continue
		}
		j := i
		for j < n && isLowerCyr(runes[j]) {
			j++
		}
		for j+1 < n && runes[j] == '-' && isLowerCyr(runes[j+1]) {
			j++
			for j < n && isLowerCyr(runes[j]) {
				j++
			}
		}
		// Do not match a prefix of a larger word ending in uppercase/Latin.
		if j < n && isWordLetter(runes[j]) {
			i = j
			continue
		}
		if j-i < minUnknownWordRunes {
			i = j
			continue
		}
		word := string(runes[i:j])
		unknown := false
		for _, part := range strings.Split(word, "-") {
			if part != "" && !rules.KnownRuWord(part) {
				unknown = true
				break
			}
		}
		if unknown {
			key := strings.ReplaceAll(strings.ToLower(word), "ё", "е")
			if idx, ok := s.unknown[key]; ok {
				s.notices[idx].Count++
			} else {
				s.unknown[key] = len(s.notices)
				s.add("unknown_word", sec, contextAt(runes, i, j), word,
					"Слова нет в словаре: "+word, 1)
			}
		}
		i = j
	}
}

// repeat_word: two or more identical words (length >= 2 letters) in a row,
// optionally through an opening quote/bracket, case-insensitive.
func (s *scanner) detectRepeatWords(runes []rune, sec string) {
	n := len(runes)
	for i := 0; i < n; {
		if !isWordLetter(runes[i]) {
			i++
			continue
		}
		j := i
		for j < n && isWordLetter(runes[j]) {
			j++
		}
		if j-i >= 2 && (j >= n || runes[j] != '-') {
			end := j
			repeats := 0
			for {
				k := end
				for k < n && unicode.IsSpace(runes[k]) {
					k++
				}
				if k == end {
					break
				}
				if k < n && strings.ContainsRune("«\"„(", runes[k]) {
					k++
				}
				l := k
				for l < n && isWordLetter(runes[l]) {
					l++
				}
				if l-k >= 2 && strings.EqualFold(string(runes[k:l]), string(runes[i:j])) &&
					(l >= n || runes[l] != '-') {
					repeats++
					end = l
					continue
				}
				break
			}
			if repeats > 0 {
				s.add("repeat_word", sec, contextAt(runes, i, end), string(runes[i:end]),
					"Повтор слова подряд", 1)
				i = end
				continue
			}
		}
		i = j
	}
}

// unbalanced: mismatched quote/bracket counts within a paragraph.
func (s *scanner) detectUnbalanced(text, sec string) {
	pairs := []struct {
		name  string
		open  rune
		close rune
	}{
		{"guillemet", '«', '»'},
		{"german", '„', '“'},
		{"paren", '(', ')'},
		{"bracket", '[', ']'},
	}
	var bad []string
	for _, p := range pairs {
		a, b := strings.Count(text, string(p.open)), strings.Count(text, string(p.close))
		if a != b {
			bad = append(bad, p.name+" "+itoa(a)+"/"+itoa(b))
		}
	}
	if len(bad) > 0 {
		s.add("unbalanced", sec, clipped(text), "", "Несбалансированные пары: "+strings.Join(bad, ", "), 1)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// lower_start: the first non-space rune of the paragraph is a lowercase letter.
func (s *scanner) detectLowerStart(runes []rune, sec string) {
	i, j := trimBounds(runes)
	if i >= j {
		return
	}
	if unicode.IsLower(runes[i]) {
		s.add("lower_start", sec, contextAt(runes, i, i+1), string(runes[i]),
			"Абзац начинается со строчной буквы", 1)
	}
}

// no_end: the paragraph does not end with terminal punctuation or a closing
// quote/bracket.
func (s *scanner) detectNoEnd(runes []rune, sec string) {
	i, j := trimBounds(runes)
	if i >= j {
		return
	}
	last := runes[j-1]
	if !strings.ContainsRune(endChars, last) {
		s.add("no_end", sec, contextAt(runes, j-1, j), string(last),
			"Абзац не заканчивается знаком препинания или закрывающей кавычкой/скобкой", 1)
	}
}

// glued_caps: a lowercase Cyrillic letter immediately followed by an uppercase
// Cyrillic letter inside a word.
func (s *scanner) detectGluedCaps(runes []rune, sec string) {
	for i := 0; i+1 < len(runes); i++ {
		if isLowerCyr(runes[i]) && isUpperCyr(runes[i+1]) {
			s.add("glued_caps", sec, contextAt(runes, i, i+2), string(runes[i:i+2]),
				"Похоже, слиплись слова с заглавной буквой", 1)
		}
	}
}

// punct_glitch: incompatible punctuation marks next to each other.
func (s *scanner) detectPunctGlitch(runes []rune, sec string) {
	for i := 0; i+1 < len(runes); i++ {
		a, b := runes[i], runes[i+1]
		match := (strings.ContainsRune(",;:", a) && strings.ContainsRune(".;:!?", b)) ||
			(strings.ContainsRune(".;!?", a) && strings.ContainsRune(",;:", b))
		if match {
			s.add("punct_glitch", sec, contextAt(runes, i, i+2), string(runes[i:i+2]),
				"Сбой пунктуации: рядом стоят несовместимые знаки", 1)
		}
	}
}

func isLatinNeighbor(r rune) bool {
	return isLatinRune(r) || r == '\'' || r == '’' || r == '.' || r == ':'
}

// single_latin: an isolated Latin letter (not part of a Latin word or an
// abbreviation such as P.S. or O'Neil).
func (s *scanner) detectSingleLatin(runes []rune, sec string) {
	for i, r := range runes {
		if !isLatinRune(r) {
			continue
		}
		prev := i > 0 && isLatinNeighbor(runes[i-1])
		next := i+1 < len(runes) && isLatinNeighbor(runes[i+1])
		if !prev && !next {
			s.add("single_latin", sec, contextAt(runes, i, i+1), string(r),
				"Одиночная латинская буква", 1)
		}
	}
}

// latin_run: a run of two or more Latin characters (spaces, apostrophes and
// hyphens inside the run are kept, as in hp scan.py LATIN_RUN).
func (s *scanner) detectLatinRun(runes []rune, sec string) {
	n := len(runes)
	for i := 0; i < n; {
		if !isLatinRune(runes[i]) {
			i++
			continue
		}
		j := i + 1
		for j < n && (isLatinRune(runes[j]) || runes[j] == '\'' || runes[j] == '-' || runes[j] == ' ') {
			j++
		}
		end := j
		for end > i && runes[end-1] == ' ' {
			end--
		}
		if end-i >= 2 {
			s.add("latin_run", sec, contextAt(runes, i, end), string(runes[i:end]),
				"Латинская вставка", 1)
		}
		i = j
	}
}

// detectSplitPara reports a likely broken paragraph: the previous paragraph has
// no terminal punctuation and the next one starts with a lowercase letter or
// with a continuation sign. The notice is attached to the previous paragraph.
func detectSplitPara(prev, next, sec string) (Notice, bool) {
	pr := []rune(strings.TrimSpace(prev))
	nr := []rune(strings.TrimSpace(next))
	if len(pr) == 0 || len(nr) == 0 {
		return Notice{}, false
	}
	last := pr[len(pr)-1]
	if strings.ContainsRune(endChars, last) {
		return Notice{}, false
	}
	first := nr[0]
	if !(unicode.IsLower(first) || strings.ContainsRune(splitStartChars, first)) {
		return Notice{}, false
	}
	start := next
	if len(nr) > 60 {
		start = string(nr[:60]) + "…"
	}
	return Notice{
		Kind:    "split_para",
		Section: sec,
		Context: contextAt(pr, len(pr)-1, len(pr)),
		Hit:     string(last),
		Message: "Похоже, абзац разорван; следующий начинается: «" + start + "»",
		Count:   1,
	}, true
}
