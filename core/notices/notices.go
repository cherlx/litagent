// Package notices implements deterministic, read-only scanners for candidate
// text problems. Notices never change the book: they are used for calibration
// and for the residual-notices summary in the proofreading report.
package notices

import (
	"strings"

	"litagent/core/model"
)

// Notice is one candidate found by Scan.
type Notice struct {
	Kind    string `json:"kind"`
	Section string `json:"section"`
	// Context is a window (±28 runes) around the matched fragment with the
	// fragment wrapped in ⟦…⟧, in the same format as rule findings.
	Context string `json:"context"`
	Hit     string `json:"hit"`
	Message string `json:"message"`
	// Count is the number of occurrences for grouped detectors
	// (unknown_word); 1 for the rest.
	Count int `json:"count"`
}

// KindInfo describes one notice kind for summaries and calibration output.
type KindInfo struct {
	Kind        string
	Name        string
	Description string
	Noisy       bool
}

var kindList = []KindInfo{
	{
		Kind:        "mixed_script",
		Name:        "Латиница внутри русских слов",
		Description: "В слове смешаны кириллица и латиница",
	},
	{
		Kind:        "unknown_word",
		Name:        "Слово не из словаря",
		Description: "Слова длиной от 4 букв нет во встроенном словаре русских слов",
		Noisy:       true,
	},
	{
		Kind:        "repeat_word",
		Name:        "Повтор слова",
		Description: "Два и более одинаковых слова подряд",
	},
	{
		Kind:        "unbalanced",
		Name:        "Несбалансированные кавычки/скобки",
		Description: "Не совпадает число открывающих и закрывающих кавычек или скобок",
	},
	{
		Kind:        "lower_start",
		Name:        "Абзац со строчной буквы",
		Description: "Абзац начинается со строчной буквы",
	},
	{
		Kind:        "no_end",
		Name:        "Абзац без концевого знака",
		Description: "В конце абзаца нет точки, !, ?, многоточия или закрывающей кавычки/скобки",
	},
	{
		Kind:        "split_para",
		Name:        "Похоже, абзац разорван",
		Description: "Предыдущий абзац без концевого знака, следующий начинается со строчной или знака",
	},
	{
		Kind:        "glued_caps",
		Name:        "Слипшиеся слова с заглавной",
		Description: "Внутри слова после строчной буквы идёт заглавная",
	},
	{
		Kind:        "punct_glitch",
		Name:        "Сбой пунктуации",
		Description: "Рядом стоят несовместимые знаки препинания",
	},
	{
		Kind:        "single_latin",
		Name:        "Одиночная латинская буква",
		Description: "Отдельная латинская буква вне слова или аббревиатуры",
		Noisy:       true,
	},
	{
		Kind:        "latin_run",
		Name:        "Латинская вставка",
		Description: "Латинское слово или вставка из двух и более символов",
		Noisy:       true,
	},
}

// Kinds returns all notice kinds in a fixed order.
func Kinds() []KindInfo {
	out := make([]KindInfo, len(kindList))
	copy(out, kindList)
	return out
}

type scanner struct {
	notices []Notice
	unknown map[string]int // normalized unknown word -> index in notices
}

type paraRef struct {
	p   *model.Paragraph
	sec string
}

// Scan walks the book paragraphs and returns candidate notices.
//
// Traversal (fixed): main bodies in document order, sections pre-order
// (section, then Children); Book.Notes, Body.Title, Body.Epigraph and
// Section.Title are skipped; Book.Meta.Annotation is scanned as blocks.
// Inside a section, Content, Annotation and all Epigraphs are scanned.
// Only *model.Paragraph blocks are scanned (recursively inside Cite, Epigraph
// and Annotation); headings (Paragraph.Heading), empty paragraphs, poems,
// subtitles, text authors and tables are skipped.
func Scan(b *model.Book) []Notice {
	if b == nil {
		return nil
	}
	s := &scanner{unknown: make(map[string]int)}

	scanFlow := func(blocks []model.Block, secID string) {
		var all []paraRef
		collectParagraphs(blocks, secID, &all)

		var paras []paraRef
		var texts []string
		for _, pr := range all {
			if pr.p == nil || pr.p.Heading {
				continue
			}
			t := model.InlinesText(pr.p.Inlines)
			if strings.TrimSpace(t) == "" {
				continue
			}
			paras = append(paras, pr)
			texts = append(texts, t)
		}
		for i := range paras {
			s.scanParagraph(texts[i], paras[i].sec)
			if i+1 < len(paras) {
				if n, ok := detectSplitPara(texts[i], texts[i+1], paras[i].sec); ok {
					s.notices = append(s.notices, n)
				}
			}
		}
	}

	if len(b.Meta.Annotation) > 0 {
		scanFlow(b.Meta.Annotation, "")
	}
	for _, body := range b.Bodies {
		if body == nil {
			continue
		}
		for _, sec := range body.Sections {
			scanSection(sec, scanFlow)
		}
	}
	return s.notices
}

func scanSection(s *model.Section, scanFlow func([]model.Block, string)) {
	if s == nil {
		return
	}
	scanFlow(s.Content, s.ID)
	scanFlow(s.Annotation, s.ID)
	for _, ep := range s.Epigraphs {
		scanFlow(ep, s.ID)
	}
	for _, c := range s.Children {
		scanSection(c, scanFlow)
	}
}

func collectParagraphs(blocks []model.Block, secID string, out *[]paraRef) {
	for _, b := range blocks {
		switch n := b.(type) {
		case *model.Paragraph:
			*out = append(*out, paraRef{p: n, sec: secID})
		case *model.Cite:
			collectParagraphs(n.Content, secID, out)
		case *model.Epigraph:
			collectParagraphs(n.Content, secID, out)
		case *model.Annotation:
			collectParagraphs(n.Content, secID, out)
		}
	}
}
