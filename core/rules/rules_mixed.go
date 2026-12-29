package rules

// mixedHomoglyphs maps Latin lookalike letters to Cyrillic ones. A candidate
// word is rewritten only when every Latin letter in it is covered here and the
// fully converted word is present in the embedded Russian dictionary.
var mixedHomoglyphs = map[rune]rune{
	'a': 'а', 'c': 'с', 'e': 'е', 'o': 'о', 'p': 'р', 'x': 'х', 'y': 'у', 'k': 'к', 'm': 'м',
	'A': 'А', 'B': 'В', 'C': 'С', 'E': 'Е', 'H': 'Н', 'K': 'К', 'M': 'М', 'O': 'О', 'P': 'Р',
	'T': 'Т', 'X': 'Х',
}

var ruleMixedScript = fnRule(
	"mixed-script", "Латиница вместо кириллицы в слове", "spelling", ConfB, mixedScriptFn,
)

func isCyrLetter(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё'
}

func isLatLetter(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

// mixedScriptFn rewrites whole word tokens that mix Cyrillic and Latin letters
// when replacing the Latin lookalikes yields a known Russian word.
func mixedScriptFn(m meta, s string) (string, []Finding) {
	runes := []rune(s)
	var out []rune
	var fs []Finding
	changed := false

	for i := 0; i < len(runes); {
		if !isCyrLetter(runes[i]) && !isLatLetter(runes[i]) {
			out = append(out, runes[i])
			i++
			continue
		}
		j := i
		hasCyr, hasLat := false, false
		for j < len(runes) && (isCyrLetter(runes[j]) || isLatLetter(runes[j])) {
			if isCyrLetter(runes[j]) {
				hasCyr = true
			} else {
				hasLat = true
			}
			j++
		}
		word := runes[i:j]
		if hasCyr && hasLat {
			conv := make([]rune, len(word))
			ok := true
			for k, r := range word {
				if isLatLetter(r) {
					c, found := mixedHomoglyphs[r]
					if !found {
						ok = false
						break
					}
					conv[k] = c
				} else {
					conv[k] = r
				}
			}
			if ok && dictHas(string(conv)) {
				after := string(conv)
				out = append(out, conv...)
				fs = append(fs, m.find(string(word), after, runeContext(runes, i, j)).
					withAfterContext(runeContextRepl(runes, i, j, after)))
				changed = true
				i = j
				continue
			}
		}
		out = append(out, word...)
		i = j
	}
	if !changed {
		return s, nil
	}
	return string(out), fs
}
