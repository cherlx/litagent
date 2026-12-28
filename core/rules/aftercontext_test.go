package rules

import (
	"strings"
	"testing"
)

// acSplit extracts the single marked span ⟦…⟧ from a finding snippet.
func acSplit(t *testing.T, s string) (pre, mid, post string) {
	t.Helper()
	if strings.Count(s, "⟦") != 1 || strings.Count(s, "⟧") != 1 {
		t.Fatalf("expected exactly one marked span, got %q", s)
	}
	a := strings.Index(s, "⟦")
	b := strings.Index(s, "⟧")
	if a > b {
		t.Fatalf("malformed markers in %q", s)
	}
	return s[:a], s[a+len("⟦") : b], s[b+len("⟧"):]
}

func acStrip(s string) string {
	return strings.NewReplacer("⟦", "", "⟧", "").Replace(s)
}

func acFinding(t *testing.T, fs []Finding, ruleID string) []Finding {
	t.Helper()
	var out []Finding
	for _, f := range fs {
		if f.RuleID == ruleID {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no finding for rule %s in %+v", ruleID, fs)
	}
	return out
}

// Every windowed rule must provide AfterContext: the same snippet as Context
// with the replacement applied and the changed span marked.
func TestAfterContextWindowedRules(t *testing.T) {
	cases := []struct {
		name, in, rule, wantAfter string
	}{
		{"sp-ws", "Над рекой  стоял туман.", "sp-ws", "Над рекой стоял туман."},
		{"ell-dots", "Он думал... и молчал.", "ell-dots", "Он думал… и молчал."},
		{"nbsp-prep", "в лесу родилась", "nbsp-prep", "в" + nbsp + "лесу родилась"},
		{"nbsp-units", "вес 12 кг ровно", "nbsp-units", "вес 12" + nbsp + "кг ровно"},
		{"nbsp-dash", "он — я", "nbsp-dash", "он" + nbsp + "— я"},
		{"dialog-dash", "- Привет", "dialog-dash", "— Привет"},
		{"dialog-dash-glue", "-Привет", "dialog-dash-glue", "— Привет"},
		{"dash-range", "1941-1945", "dash-range", "1941–1945"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, fs := runPara(c.in)
			f := acFinding(t, fs, c.rule)[0]
			if f.AfterContext == "" {
				t.Fatalf("AfterContext is empty: %+v", f)
			}
			pre, mid, post := acSplit(t, f.AfterContext)
			if pre+mid+post != c.wantAfter {
				t.Errorf("after snippet = %q, want %q", pre+mid+post, c.wantAfter)
			}
			if f.After == "" {
				t.Errorf("empty After")
			}
			// The original snippet keeps the pre-change text.
			origPre, _, origPost := acSplit(t, f.Context)
			if origPre != pre || origPost != post {
				t.Errorf("window mismatch: context %q/%q vs after %q/%q", origPre, origPost, pre, post)
			}
		})
	}
}

// For the scan-based nbsp rules the marked span is wider than Before, so the
// after snippet must be built from the replacement, not by swapping Before→After.
func TestAfterContextNbspPrepSymmetricSpan(t *testing.T) {
	_, fs := runPara("Он вышел в сад.")
	f := acFinding(t, fs, "nbsp-prep")[0]
	if f.Before != " " {
		t.Errorf("Before = %q, want a single space", f.Before)
	}
	pre, origMid, post := acSplit(t, f.Context)
	if origMid != "в " {
		t.Errorf("original marked span = %q, want %q", origMid, "в ")
	}
	pre2, fixMid, post2 := acSplit(t, f.AfterContext)
	if pre2 != pre || post2 != post {
		t.Errorf("after window differs: %q/%q vs %q/%q", pre2, post2, pre, post)
	}
	if fixMid != "в"+nbsp {
		t.Errorf("after marked span = %q, want %q", fixMid, "в"+nbsp)
	}
}

// The quotes rule converts both quotes in a run: each finding's after snippet
// mirrors the conversions made up to and including that quote.
func TestAfterContextQuotesProgressivelyApplied(t *testing.T) {
	_, fs := runPara(`Она сказала: "Пойдём".`)
	qs := acFinding(t, fs, "quotes")
	if len(qs) != 2 {
		t.Fatalf("expected 2 quote findings, got %d: %+v", len(qs), qs)
	}
	if got, want := acStrip(qs[0].AfterContext), `Она сказала: «Пойдём".`; got != want {
		t.Errorf("opening quote after = %q, want %q", got, want)
	}
	if got, want := acStrip(qs[1].AfterContext), `Она сказала: «Пойдём».`; got != want {
		t.Errorf("closing quote after = %q, want %q", got, want)
	}
}

// The window is 28 runes on each side (a bit more reading context than before).
func TestAfterContextWindowWidth(t *testing.T) {
	pre := strings.Repeat("а", 40)
	post := strings.Repeat("б", 40)
	_, fs := runPara(pre + "  " + post)
	f := acFinding(t, fs, "sp-ws")[0]

	for _, snippet := range []struct{ name, s, mid string }{
		{"before", f.Context, "  "},
		{"after", f.AfterContext, " "},
	} {
		p, m, q := acSplit(t, snippet.s)
		if m != snippet.mid {
			t.Errorf("%s marked span = %q, want %q", snippet.name, m, snippet.mid)
		}
		if p != strings.Repeat("а", contextWindow) {
			t.Errorf("%s prefix = %d runes, want %d", snippet.name, len([]rune(p)), contextWindow)
		}
		if q != strings.Repeat("б", contextWindow) {
			t.Errorf("%s suffix = %d runes, want %d", snippet.name, len([]rune(q)), contextWindow)
		}
	}
}

// Findings without a text window (trim) get no after snippet.
func TestAfterContextEmptyForWindowlessFinding(t *testing.T) {
	_, fs := runPara("  привет  ")
	trims := acFinding(t, fs, "sp-trim")
	for _, f := range trims {
		if f.AfterContext != "" {
			t.Errorf("sp-trim AfterContext should be empty, got %q", f.AfterContext)
		}
	}
}
