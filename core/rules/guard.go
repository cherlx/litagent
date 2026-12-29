package rules

import (
	"strings"
	"unicode"
)

// guardedRules lists the rules that may rewrite words. Their output is checked
// per text run so a heuristic edit cannot mangle a larger fragment.
var guardedRules = map[string]bool{
	"dehyph": true,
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
	limit := len(runes) / 60
	if limit < 1 {
		limit = 1
	}
	changed := tokenDistance(bt, at, limit)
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

// tokenDistance returns the token-level edit distance (insert/delete/replace),
// where merging two tokens into one (a line-break hyphenation joined by the
// dehyph rule: "сло-" + "во" → "слово") counts as a single edit. It returns
// limit+1 as soon as the distance is known to exceed limit.
//
// Only a diagonal band of width 2*limit+1 can participate in a path costing at
// most limit edits, so a long paragraph stays O(n*limit) in time and O(n) in
// memory instead of building a full quadratic table.
func tokenDistance(a, b []string, limit int) int {
	if limit < 0 {
		limit = 0
	}
	n, m := len(a), len(b)
	inf := limit + 1
	if n-m > limit || m-n > limit {
		return inf
	}
	get := func(row []int, rowIdx, j int) int {
		if j < 0 || j > m || j < rowIdx-limit || j > rowIdx+limit {
			return inf
		}
		return row[j]
	}

	cur := make([]int, m+1)
	prev := make([]int, m+1)
	prev2 := make([]int, m+1)
	for j := 0; j <= limit && j <= m; j++ {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		lo, hi := 0, m
		if i-limit > lo {
			lo = i - limit
		}
		if i+limit < hi {
			hi = i + limit
		}
		rowMin := inf
		for j := lo; j <= hi; j++ {
			best := inf
			if v := get(prev, i-1, j); v < inf && v+1 < best { // delete
				best = v + 1
			}
			if j > lo { // insert; cells outside the band are inf
				if v := cur[j-1]; v < inf && v+1 < best {
					best = v + 1
				}
			}
			if j > 0 {
				cost := 1
				if a[i-1] == b[j-1] {
					cost = 0
				}
				if v := get(prev, i-1, j-1); v < inf && v+cost < best { // replace / match
					best = v + cost
				}
				// Join: two adjacent tokens become one (dehyph drops the hyphen + space).
				if i >= 2 && joinMatches(a[i-2], a[i-1], b[j-1]) {
					if v := get(prev2, i-2, j-1); v < inf && v+1 < best {
						best = v + 1
					}
				}
			}
			if best > inf {
				best = inf
			}
			cur[j] = best
			if best < rowMin {
				rowMin = best
			}
		}
		if rowMin > limit {
			return inf
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return get(prev, n, m)
}

// joinMatches reports whether two source tokens joined by the dehyph rule
// ("сло-" + "во" → "слово") equal the target token.
func joinMatches(left, right, target string) bool {
	joined := strings.TrimSuffix(left, "-") + right
	return joined == target || left+right == target
}
