package rules

// pipeline is the ordered rule set (DESIGN.md §4.2): clean invisibles, collapse
// whitespace, join line-break hyphens, convert quotes (stateful), normalise
// dashes/ellipsis, fix spacing, then non-breaking spaces. Every rule is applied
// by default; the UI can switch any subset off and reload.
var pipeline = []step{
	tstep(ruleCtrlClean),
	tstep(ruleSpWs),
	tstep(ruleDehyph),
	cstep(ruleQuotes),
	tstep(ruleDashMulti),
	tstep(ruleEllDots),
	tstep(ruleEllSpaced),
	cstep(ruleDialogDash),
	cstep(ruleDialogDashGlue),
	tstep(ruleSpBeforePunct),
	tstep(ruleSpBracket),
	tstep(ruleSpAfterPunct),
	tstep(ruleSpAfterClose),
	tstep(ruleDashHyphen),
	tstep(ruleDashRange),
	tstep(ruleDashEndash),
	tstep(ruleApostrophe),
	tstep(ruleSymCopy),
	tstep(ruleSymReg),
	tstep(ruleSymTm),
	tstep(ruleDupComma),
	tstep(ruleNbspInit),
	tstep(ruleNbspAbbr),
	tstep(ruleNbspPrep),
	tstep(ruleNbspNum),
	tstep(ruleNbspUnits),
	tstep(ruleNbspDash),
}

// DefaultEngine applies every rule.
func DefaultEngine() *Engine {
	return &Engine{apply: func(string) bool { return true }}
}

// NewEngineFor builds an engine that applies exactly the rules for which apply
// returns true; the rest are skipped, so a disabled rule leaves the text as it
// was in the source file.
func NewEngineFor(apply func(id string) bool) *Engine {
	return &Engine{apply: apply}
}

// DefaultApplyIDs returns the ids applied by default (every rule).
func DefaultApplyIDs() []string {
	return AllRuleIDs()
}

// RuleMeta describes a rule for the UI (no internals).
type RuleMeta struct {
	ID       string
	Name     string
	Category string
	Level    Confidence
}

// Catalog returns metadata for every rule, in order: the text pipeline, then
// the structural rules that rewrite the book as a whole.
func Catalog() []RuleMeta {
	out := make([]RuleMeta, 0, len(pipeline)+1)
	for _, s := range pipeline {
		out = append(out, RuleMeta{ID: s.id, Name: s.name, Category: s.category, Level: s.level})
	}
	out = append(out, RuleMeta{ID: idMissingImages, Name: nameMissingImages, Category: "structure", Level: ConfA})
	return out
}

// AllRuleIDs returns the ids of every rule.
func AllRuleIDs() []string {
	out := make([]string, 0, len(pipeline)+1)
	for _, s := range pipeline {
		out = append(out, s.id)
	}
	out = append(out, idMissingImages)
	return out
}
