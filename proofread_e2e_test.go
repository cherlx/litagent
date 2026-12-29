package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litagent/core/epub"
	"litagent/core/fb2"
	"litagent/core/model"
	"litagent/core/notices"
	"litagent/core/rules"
)

const (
	dirtyRUFB2    = "testdata/proofread/dirty_ru.fb2"
	dirtyENFB2    = "testdata/proofread/dirty_en.fb2"
	dirtyOtherFB2 = "testdata/proofread/dirty_other.fb2"
	cleanRUFB2    = "testdata/proofread/clean_ru.fb2"
)

// collectText returns the plain text of every paragraph/title/etc in the book,
// one block per line, so tests can assert on the corrected content.
func collectText(b *model.Book) string {
	var sb strings.Builder
	var blocks func([]model.Block)
	inline := func(in []model.Inline) {
		sb.WriteString(model.InlinesText(in))
		sb.WriteByte('\n')
	}
	blocks = func(bs []model.Block) {
		for _, blk := range bs {
			switch n := blk.(type) {
			case *model.Paragraph:
				inline(n.Inlines)
			case *model.Subtitle:
				inline(n.Inlines)
			case *model.TextAuthor:
				inline(n.Inlines)
			case *model.Cite:
				blocks(n.Content)
				if len(n.TextAuthor) > 0 {
					inline(n.TextAuthor)
				}
			case *model.Epigraph:
				blocks(n.Content)
			case *model.Annotation:
				blocks(n.Content)
			case *model.Poem:
				blocks(n.Title)
				blocks(n.Epigraph)
				for _, st := range n.Stanzas {
					blocks(st.Title)
					for _, v := range st.Verses {
						inline(v)
					}
				}
			case *model.Table:
				for _, row := range n.Rows {
					for i := range row.Cells {
						inline(row.Cells[i].Inlines)
					}
				}
			}
		}
	}
	blocks(b.Meta.Annotation)
	for _, body := range b.Bodies {
		blocks(body.Title)
		blocks(body.Epigraph)
		for _, s := range body.Sections {
			var sec func(*model.Section)
			sec = func(s *model.Section) {
				blocks(s.Title)
				for _, ep := range s.Epigraphs {
					blocks(ep)
				}
				blocks(s.Annotation)
				blocks(s.Content)
				for _, c := range s.Children {
					sec(c)
				}
			}
			sec(s)
		}
	}
	if b.Notes != nil {
		for _, s := range b.Notes.Sections {
			blocks(s.Content)
		}
	}
	return sb.String()
}

func zipFiles(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read exported EPUB: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open exported EPUB: %v", err)
	}
	out := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		out[f.Name] = string(data)
	}
	return out
}

func assertAllRulesCovered(t *testing.T, lang string, res *LoadResult) {
	t.Helper()
	got := make(map[string]bool)
	for _, f := range res.Findings {
		got[f.RuleID] = true
	}
	var missing []string
	for _, m := range rules.CatalogFor(lang) {
		if !got[m.ID] {
			missing = append(missing, m.ID)
		}
	}
	if len(missing) > 0 {
		t.Errorf("E2E fixture for profile %s did not trigger rules: %v", lang, missing)
	}
}

func TestProofreadE2E_RU(t *testing.T) {
	a := NewApp()
	res, err := a.loadPath(dirtyRUFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.Profile != rules.LangRU {
		t.Fatalf("profile = %q, want ru", res.Profile)
	}
	if res.Meta.Title != "Грязная книга" {
		t.Errorf("title = %q", res.Meta.Title)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "Изображений без файла") {
		t.Errorf("missing-images warning absent: %v", res.Warnings)
	}
	assertAllRulesCovered(t, rules.LangRU, res)
	for _, want := range []struct{ rule, before, after string }{
		{"mixed-script", "cказал", "сказал"},
		{"dash-range", "1941-1945", "1941–1945"},
		{"sym-copy", "(c)", "©"},
		{"ell-dots", "...", "…"},
	} {
		found := false
		for _, f := range res.Findings {
			if f.RuleID == want.rule && f.Before == want.before && f.After == want.after {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no finding %s %q -> %q", want.rule, want.before, want.after)
		}
	}

	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	text := collectText(book)
	t.Logf("RU corrected text:\n%s", text)

	want := []string{
		"Слово и\u00a0здесь с\u00a0двойным пробелом и\u00a0сказал громко.",
		"Он сказал «привет» и «да „точно“ верно»…",
		"— Привет,\u00a0— сказал он.",
		"— Привет!",
		"Тут да, нет и\u00a0слово, знак.",
		"(текст) и «цитата».",
		"Это (1917) год и «Да» сказал.",
		"Он\u00a0— я, а\u00a0он\u00a0— я.",
		"Это что—то\u00a0странное.",
		"В\u00a01941–1945 годах д’Артаньян читал…",
		"Знаки: © 2020, ®, ™ и\u00a0да, нет.",
		"Этот слово и\u00a0А.\u00a0С. Пушкин, и\u00a0т.\u00a0д., то\u00a0есть т.\u00a0е. вот.",
		"Скидка 5\u00a0% и №\u00a07, вес 5\u00a0кг, это 2024\u00a0г. точно.",
		"Ну… ладно, и\u00a0в\u00a0лесу.",
		"Вложенный раздел книги.",
		"ЭтотСлипшийся текст без\u00a0точки",
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("corrected text missing %q", w)
		}
	}
	bad := []string{
		"\u00ad", "\u200b", "  ", "cказал", "\"", "--", "...", ". . .",
		"(c)", "(r)", "(tm)", ",,", "1941-1945", "д'Артаньян", "сло- во",
		"Он - я", "он – я", "да,нет", "да,,", " ,", " )", "5 %", "№ 7", "5 кг", "2024 г.",
	}
	for _, b := range bad {
		if strings.Contains(text, b) {
			t.Errorf("corrected text still contains dirty substring %q", b)
		}
	}

	// The second run over the corrected model must be a no-op.
	if fs := rules.DefaultEngineFor(rules.LangRU).Run(book); len(fs) != 0 {
		t.Errorf("second pass over corrected model produced findings: %+v", fs)
	}

	assertExportedEPUB(t, a, res.Profile, map[string][]string{
		"nav":     {"Глава первая", "Раздел первый", "Глава вторая"},
		"chapter": {"<strong>важный</strong>", "<em>очень важный</em>", "<sub>нижним</sub>", "<sup>верхним</sup>"},
	})
}

func TestProofreadE2E_EN(t *testing.T) {
	a := NewApp()
	res, err := a.loadPath(dirtyENFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.Profile != rules.LangEN {
		t.Fatalf("profile = %q, want en", res.Profile)
	}
	assertAllRulesCovered(t, rules.LangEN, res)

	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	text := collectText(book)
	t.Logf("EN corrected text:\n%s", text)

	want := []string{
		"This is a “quoted” text with double spaces.",
		"He said “Hello” to her.",
		"She said “spaced” loudly.",
		"She said “Hello” and “Hi!” she left with (text) word.",
		"— Hello there.",
		"— Hello!",
		"It was well—known and Wait… and Hmm… okay.",
		"He — she, pages 10–20, and O’Henry wrote.",
		"Marks: © 2026, ®, ™ and yes, no.",
		"Then yes, no and Mr.\u00a0Smith met Dr.\u00a0Jones.",
		"A.\u00a0B. Carter wrote it.",
		"Cleaning and English words.",
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("corrected text missing %q", w)
		}
	}
	bad := []string{
		"\u00ad", "\u200b", "  ", "\"", "--", "...", ". . .",
		"(c)", "(r)", "(tm)", ",,", "10-20", "O'Henry", "yes,no", "Mr. Smith", "Dr. Jones", "A. B.",
	}
	for _, b := range bad {
		if strings.Contains(text, b) {
			t.Errorf("corrected text still contains dirty substring %q", b)
		}
	}

	if fs := rules.DefaultEngineFor(rules.LangEN).Run(book); len(fs) != 0 {
		t.Errorf("second pass over corrected model produced findings: %+v", fs)
	}

	assertExportedEPUB(t, a, res.Profile, map[string][]string{
		"nav":     {"Chapter One"},
		"chapter": {"<p>"},
	})
}

func TestProofreadE2E_Universal(t *testing.T) {
	a := NewApp()
	res, err := a.loadPath(dirtyOtherFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.Profile != rules.LangUniversal {
		t.Fatalf("profile = %q, want universal", res.Profile)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "Изображений без файла") {
		t.Errorf("missing-images warning absent: %v", res.Warnings)
	}
	assertAllRulesCovered(t, rules.LangUniversal, res)

	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	text := collectText(book)
	t.Logf("Universal corrected text:\n%s", text)

	want := []string{
		`Ceci est un "texte" avec des espaces.`,
		"Bonjour, monde (texte) et oui, non.",
		"— Bonjour!",
		"— Bonjour!",
		"C’est l’ami… et Hmm… ok, peut—etre.",
		"Pages 10–20, a — b, et © 2026, ®, ™, trois, quatre.",
		"Le mot clean et zero.",
		"A.\u00a0B. Testeur a écrit.",
	}
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("corrected text missing %q", w)
		}
	}
	bad := []string{"\u00ad", "\u200b", "  ", "--", "...", ". . .", " ,", ",,", "10-20", "a - b", "(c)", "(r)", "(tm)", "C'est", "l'ami"}
	for _, b := range bad {
		if strings.Contains(text, b) {
			t.Errorf("corrected text still contains dirty substring %q", b)
		}
	}
	if fs := rules.DefaultEngineFor(rules.LangUniversal).Run(book); len(fs) != 0 {
		t.Errorf("second pass over corrected model produced findings: %+v", fs)
	}
	assertExportedEPUB(t, a, res.Profile, map[string][]string{
		"nav":     {"Chapitre premier"},
		"chapter": {"<p>"},
	})
}

func TestProofreadE2E_CleanRU(t *testing.T) {
	a := NewApp()
	res, err := a.loadPath(cleanRUFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.Profile != rules.LangRU {
		t.Fatalf("profile = %q, want ru", res.Profile)
	}
	if res.Total != 0 {
		t.Fatalf("clean fixture produced findings: %+v", res.Findings)
	}
	for _, r := range res.Rules {
		if r.Count != 0 {
			t.Errorf("rule %s count = %d, want 0", r.ID, r.Count)
		}
	}
	if res.GuardRejected != 0 {
		t.Errorf("GuardRejected = %d, want 0", res.GuardRejected)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("clean fixture warnings: %v", res.Warnings)
	}

	a.mu.Lock()
	book := a.book
	a.mu.Unlock()
	before := collectText(book)
	for _, want := range []string{
		"Москва\u00a0— столица России.",
		"и\u00a0т.\u00a0д.",
		"Скидка 5\u00a0% и\u00a0№\u00a07, вес 5\u00a0кг, это 2024\u00a0г.",
		"Д’Артаньян читал роман и\u00a0слушал музыку.",
	} {
		if !strings.Contains(before, want) {
			t.Errorf("clean text changed or lost %q:\n%s", want, before)
		}
	}

	out := filepath.Join(t.TempDir(), "clean.epub")
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	reparsed, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse exported EPUB: %v", err)
	}
	if after := collectText(reparsed); after != before {
		t.Errorf("export changed clean text:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if fs := rules.DefaultEngineFor(rules.LangRU).Run(reparsed); len(fs) != 0 {
		t.Errorf("rules are not clean on the exported fixture: %+v", fs)
	}
}

func TestProofreadE2E_DisabledRuleLeavesSourceAndReport(t *testing.T) {
	a := NewApp()
	res, err := a.loadPath(dirtyRUFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	var enabled []string
	for _, r := range res.Rules {
		if r.ID != "mixed-script" {
			enabled = append(enabled, r.ID)
		}
	}
	res, err = a.Reload(enabled)
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !res.RuleSetSaved {
		t.Error("disabled rule set was not saved")
	}
	for _, f := range res.Findings {
		if f.RuleID == "mixed-script" {
			t.Fatalf("disabled mixed-script still produced a finding: %+v", f)
		}
	}
	text := collectText(a.book)
	if !strings.Contains(text, "cказал") {
		t.Fatalf("disabled mixed-script still changed the source text:\n%s", text)
	}

	out := filepath.Join(t.TempDir(), "disabled.epub")
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	reparsed, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse exported EPUB: %v", err)
	}
	if !strings.Contains(collectText(reparsed), "cказал") {
		t.Error("export applied a rule that was disabled for this book")
	}

	report, err := a.buildReportAt(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), a.Version())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "Отключённые правила") || !strings.Contains(report, "mixed-script") {
		t.Errorf("report does not list the disabled rule:\n%s", report)
	}

	if _, err = a.ResetRuleSet(); err != nil {
		t.Fatalf("ResetRuleSet: %v", err)
	}
	if text := collectText(a.book); strings.Contains(text, "cказал") || !strings.Contains(text, "сказал") {
		t.Errorf("reset did not re-enable mixed-script:\n%s", text)
	}
}

func TestProofreadE2E_EPUBInput(t *testing.T) {
	rawFB2, err := os.ReadFile(dirtyRUFB2)
	if err != nil {
		t.Fatal(err)
	}
	src, err := fb2.Parse(bytes.NewReader(rawFB2))
	if err != nil {
		t.Fatalf("parse FB2 fixture: %v", err)
	}
	model.PrepareHeadings(src)
	var buf bytes.Buffer
	if err := epub.Build(src, epub.Options{Version: "fixture"}, &buf); err != nil {
		t.Fatalf("build dirty EPUB fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "dirty.epub")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	res, err := a.loadPath(path)
	if err != nil {
		t.Fatalf("loadPath(EPUB): %v", err)
	}
	if res.Profile != rules.LangRU {
		t.Fatalf("profile = %q, want ru", res.Profile)
	}
	got := map[string]bool{}
	for _, f := range res.Findings {
		got[f.RuleID] = true
	}
	for _, id := range []string{"mixed-script", "quotes", "ell-dots", "dialog-dash", "quotes-apos"} {
		if !got[id] {
			t.Errorf("EPUB input did not trigger rule %s", id)
		}
	}
	text := collectText(a.book)
	for _, want := range []string{"«привет»", "«да „точно“ верно»…", "— Привет!"} {
		if !strings.Contains(text, want) {
			t.Errorf("EPUB input missing corrected text %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "cказал") || strings.Contains(text, `"`) {
		t.Errorf("EPUB input was not fully corrected:\n%s", text)
	}
	if fs := rules.DefaultEngineFor(rules.LangRU).Run(a.book); len(fs) != 0 {
		t.Errorf("second pass over corrected EPUB input produced findings: %+v", fs)
	}
}

// assertExportedEPUB exports the current book, checks the EPUB package
// (structure, nav, markup, metadata, no CSS/scripts, self-check) and verifies
// that re-parsing + re-running the rules is idempotent.
func assertExportedEPUB(t *testing.T, a *App, profile string, checks map[string][]string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.epub")
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	files := zipFiles(t, out)

	// No CSS, fonts, scripts or inline styles in the rebuilt package.
	for name, body := range files {
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".css") || strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".ttf") || strings.HasSuffix(lower, ".otf") {
			t.Errorf("unexpected resource in rebuilt EPUB: %s", name)
		}
		for _, banned := range []string{"<script", "<style", "javascript:"} {
			if strings.Contains(strings.ToLower(body), banned) {
				t.Errorf("%s contains banned %q", name, banned)
			}
		}
	}
	var navName, navBody string
	for name, body := range files {
		if strings.HasSuffix(name, "nav.xhtml") {
			navName, navBody = name, body
		}
	}
	if navName == "" {
		t.Fatal("nav.xhtml missing from exported EPUB")
	}
	for _, w := range checks["nav"] {
		if !strings.Contains(navBody, w) {
			t.Errorf("nav.xhtml missing %q", w)
		}
	}
	if strings.Count(navBody, "<ol") < 2 {
		t.Errorf("nav.xhtml has no nested list:\n%s", navBody)
	}
	opf := ""
	for name, body := range files {
		if strings.HasSuffix(name, ".opf") {
			opf = body
		}
	}
	if opf == "" {
		t.Fatal("OPF missing from exported EPUB")
	}
	if !strings.Contains(opf, "<dc:language>") {
		t.Errorf("OPF missing dc:language")
	}
	if profile == rules.LangRU {
		for _, w := range []string{
			"<dc:title>Грязная книга</dc:title>",
			"<dc:creator id=\"creator0\">Иван Тестов</dc:creator>",
			"<dc:contributor id=\"translator0\">Пётр Переводчиков</dc:contributor>",
			">trl</meta>",
			"<dc:language>ru</dc:language>",
			"<dc:identifier id=\"isbn\">urn:isbn:978-5-00000-000-1</dc:identifier>",
			"<meta property=\"belongs-to-collection\" id=\"series\">Проверка</meta>",
			"<meta refines=\"#series\" property=\"group-position\">1</meta>",
			"properties=\"cover-image\"",
			"<dc:description>Аннотация без концевого знака</dc:description>",
		} {
			if !strings.Contains(opf, w) {
				t.Errorf("OPF missing %q", w)
			}
		}
	}

	// All chapters together must contain the expected markup.
	var allXHTML strings.Builder
	for name, body := range files {
		if strings.HasSuffix(name, ".xhtml") && !strings.HasSuffix(name, "nav.xhtml") {
			allXHTML.WriteString(body)
		}
	}
	chapters := allXHTML.String()
	for _, w := range checks["chapter"] {
		if !strings.Contains(chapters, w) {
			t.Errorf("chapter XHTML missing %q", w)
		}
	}
	if profile == rules.LangRU {
		for _, w := range []string{
			`epub:type="noteref"`, `epub:type="footnote"`, "Текст сноски.", "Вторая сноска.",
			`class="v"`, "Строка раз", "Строка два",
			`href="https://example.com/book"`, "сайте автора",
			`<blockquote class="cite">`, "Цитата из\u00a0письма.", "Автор письма",
			"<table", "<th", "Столбец", "Первая", "Вторая",
		} {
			if !strings.Contains(chapters, w) {
				t.Errorf("RU chapter XHTML missing %q", w)
			}
		}
		if n := strings.Count(chapters, `class="backlink"`); n != 2 {
			t.Errorf("RU chapter XHTML has %d footnote backlinks, want 2", n)
		}
		if n := strings.Count(chapters, `epub:type="footnote"`); n != 2 {
			t.Errorf("RU chapter XHTML has %d footnotes, want 2", n)
		}
		if strings.Contains(chapters, "nope.png") || strings.Contains(opf, "nope.png") {
			t.Error("missing image was not removed from exported EPUB")
		}
		hasImage := false
		for name := range files {
			if strings.Contains(name, "/images/") {
				hasImage = true
			}
		}
		if !hasImage {
			t.Error("valid image was not embedded in exported EPUB")
		}
	}

	// Re-parse the exported EPUB and run the rules again: must be a no-op.
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	reparsed, err := epub.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("reparse exported EPUB: %v", err)
	}
	model.PrepareHeadings(reparsed)
	if fs := rules.DefaultEngineFor(profile).Run(reparsed); len(fs) != 0 {
		t.Errorf("rules are not idempotent on the exported EPUB (profile %s): %+v", profile, fs)
	}

	// The deliberate notice-only paragraph survives export and is detected on
	// the rebuilt EPUB.
	if profile == rules.LangRU {
		ns := notices.Scan(reparsed)
		var glued, noEnd bool
		for _, n := range ns {
			if n.Kind == "glued_caps" {
				glued = true
			}
			if n.Kind == "no_end" {
				noEnd = true
			}
		}
		if !glued || !noEnd {
			t.Errorf("residual notices on rebuilt EPUB: glued_caps=%v no_end=%v (all: %+v)", glued, noEnd, ns)
		}
	}
}
