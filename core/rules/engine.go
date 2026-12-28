// Package rules implements the correction engine. Rules carry a confidence
// level (A = deterministic, B = heuristic) and come in two shapes:
//   - text rules: a transform over a single text run (regex or custom function);
//   - container rules: a position-aware/stateful pass over a whole inline
//     container (e.g. stateful quote conversion, dialogue dash at line start).
//
// Every rule is applied by default; a rule can be switched off, in which case
// the text keeps its source form. See DESIGN.md §4.
package rules

import (
	"regexp"

	"litagent/core/model"
)

// Confidence is a rule's safety tier.
type Confidence int

const (
	// ConfA: deterministic, safe to auto-apply.
	ConfA Confidence = iota
	// ConfB: heuristic; irreversible edits are guarded.
	ConfB
)

func (c Confidence) String() string {
	if c == ConfA {
		return "A"
	}
	return "B"
}

// Finding is one applied (or proposed) edit, surfaced in the GUI for review.
type Finding struct {
	RuleID   string
	Category string
	Level    Confidence
	Section  string // section id for navigation
	Context  string // snippet with the change marked
	Before   string
	After    string
	// AfterContext is the same snippet as Context with the replacement applied
	// (the changed span is marked the same way). Empty when there is no window
	// around the edit (trim, structural findings).
	AfterContext string
}

// withAfterContext attaches the corrected snippet to a windowed finding.
func (f Finding) withAfterContext(ctx string) Finding {
	f.AfterContext = ctx
	return f
}

// meta carries a rule's identity so transforms can build findings.
type meta struct {
	id, category string
	level        Confidence
}

func (m meta) find(before, after, context string) Finding {
	return Finding{RuleID: m.id, Category: m.category, Level: m.level, Before: before, After: after, Context: context}
}

// textRule transforms a single text run in place.
type textRule struct {
	id, name, category string
	level              Confidence
	transform          func(s string) (string, []Finding)
}

// containerRule operates on a whole inline container (sees node order/position).
type containerRule struct {
	id, name, category string
	level              Confidence
	apply              func(inlines []model.Inline) []Finding
}

// step is one pipeline stage; exactly one of text/cont is set. lang selects
// the language profile the step belongs to: "" means common to every profile.
type step struct {
	id, name, category string
	level              Confidence
	lang               string
	text               *textRule
	cont               *containerRule
}

func tstep(t textRule) step {
	r := t
	return step{id: r.id, name: r.name, category: r.category, level: r.level, text: &r}
}

func cstep(c containerRule) step {
	r := c
	return step{id: r.id, name: r.name, category: r.category, level: r.level, cont: &r}
}

// inLang restricts a pipeline step to one language profile.
func inLang(lang string, st step) step {
	st.lang = lang
	return st
}

func (st *step) allowed(lang string) bool {
	return st.lang == "" || st.lang == lang
}

// --- rule constructors -----------------------------------------------------

// reRule builds a regex text rule whose replacement is computed from submatch
// groups (groups[0] is the whole match).
func reRule(id, name, category string, level Confidence, pattern string, repl func(groups []string) string) textRule {
	re := regexp.MustCompile(pattern)
	m := meta{id: id, category: category, level: level}
	return textRule{
		id: id, name: name, category: category, level: level,
		transform: func(s string) (string, []Finding) { return applyRegex(m, re, repl, s) },
	}
}

// fnRule builds a text rule backed by a custom function.
func fnRule(id, name, category string, level Confidence, fn func(m meta, s string) (string, []Finding)) textRule {
	m := meta{id: id, category: category, level: level}
	return textRule{
		id: id, name: name, category: category, level: level,
		transform: func(s string) (string, []Finding) { return fn(m, s) },
	}
}

func constRepl(s string) func([]string) string { return func([]string) string { return s } }

func group(n int) func([]string) string {
	return func(g []string) string {
		if n < len(g) {
			return g[n]
		}
		return ""
	}
}

// --- engine ----------------------------------------------------------------

// Engine runs the shared pipeline, deciding per rule whether to apply it.
//
// Semantics (DESIGN.md §4): a rule mutates the text iff apply(id) is true; a
// rule that is not applied is skipped entirely, so the text keeps its source
// form and no finding is reported for it.
type Engine struct {
	apply func(id string) bool
	lang  string

	guardRejected int
}

// GuardRejected reports how many text runs were left unchanged because a
// guarded rule's output failed the safety check.
func (e *Engine) GuardRejected() int { return e.guardRejected }

// Run applies the pipeline to every inline container in the book in place and
// returns the findings in document order. Markup is preserved. The structural
// rule runs first so later text rules can collapse the gaps it leaves behind.
func (e *Engine) Run(b *model.Book) []Finding {
	var all []Finding
	if e.apply(idMissingImages) {
		all = append(all, dropMissingImages(b)...)
	}
	walkBook(b, func(inlines []model.Inline, secID string) {
		e.processInlines(inlines, secID, &all)
	})
	return all
}

func (e *Engine) processInlines(inlines []model.Inline, secID string, all *[]Finding) {
	// Trim outer whitespace first so position-aware rules (dialogue dash) see
	// the real first/last character.
	trimContainer(inlines, secID, all)

	for i := range pipeline {
		st := &pipeline[i]
		if !st.allowed(e.lang) || !e.apply(st.id) {
			continue // rule switched off or belongs to another language profile
		}
		switch {
		case st.text != nil:
			e.applyTextStep(st.text, inlines, secID, all)
		case st.cont != nil:
			fs := st.cont.apply(inlines)
			for j := range fs {
				fs[j].Section = secID
			}
			*all = append(*all, fs...)
		}
	}
}

// applyTextStep runs a text rule over every text run, recursing into markup.
func (e *Engine) applyTextStep(tr *textRule, inlines []model.Inline, secID string, all *[]Finding) {
	var rec func([]model.Inline)
	rec = func(xs []model.Inline) {
		for _, x := range xs {
			switch n := x.(type) {
			case *model.Text:
				ns, fs := tr.transform(n.Value)
				if guardedRules[tr.id] && !guardAccept(n.Value, ns) {
					e.guardRejected++
					continue
				}
				for j := range fs {
					fs[j].Section = secID
				}
				*all = append(*all, fs...)
				n.Value = ns
			case *model.Styled:
				rec(n.Children)
			case *model.Link:
				rec(n.Children)
			}
		}
	}
	rec(inlines)
}

func trimContainer(inlines []model.Inline, secID string, all *[]Finding) {
	if len(inlines) == 0 {
		return
	}
	if t, ok := inlines[0].(*model.Text); ok {
		if trimmed := trimLeftWS(t.Value); trimmed != t.Value {
			*all = append(*all, trimFinding(secID, t.Value, trimmed))
			t.Value = trimmed
		}
	}
	last := len(inlines) - 1
	if t, ok := inlines[last].(*model.Text); ok {
		if trimmed := trimRightWS(t.Value); trimmed != t.Value {
			*all = append(*all, trimFinding(secID, t.Value, trimmed))
			t.Value = trimmed
		}
	}
}

// applyTextRules runs only the text steps over a single string (used in tests).
func (e *Engine) applyTextRules(s string) (string, []Finding) {
	var fs []Finding
	for i := range pipeline {
		st := &pipeline[i]
		if st.text == nil || !st.allowed(e.lang) || !e.apply(st.id) {
			continue
		}
		ns, rf := st.text.transform(s)
		fs = append(fs, rf...)
		s = ns
	}
	return s, fs
}
