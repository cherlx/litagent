package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"litagent/core/epub"
	"litagent/core/rules"
)

func newIsolatedApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("LITAGENT_DATA", filepath.Join(t.TempDir(), "data"))
	t.Setenv("LITAGENT_LIBRARY", filepath.Join(t.TempDir(), "library"))
	return NewApp()
}

func TestReportContainsSectionsAndFixes(t *testing.T) {
	a := newIsolatedApp(t)
	res, err := a.loadPath(dirtyRUFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	if res.Profile != rules.LangRU {
		t.Fatalf("profile = %q", res.Profile)
	}
	build := func(now time.Time, ver string) string {
		md, err := a.buildReportAt(now, ver)
		if err != nil {
			t.Fatalf("buildReportAt: %v", err)
		}
		return md
	}
	now := time.Date(2026, 12, 29, 10, 30, 0, 0, time.UTC)
	md := build(now, "v9.9.9")

	for _, want := range []string{
		"# Отчёт о правках — Грязная книга",
		"- Автор: Иван Тестов",
		"- Исходный файл: `" + dirtyRUFB2 + "`",
		"- Дата отчёта: 29.12.2026",
		"- Версия litagent: v9.9.9",
		"## Как правилось",
		"Языковой профиль: русский (`ru`)",
		"Правил включено: ",
		"Правок применено: ",
		"Guard отклонил правок: ",
		"По категориям: ",
		"орфография — ",
		"## Главы",
		"| Глава первая |",
		"↳ Раздел первый",
		"| Глава вторая |",
		"## Правки по главам",
		"### Глава первая",
		"**Латиница вместо кириллицы в слове** (`mixed-script`, уровень B)",
		"было → стало: `cказал` → `сказал`",
		"контекст: `",
		"после: `",
		"**Кавычки-ёлочки «…»** (`quotes`, уровень B)",
		"## Оставлено без изменений",
		"### Отключённые правила",
		"_Все правила профиля включены._",
		"### Предупреждения о структуре исходника",
		"Изображений без файла",
		"## После сборки",
		"_Экспорт EPUB в этой сессии ещё не выполнялся._",
		"## Технические сведения",
		"- Глав: ",
		"- Правок: ",
		"- Версия litagent: v9.9.9",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report missing %q\n--- report ---\n%s", want, md)
		}
	}

	// Deterministic body for the same inputs.
	if md2 := build(now, "v9.9.9"); md2 != md {
		t.Error("report is not deterministic for identical inputs")
	}
	// Only the date/version lines depend on now/ver.
	md3 := build(now.AddDate(0, 0, 1), "v9.9.9")
	if strings.Replace(md3, "Дата отчёта: 30.12.2026", "Дата отчёта: 29.12.2026", 1) != md {
		t.Error("date is the only part that should change with another day")
	}

	// After an export the "После сборки" block carries residual notices.
	out := filepath.Join(t.TempDir(), "out.epub")
	if _, err := a.exportTo(out); err != nil {
		t.Fatalf("exportTo: %v", err)
	}
	mdAfter := build(now, "v9.9.9")
	if strings.Contains(mdAfter, "Экспорт EPUB в этой сессии ещё не выполнялся") {
		t.Error("residual block still says export did not happen")
	}
	for _, want := range []string{
		"(`glued_caps`)",
		"(`no_end`)",
		"подсказки, а не ошибки",
	} {
		if !strings.Contains(mdAfter, want) {
			t.Errorf("post-export report missing %q\n%s", want, mdAfter)
		}
	}
	// Residual counts must match a fresh scan of the exported EPUB.
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	reparsed, err := epub.Parse(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	wantCounts := residualCounts(reparsed)
	a.mu.Lock()
	gotCounts := a.lastRun.residual
	a.mu.Unlock()
	for kind, want := range wantCounts {
		if gotCounts[kind] != want {
			t.Errorf("residual[%s] = %d, want %d", kind, gotCounts[kind], want)
		}
	}
}

func TestReportShowsDisabledRulesAndWarnings(t *testing.T) {
	a := newIsolatedApp(t)
	res, err := a.loadPath(dirtyRUFB2)
	if err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	// Run with only quotes disabled (direct run, without saving a ruleset).
	enabled := make([]string, 0, len(res.Rules))
	for _, r := range res.Rules {
		if r.ID != "quotes" {
			enabled = append(enabled, r.ID)
		}
	}
	if _, err := a.run(enabled); err != nil {
		t.Fatalf("run: %v", err)
	}
	md, err := a.buildReportAt(time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "### Отключённые правила") || !strings.Contains(md, "- Кавычки-ёлочки «…» (`quotes`)") {
		t.Errorf("disabled rule missing from report\n%s", md)
	}
	if strings.Contains(md, "_Все правила профиля включены._") {
		t.Error("report claims all rules enabled while quotes is disabled")
	}
	// Findings from the disabled rule must be absent, and the warnings block
	// must still carry the lint warnings.
	if strings.Contains(md, "**Кавычки-ёлочки «…»** (`quotes`") {
		t.Error("disabled rule findings leaked into report")
	}
	if !strings.Contains(md, "- Изображений без файла") {
		t.Errorf("lint warning not rendered as a clean bullet\n%s", md)
	}
}

func TestWriteReportToWritesFileAndProtectsSource(t *testing.T) {
	a := newIsolatedApp(t)
	if _, err := a.loadPath(dirtyRUFB2); err != nil {
		t.Fatalf("loadPath: %v", err)
	}
	before, err := os.ReadFile(dirtyRUFB2)
	if err != nil {
		t.Fatal(err)
	}
	// Overwriting the source book with the report is refused.
	if _, err := a.writeReportTo(dirtyRUFB2); err == nil {
		t.Fatal("writeReportTo allowed overwriting the source book")
	}
	after, _ := os.ReadFile(dirtyRUFB2)
	if string(before) != string(after) {
		t.Fatal("source fixture was modified by refused writeReportTo")
	}
	out := filepath.Join(t.TempDir(), "report.md")
	got, err := a.writeReportTo(out)
	if err != nil {
		t.Fatalf("writeReportTo: %v", err)
	}
	if got != out {
		t.Errorf("returned path = %q, want %q", got, out)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	md := string(data)
	if !strings.HasPrefix(md, "# Отчёт о правках — Грязная книга") {
		t.Errorf("written report has wrong header: %q", md[:minInt(len(md), 80)])
	}
	// No temp files left behind.
	entries, _ := os.ReadDir(filepath.Dir(out))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
