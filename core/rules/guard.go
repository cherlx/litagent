package rules

import "unicode"

// guardedRules lists the rules that may rewrite words. Their output is checked
// per text run so a heuristic edit cannot mangle a larger fragment.
var guardedRules = map[string]bool{
	"dehyph":      true,
	"yo-restore":  true,
	"mixed-alpha": true,
	"ocr-digit":   true,
	"glued-words": true,
}

// guardAccept reports whether replacing before with after keeps the run intact:
//   - length stays within 0.95..1.08 of the original;
//   - the sequence of digits is unchanged;
//   - at most one token per 60 characters differs (min. one);
//   - token similarity is at least 0.85.
//
// Short runs (under 40 characters) are not checked: each edit there is small
// and visible in the UI diff.
func guardAccept(before, after string) bool {
	if before == after {
		return true
	}
	runes := []rune(before)
	if len(runes) < 40 {
		return true
	}
	if len([]rune(after)) == 0 && len(runes) > 0 {
		return false
	}
	if !sameDigits(before, after) {
		return false
	}
	ratio := float64(len([]rune(after))) / float64(len(runes))
	if ratio < 0.95 || ratio > 1.08 {
		return false
	}

	bt, at := tokens(before), tokens(after)
	if len(bt) == 0 {
		return len(at) == 0
	}
	changed := tokenDistance(bt, at)
	limit := len(runes) / 60
	if limit < 1 {
		limit = 1
	}
	if changed > limit {
		return false
	}
	maxLen := len(bt)
	if len(at) > maxLen {
		maxLen = len(at)
	}
	return 1-float64(changed)/float64(maxLen) >= 0.85
}

// sameDigits compares the runs of decimal digits in both strings.
func sameDigits(a, b string) bool {
	return digitRun(a) == digitRun(b)
}

func digitRun(s string) string {
	out := make([]rune, 0, len(s))
	inDigit := false
	for _, r := range s {
		if unicode.IsDigit(r) {
			out = append(out, r)
			inDigit = true
			continue
		}
		if inDigit {
			out = append(out, '|')
			inDigit = false
		}
	}
	if inDigit {
		out = append(out, '|')
	}
	return string(out)
}

// tokens splits on whitespace, keeping punctuation attached.
func tokens(s string) []string {
	var out []string
	start := -1
	for i, r := range s {
		if unicode.IsSpace(r) {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// tokenDistance returns the token-level edit distance (insert/delete/replace).
// Runs are short (a text run, not a chapter), so the quadratic table is fine.
func tokenDistance(a, b []string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min3(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
