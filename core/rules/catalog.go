package rules

// pipeline is the ordered rule set (DESIGN.md §4.2): clean invisibles, collapse
// whitespace, join line-break hyphens, convert quotes (stateful), normalise
// dashes/ellipsis, fix spacing, then non-breaking spaces. Every rule is applied
// by default; the UI can switch any subset off and reload.
var pipeline = []step{
	tstep(ruleCtrlClean),
	tstep(ruleSpWs),
	inLang(LangRU, tstep(ruleMixedScript)),
	inLang(LangRU, tstep(ruleDehyph)),
	inLang(LangRU, cstep(ruleQuotes)),
	inLang(LangEN, cstep(ruleQuotesEn)),
	tstep(ruleDashMulti),
	tstep(ruleEllDots),
	tstep(ruleEllSpaced),
	cstep(ruleDialogDash),
	cstep(ruleDialogDashGlue),
	inLang(LangRU, tstep(ruleSpBeforePunct)),
	inLang(LangEN, tstep(ruleSpBeforePunctEn)),
	inLang(LangUniversal, tstep(ruleSpBeforePunctUniversal)),
	inLang(LangRU, tstep(ruleSpBracket)),
	inLang(LangEN, tstep(ruleSpBracketEn)),
	inLang(LangUniversal, tstep(ruleSpBracketUniversal)),
	tstep(ruleSpAfterPunct),
	inLang(LangRU, tstep(ruleSpAfterClose)),
	inLang(LangEN, tstep(ruleSpAfterCloseEn)),
	tstep(ruleDashHyphen),
	tstep(ruleDashRange),
	inLang(LangRU, tstep(ruleDashEndash)),
	tstep(ruleApostrophe),
	tstep(ruleSymCopy),
	tstep(ruleSymReg),
	tstep(ruleSymTm),
	tstep(ruleDupComma),
	tstep(ruleNbspInit),
	inLang(LangRU, tstep(ruleNbspAbbr)),
	inLang(LangRU, tstep(ruleNbspPrep)),
	inLang(LangRU, tstep(ruleNbspNum)),
	inLang(LangRU, tstep(ruleNbspUnits)),
	inLang(LangEN, tstep(ruleNbspHonorificEn)),
	inLang(LangRU, tstep(ruleNbspDash)),
}

// DefaultEngine applies every rule of the Russian profile.
func DefaultEngine() *Engine {
	return DefaultEngineFor(LangRU)
}

// DefaultEngineFor builds an engine for a language profile with every rule of
// that profile enabled.
func DefaultEngineFor(lang string) *Engine {
	return NewEngineForLang(lang, func(string) bool { return true })
}

// NewEngineFor builds an engine for the Russian profile that applies exactly the
// rules for which apply returns true.
func NewEngineFor(apply func(id string) bool) *Engine {
	return NewEngineForLang(LangRU, apply)
}

// NewEngineForLang builds an engine for one language profile that applies
// exactly the rules for which apply returns true; the rest are skipped, so a
// disabled rule leaves the text as it was in the source file.
func NewEngineForLang(lang string, apply func(id string) bool) *Engine {
	return &Engine{apply: apply, lang: lang}
}

// DefaultApplyIDs returns the ids applied by default by the Russian profile.
func DefaultApplyIDs() []string {
	return DefaultApplyIDsFor(LangRU)
}

// DefaultApplyIDsFor returns the ids applied by default by a language profile.
func DefaultApplyIDsFor(lang string) []string {
	cat := CatalogFor(lang)
	out := make([]string, 0, len(cat))
	for _, m := range cat {
		out = append(out, m.ID)
	}
	return out
}

// RuleMeta describes a rule for the UI (no internals).
type RuleMeta struct {
	ID       string
	Name     string
	Category string
	Level    Confidence
}

// Catalog returns metadata for every rule of the Russian profile, in order.
func Catalog() []RuleMeta {
	return CatalogFor(LangRU)
}

// CatalogFor returns metadata for the rules available in a language profile:
// common rules plus the profile's own variants, deduplicated by id and in
// pipeline order, followed by the structural rules.
func CatalogFor(lang string) []RuleMeta {
	out := make([]RuleMeta, 0, len(pipeline)+1)
	seen := make(map[string]bool, len(pipeline)+1)
	for i := range pipeline {
		s := &pipeline[i]
		if !s.allowed(lang) || seen[s.id] {
			continue
		}
		seen[s.id] = true
		out = append(out, RuleMeta{ID: s.id, Name: s.name, Category: s.category, Level: s.level})
	}
	out = append(out, RuleMeta{ID: idMissingImages, Name: nameMissingImages, Category: "structure", Level: ConfA})
	return out
}

// AllRuleIDs returns the ids of every rule of the Russian profile.
func AllRuleIDs() []string {
	return DefaultApplyIDsFor(LangRU)
}
