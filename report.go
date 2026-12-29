package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"litagent/core/model"
	"litagent/core/notices"
	"litagent/core/rules"
)

// runState is the full result of the last rule run. LoadResult carries only a
// capped example list for the UI; the report needs every finding, plus the
// warnings and the residual-notices summary from the last export.
type runState struct {
	path          string
	profile       string
	findings      []rules.Finding
	warnings      []string
	enabled       map[string]bool
	guardRejected int
	// residual is filled by exportTo after self-checking the built EPUB;
	// nil means no export has happened for this run yet.
	residual map[string]int
}

// residualCounts runs the notices scanner over a rebuilt EPUB and returns
// occurrence counts for every known kind (including zero counts).
func residualCounts(b *model.Book) map[string]int {
	out := make(map[string]int, len(notices.Kinds()))
	for _, k := range notices.Kinds() {
		out[k.Kind] = 0
	}
	for _, n := range notices.Scan(b) {
		out[n.Kind] += n.Count
	}
	return out
}

func (a *App) buildReport() (string, error) {
	return a.buildReportAt(time.Now(), version)
}

// buildReportAt builds the Markdown report. now and ver are parameters so the
// report body is deterministic in tests (only the report date and the version
// line depend on them).
func (a *App) buildReportAt(now time.Time, ver string) (string, error) {
	a.mu.Lock()
	book := a.book
	path := a.path
	var snap runState
	hasRun := a.lastRun != nil
	if hasRun {
		snap = *a.lastRun
		if snap.residual != nil {
			residual := make(map[string]int, len(snap.residual))
			for k, v := range snap.residual {
				residual[k] = v
			}
			snap.residual = residual
		}
	}
	a.mu.Unlock()
	if book == nil || !hasRun {
		return "", fmt.Errorf("нет открытой книги")
	}
	title, author := a.effectiveTitleAuthor(book)
	if strings.TrimSpace(title) == "" {
		title = filepath.Base(path)
	}
	if strings.TrimSpace(author) == "" {
		author = "—"
	}
	if strings.TrimSpace(ver) == "" {
		ver = "dev"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Отчёт о правках — %s\n\n", mdText(title))
	fmt.Fprintf(&b, "- Автор: %s\n", mdText(author))
	fmt.Fprintf(&b, "- Исходный файл: `%s`\n", vis(path))
	fmt.Fprintf(&b, "- Дата отчёта: %s\n", now.Format("02.01.2006"))
	fmt.Fprintf(&b, "- Версия litagent: %s\n\n", mdText(ver))

	// 2. How it was corrected.
	b.WriteString("## Как правилось\n\n")
	profileName := map[string]string{
		rules.LangRU:        "русский",
		rules.LangEN:        "английский",
		rules.LangUniversal: "универсальный",
	}[snap.profile]
	if profileName == "" {
		profileName = snap.profile
	}
	catalog := rules.CatalogFor(snap.profile)
	enabledCount := 0
	for _, m := range catalog {
		if snap.enabled[m.ID] {
			enabledCount++
		}
	}
	fmt.Fprintf(&b, "- Языковой профиль: %s (`%s`)\n", profileName, snap.profile)
	fmt.Fprintf(&b, "- Правил включено: %d из %d\n", enabledCount, len(catalog))
	fmt.Fprintf(&b, "- Правок применено: %d\n", len(snap.findings))
	fmt.Fprintf(&b, "- Guard отклонил правок: %d\n", snap.guardRejected)
	catCount := map[string]int{}
	for _, f := range snap.findings {
		catCount[f.Category]++
	}
	if len(catCount) > 0 {
		cats := make([]string, 0, len(catCount))
		for c := range catCount {
			cats = append(cats, c)
		}
		sort.Strings(cats)
		parts := make([]string, 0, len(cats))
		for _, c := range cats {
			parts = append(parts, fmt.Sprintf("%s — %d", categoryName(c), catCount[c]))
		}
		fmt.Fprintf(&b, "- По категориям: %s\n", strings.Join(parts, ", "))
	} else {
		b.WriteString("- По категориям: —\n")
	}
	b.WriteString("\n")

	// 3. Chapter table.
	secs := bookSections(book)
	bySec := map[string][]rules.Finding{}
	for _, f := range snap.findings {
		if f.Section != "" {
			bySec[f.Section] = append(bySec[f.Section], f)
		}
	}
	b.WriteString("## Главы\n\n")
	b.WriteString("| Глава | Абзацев | Правок |\n|---|---:|---:|\n")
	for _, s := range secs {
		title := mdTable(s.title)
		if s.level > 0 {
			title = strings.Repeat("↳ ", s.level) + title
		}
		fmt.Fprintf(&b, "| %s | %d | %d |\n", title, s.paras, len(bySec[s.id]))
	}
	if len(secs) == 0 {
		b.WriteString("| — | 0 | 0 |\n")
	}
	b.WriteString("\n")

	// 4. Full list of fixes by chapters.
	b.WriteString("## Правки по главам\n\n")
	if len(snap.findings) == 0 {
		b.WriteString("_Правок нет._\n\n")
	} else {
		printed := make(map[string]bool)
		for _, s := range secs {
			list := bySec[s.id]
			if len(list) == 0 {
				continue
			}
			printed[s.id] = true
			heading := s.title
			if s.level > 0 {
				heading = strings.Repeat("↳ ", s.level) + heading
			}
			fmt.Fprintf(&b, "### %s\n\n", mdText(heading))
			writeFindings(&b, list, snap.profile)
		}
		// Findings in sections not listed in the chapter table (notes, body
		// titles, metadata annotation) or without a section: keep document order.
		var leftover []rules.Finding
		for _, f := range snap.findings {
			if f.Section == "" || !printed[f.Section] {
				leftover = append(leftover, f)
			}
		}
		if len(leftover) > 0 {
			b.WriteString("### Прочие правки\n\n")
			writeFindings(&b, leftover, snap.profile)
		}
	}

	// 5. What was left unchanged.
	b.WriteString("## Оставлено без изменений\n\n")
	b.WriteString("### Отключённые правила\n\n")
	disabledN := 0
	for _, m := range catalog {
		if snap.enabled[m.ID] {
			continue
		}
		disabledN++
		fmt.Fprintf(&b, "- %s (`%s`)\n", mdText(m.Name), m.ID)
	}
	if disabledN == 0 {
		b.WriteString("_Все правила профиля включены._\n")
	}
	b.WriteString("\n### Предупреждения о структуре исходника\n\n")
	if len(snap.warnings) == 0 {
		b.WriteString("_Предупреждений нет._\n\n")
	} else {
		for _, w := range snap.warnings {
			w = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(w), "•"), "✕"))
			fmt.Fprintf(&b, "- %s\n", mdText(w))
		}
		b.WriteString("\n")
	}

	// 6. Residual notices after export.
	b.WriteString("## После сборки\n\n")
	if snap.residual == nil {
		b.WriteString("_Экспорт EPUB в этой сессии ещё не выполнялся._\n\n")
	} else {
		any := false
		for _, k := range notices.Kinds() {
			n := snap.residual[k.Kind]
			if n == 0 {
				continue
			}
			any = true
			noisy := ""
			if k.Noisy {
				noisy = " _(шумный)_"
			}
			fmt.Fprintf(&b, "- %s (`%s`)%s: %d\n", mdText(k.Name), k.Kind, noisy, n)
		}
		if !any {
			b.WriteString("_Замечаний не найдено._\n")
		}
		b.WriteString("\n> Это подсказки, а не ошибки: экспорт из-за них не блокируется.\n\n")
	}

	// 7. Technical details.
	b.WriteString("## Технические сведения\n\n")
	fmt.Fprintf(&b, "- Файл: `%s`\n", vis(path))
	if fi, err := os.Stat(path); err == nil {
		fmt.Fprintf(&b, "- Размер: %s байт\n", formatInt(fi.Size()))
	}
	paras := 0
	for _, s := range secs {
		paras += s.paras
	}
	fmt.Fprintf(&b, "- Глав: %d, абзацев: %d\n", len(secs), paras)
	fmt.Fprintf(&b, "- Правок: %d\n", len(snap.findings))
	fmt.Fprintf(&b, "- Версия litagent: %s\n", mdText(ver))

	return b.String(), nil
}

func writeFindings(b *strings.Builder, list []rules.Finding, profile string) {
	names := ruleNames(profile)
	for _, f := range list {
		name := names[f.RuleID]
		if name == "" {
			name = f.RuleID
		}
		fmt.Fprintf(b, "- **%s** (`%s`, уровень %s)", mdText(name), f.RuleID, f.Level.String())
		if f.Section != "" {
			fmt.Fprintf(b, " · `#%s`", f.Section)
		}
		b.WriteString("\n")
		fmt.Fprintf(b, "  - было → стало: %s → %s\n", mdCode(f.Before), mdCode(f.After))
		if strings.TrimSpace(f.Context) != "" {
			fmt.Fprintf(b, "  - контекст: %s\n", mdCode(f.Context))
		}
		if strings.TrimSpace(f.AfterContext) != "" {
			fmt.Fprintf(b, "  - после: %s\n", mdCode(f.AfterContext))
		}
	}
	b.WriteString("\n")
}

func ruleNames(profile string) map[string]string {
	out := map[string]string{"sp-trim": "Обрезка пробелов по краям"}
	for _, m := range rules.CatalogFor(profile) {
		out[m.ID] = m.Name
	}
	return out
}

func categoryName(c string) string {
	switch c {
	case "typography":
		return "типографика"
	case "spacing":
		return "пробелы"
	case "punctuation":
		return "пунктуация"
	case "ocr":
		return "OCR/невидимые символы"
	case "spelling":
		return "орфография"
	case "structure":
		return "структура"
	}
	return c
}

type sectionReport struct {
	id    string
	title string
	level int
	paras int
}

func bookSections(b *model.Book) []sectionReport {
	var out []sectionReport
	var walk func(secs []*model.Section, level int)
	walk = func(secs []*model.Section, level int) {
		for _, s := range secs {
			if s == nil {
				continue
			}
			title := strings.Join(strings.Fields(model.BlocksText(s.Title)), " ")
			if title == "" {
				title = "Без названия"
			}
			out = append(out, sectionReport{
				id:    s.ID,
				title: title,
				level: level,
				paras: countBlocksParagraphs(s.Content),
			})
			walk(s.Children, level+1)
		}
	}
	for _, body := range b.Bodies {
		if body != nil {
			walk(body.Sections, 0)
		}
	}
	return out
}

func countBlocksParagraphs(blocks []model.Block) int {
	n := 0
	for _, blk := range blocks {
		switch v := blk.(type) {
		case *model.Paragraph:
			n++
		case *model.Cite:
			n += countBlocksParagraphs(v.Content)
		case *model.Epigraph:
			n += countBlocksParagraphs(v.Content)
		case *model.Annotation:
			n += countBlocksParagraphs(v.Content)
		}
	}
	return n
}

// vis makes non-breaking spaces visible in the Markdown snippets.
func vis(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", "␣")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func mdCode(s string) string {
	s = vis(s)
	if s == "" {
		return "—"
	}
	s = strings.ReplaceAll(s, "`", "'")
	return "`" + s + "`"
}

func mdText(s string) string {
	s = vis(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "`", "'")
	return s
}

func mdTable(s string) string {
	s = mdText(s)
	return strings.ReplaceAll(s, "|", "\\|")
}

func formatInt(n int64) string {
	// Group digits with a thin space for readability without locale imports.
	s := fmt.Sprintf("%d", n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, "\u202f")
	if neg {
		return "-" + out
	}
	return out
}

// writeReportTo builds the report for the currently open book and writes it
// atomically to out. The source book file itself is never overwritten.
func (a *App) writeReportTo(out string) (string, error) {
	a.mu.Lock()
	path := a.path
	a.mu.Unlock()
	if strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("не указан файл отчёта")
	}
	if path != "" && strings.EqualFold(cleanAbs(out), cleanAbs(path)) {
		return "", fmt.Errorf("нельзя перезаписать исходный файл книги отчётом")
	}
	md, err := a.buildReport()
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(out, []byte(md)); err != nil {
		return "", err
	}
	return out, nil
}

// ExportReport asks for a path with the save dialog and writes a Markdown
// report of the current run. Returns "" when the dialog is cancelled.
func (a *App) ExportReport() (string, error) {
	a.mu.Lock()
	book := a.book
	path := a.path
	a.mu.Unlock()
	if book == nil || path == "" {
		return "", fmt.Errorf("нет открытой книги")
	}
	title, _ := a.effectiveTitleAuthor(book)
	base := strings.TrimSpace(exportBaseName(title, path))
	if base == "" {
		base = "книга"
	}
	def := base + " — правки.md"
	out, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Сохранить отчёт о правках",
		DefaultFilename:  def,
		DefaultDirectory: filepath.Dir(path),
		Filters:          []runtime.FileFilter{{DisplayName: "Markdown (*.md)", Pattern: "*.md"}},
	})
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", nil // cancelled
	}
	if filepath.Ext(out) == "" {
		out += ".md"
	}
	return a.writeReportTo(out)
}
