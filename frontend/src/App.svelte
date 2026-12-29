<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import {
    Open,
    OpenPath,
    Reload,
    ResetRuleSet,
    Export,
    ExportReport,
    PreviewInfo,
    PreviewPage,
    CoverInfo,
    GenerateCover,
    ApplyCover,
    ClearCover,
    GetMetadata,
    SetMetadata,
    CleanTitleTags,
    SetCoverPlate,
    Version,
    CheckEPUB,
    FixEPUB,
  } from "../wailsjs/go/main/App";
  import type { main } from "../wailsjs/go/models";
  import { EventsOff, EventsOn, OnFileDrop, OnFileDropOff } from "../wailsjs/runtime/runtime";
  import Icon from "./lib/Icon.svelte";
  import LibraryView from "./components/LibraryView.svelte";
  import Rail from "./components/Rail.svelte";
  import FindingsView from "./components/FindingsView.svelte";
  import PreviewView from "./components/PreviewView.svelte";
  import CoverView from "./components/CoverView.svelte";
  import MetaView from "./components/MetaView.svelte";
  import CheckPanel from "./components/CheckPanel.svelte";
  import CommandPalette from "./components/CommandPalette.svelte";
  import HelpOverlay from "./components/HelpOverlay.svelte";
  import Toasts from "./components/Toasts.svelte";
  import { tip, tipLayer } from "./lib/tooltip";
  import { pushToast } from "./lib/toasts";
  import { applyTheme, onSystemThemeChange, readTheme } from "./lib/theme";
  import type { Theme } from "./lib/theme";
  import type { CheckReport, FixReport, PaletteCommand, View } from "./lib/types";

  let result: main.LoadResult | null = null;
  let mode: "library" | "editor" = "library";
  let libraryRef: LibraryView | null = null;
  let libSelectedFb2 = 0;
  let enabled = new Set<string>();
  let loading = false;
  let errorMsg = "";
  let statusMsg = "";
  let filterRule: string | null = null;
  let view: View = "findings";

  let previewPageCount = 0;
  let previewIndex = 0;
  let previewTitle = "";
  let previewHtmlPage = "";
  let previewJumpInput = "";
  let previewToc: main.PreviewTOCEntryView[] = [];

  let coverInfo: main.CoverInfoView | null = null;
  let genCoverUri = "";
  let plateEnabled = true;

  let meta: main.MetaEdit | null = null;
  let appVersion = "";

  let checkBusy = false;
  let check: CheckReport | null = null;
  let checkError = "";
  let lastCheckedPath = "";
  let checkClosed = false;

  let fixBusy = false;
  let fix: FixReport | null = null;
  let fixError = "";

  let theme: Theme = readTheme();
  let paletteOpen = false;
  let paletteQuery = "";
  let paletteIdx = 0;
  let helpOpen = false;
  let findingsRef: FindingsView | null = null;
  let unsubTheme: (() => void) | null = null;

  const VIEW_TITLES: Record<View, string> = {
    findings: "Правки",
    preview: "Превью",
    cover: "Обложка",
    meta: "Метаданные",
  };

  function plural(n: number, forms: [string, string, string]): string {
    const a = Math.abs(n) % 100;
    const b = a % 10;
    if (a > 10 && a < 20) return forms[2];
    if (b > 1 && b < 5) return forms[1];
    if (b === 1) return forms[0];
    return forms[2];
  }

  // The repair button is rendered next to a report; it is enabled only when
  // EPUBCheck actually found something fixable.
  $: fixable = !!check && check.fatal + check.error + check.warning > 0;
  $: fixTitle = fix
    ? "Уже исправлено — результат ниже"
    : fixBusy
      ? "Идёт исправление…"
      : fixable
        ? "Пересобрать книгу по правилам litagent: EPUB из библиотеки перезаписывается в папке книги, внешний файл сохраняется рядом как <имя>.litagent-fixed.epub"
        : "EPUBCheck проблем не нашёл — пересобирать нечего";

  $: if (statusMsg) {
    pushToast(statusMsg, "ok");
    statusMsg = "";
  }
  $: if (errorMsg) {
    pushToast(errorMsg, "err");
    errorMsg = "";
  }

  $: viewTitle = VIEW_TITLES[view];
  $: viewSub =
    view === "findings"
      ? !result
        ? ""
        : result.total > 0
          ? `${result.total} ${plural(result.total, ["правка", "правки", "правок"])} · правил включено ${enabled.size} из ${result.rules.length}`
          : "Правок нет"
      : view === "preview"
        ? previewTitle
        : view === "cover"
          ? "Сгенерировать из шаблона или оставить исходную"
          : "Изменения применяются при сборке EPUB";

  $: cardTitle = meta?.title?.trim() || result?.meta.title || "—";
  $: cardAuthor = meta?.authors?.split("\n")[0]?.trim() || result?.meta.author || "—";
  $: cardLang = meta?.lang?.trim() || result?.meta.lang || "";

  async function runEpubcheck(pathOverride: string | MouseEvent = "") {
    const preset = typeof pathOverride === "string" ? pathOverride : "";
    checkError = "";
    check = null;
    fix = null;
    fixError = "";
    checkClosed = false;
    try {
      // CheckEPUB returns the chosen path at once; the report arrives as an
      // event so the window stays responsive during the run.
      const path = await CheckEPUB(preset);
      if (!path) return; // cancelled
      lastCheckedPath = path;
      checkBusy = true;
    } catch (e) {
      checkError = String(e);
      checkBusy = false;
    }
  }

  // runFix rebuilds the checked file through the model (a library book is
  // overwritten in place, any other file gets <name>.litagent-fixed.epub next
  // to it) and re-checks it; results arrive as events.
  async function runFix() {
    if (!lastCheckedPath || !fixable || fixBusy || fix) return;
    fixError = "";
    fixBusy = true;
    try {
      await FixEPUB(lastCheckedPath);
    } catch (e) {
      fixError = String(e);
      fixBusy = false;
    }
  }

  async function openFixed() {
    if (!fix) return;
    try {
      applyLoaded(await OpenPath(fix.outPath));
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function showMeta() {
    view = "meta";
    if (!meta) {
      try {
        meta = await GetMetadata();
      } catch (e) {
        errorMsg = String(e);
      }
    }
  }

  async function saveMeta() {
    if (!meta) return;
    try {
      await SetMetadata(meta);
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function cleanTitle() {
    if (!meta) return;
    try {
      meta.title = await CleanTitleTags(meta.title);
      meta = meta;
      await saveMeta();
    } catch (e) {
      errorMsg = String(e);
    }
  }

  const DISPLAY_CAP = 500;

  async function showCover() {
    view = "cover";
    try {
      coverInfo = await CoverInfo();
      plateEnabled = coverInfo.plateEnabled;
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function generateCover(reshuffle: boolean) {
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      genCoverUri = await GenerateCover(reshuffle);
      coverInfo = await CoverInfo();
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function toggleApply() {
    errorMsg = "";
    statusMsg = "";
    try {
      if (coverInfo?.applied) await ClearCover();
      else await ApplyCover();
      coverInfo = await CoverInfo();
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function togglePlate(next: boolean) {
    plateEnabled = next;
    errorMsg = "";
    statusMsg = "";
    try {
      await SetCoverPlate(next);
      statusMsg = "Настройка сохранена";
    } catch (e) {
      errorMsg = String(e);
    }
  }

  function applyPreviewPage(p: { index: number; title: string; html: string }) {
    previewIndex = p.index;
    previewTitle = p.title;
    previewHtmlPage = p.html;
  }

  async function loadPreviewInfo() {
    try {
      const info = await PreviewInfo();
      previewPageCount = info.pageCount;
      previewToc = info.toc;
      applyPreviewPage(info.page);
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function loadPreviewPage(n: number) {
    if (n < 0 || n >= previewPageCount) return;
    try {
      applyPreviewPage(await PreviewPage(n));
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function openPreviewPage(n: number) {
    await loadPreviewPage(n);
  }

  function prevPage() {
    loadPreviewPage(previewIndex - 1);
  }

  function nextPage() {
    loadPreviewPage(previewIndex + 1);
  }

  function jumpToPage() {
    const n = parseInt(previewJumpInput, 10);
    if (!Number.isNaN(n)) loadPreviewPage(n - 1);
  }

  async function showPreview() {
    view = "preview";
    await loadPreviewInfo();
  }

  async function setView(v: View) {
    paletteOpen = false;
    helpOpen = false;
    if (v === "preview") await showPreview();
    else if (v === "cover") await showCover();
    else if (v === "meta") await showMeta();
    else view = v;
  }

  // applyLoaded makes a loaded book the current one and refreshes the active tab.
  async function applyLoaded(r: main.LoadResult) {
    result = r;
    enabled = new Set(r.rules.filter((x) => x.enabled).map((x) => x.id));
    filterRule = null;
    genCoverUri = "";
    coverInfo = null;
    meta = null;
    previewPageCount = 0;
    previewIndex = 0;
    previewTitle = "";
    previewHtmlPage = "";
    previewJumpInput = "";
    previewToc = [];
    check = null;
    checkError = "";
    checkClosed = false;
    fix = null;
    fixError = "";

    // подгрузить данные активного раздела под новую книгу
    if (view === "meta") await showMeta();
    else if (view === "preview") await loadPreviewInfo();
    else if (view === "cover") await showCover();
    // view === "findings" использует result напрямую — доп. загрузка не нужна
  }

  async function openFile() {
    if (loading) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const r = await Open();
      if (r) {
        await applyLoaded(r);
        mode = "editor";
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function openDropped(path: string) {
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const r = await OpenPath(path);
      if (r) {
        await applyLoaded(r);
        mode = "editor";
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function openLibraryBook(path: string, action: "open" | "preview" | "check") {
    if (loading) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      view = action === "preview" ? "preview" : "findings";
      const r = await OpenPath(path);
      if (r) {
        await applyLoaded(r);
        mode = "editor";
        if (action === "check") await runEpubcheck(path);
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  function backToLibrary() {
    paletteOpen = false;
    helpOpen = false;
    mode = "library";
  }

  function setLibSelectedFb2(n: number) {
    libSelectedFb2 = n;
  }

  async function reload() {
    if (!result) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const r = await Reload(Array.from(enabled));
      if (r) result = r;
      if (view === "preview") {
        const info = await PreviewInfo();
        previewPageCount = info.pageCount;
        previewToc = info.toc;
        const target = Math.min(previewIndex, Math.max(previewPageCount - 1, 0));
        if (target <= 0) applyPreviewPage(info.page);
        else await loadPreviewPage(target);
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function toggleRule(id: string) {
    if (enabled.has(id)) enabled.delete(id);
    else enabled.add(id);
    enabled = new Set(enabled);
    await reload();
  }

  // toggleAllRules switches every rule at once (the master checkbox in the
  // sidebar): all off = raw source text, all on = every correction applied.
  async function toggleAllRules() {
    if (!result) return;
    if (allRulesOn) enabled = new Set();
    else enabled = new Set(result.rules.map((r) => r.id));
    await reload();
  }

  $: allRulesOn = !!result && result.rules.length > 0 && result.rules.every((r) => enabled.has(r.id));
  $: rulesPartial =
    !!result &&
    result.rules.some((r) => enabled.has(r.id)) &&
    result.rules.some((r) => !enabled.has(r.id));

  // Persist the metadata form before an export/report: the form saves on change
  // (blur), which may not have fired yet when Export is triggered (e.g. Ctrl+E
  // while the title input still has focus).
  async function flushMeta(): Promise<void> {
    if (!meta) return;
    await SetMetadata(meta);
  }

  async function exportEpub() {
    if (loading || !result) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      await flushMeta();
      const out = await Export();
      if (out) statusMsg = "Сохранено: " + out;
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function exportReport() {
    if (loading || !result) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      await flushMeta();
      const out = await ExportReport();
      if (out) statusMsg = "Отчёт сохранён: " + out;
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  async function resetRules() {
    if (loading || !result) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const r = await ResetRuleSet();
      if (r) {
        result = r;
        enabled = new Set(r.rules.filter((x) => x.enabled).map((x) => x.id));
        filterRule = null;
      }
      statusMsg = "Набор правил сброшен к стандартным";
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  function selectRule(id: string) {
    filterRule = filterRule === id ? null : id;
  }

  $: shown = result
    ? filterRule
      ? result.findings.filter((f) => f.ruleId === filterRule)
      : result.findings
    : [];
  $: shownCapped = shown.slice(0, DISPLAY_CAP);
  $: selectedRuleCount = result && filterRule ? result.rules.find((r) => r.id === filterRule)?.count ?? 0 : 0;
  $: filterRuleName = filterRule && result ? result.rules.find((r) => r.id === filterRule)?.name ?? filterRule : null;

  /* ================= тема ================= */
  function setTheme(t: Theme) {
    theme = t;
    applyTheme(t);
  }

  /* ================= палитра команд ================= */
  const themeCommands = [
    { id: "theme:auto", title: "Тема: как в системе", icon: "monitor", hint: "", enabled: true },
    { id: "theme:light", title: "Тема: светлая «Бумага»", icon: "sun", hint: "", enabled: true },
    { id: "theme:dark", title: "Тема: тёмная", icon: "moon", hint: "", enabled: true },
    { id: "help", title: "Горячие клавиши", icon: "help", hint: "?", enabled: true },
  ];
  const libraryCommands = [
    { id: "lib:add-files", title: "Добавить файлы в библиотеку…", icon: "plus", hint: "", enabled: true },
    { id: "lib:add-folder", title: "Добавить папку с книгами…", icon: "folder-plus", hint: "", enabled: true },
    { id: "lib:rescan", title: "Обновить библиотеку", icon: "rotate", hint: "", enabled: true },
    { id: "lib:view-grid", title: "Вид: обложками (сетка)", icon: "grid", hint: "", enabled: true },
    { id: "lib:view-list", title: "Вид: списком", icon: "list", hint: "", enabled: true },
    { id: "lib:slice:all", title: "Срез: Все книги", icon: "library", hint: "", enabled: true },
    { id: "lib:slice:authors", title: "Срез: Авторы", icon: "users", hint: "", enabled: true },
    { id: "lib:slice:series", title: "Срез: Серии", icon: "bookmark", hint: "", enabled: true },
    { id: "lib:slice:storage", title: "Срез: Хранилище", icon: "folder", hint: "", enabled: true },
    { id: "lib:slice:need-convert", title: "Срез: Нужна конвертация", icon: "convert", hint: "", enabled: true },
    { id: "lib:slice:no-cover", title: "Срез: Без обложки", icon: "image", hint: "", enabled: true },
    { id: "lib:slice:warned", title: "Срез: С замечаниями", icon: "alert", hint: "", enabled: true },
    { id: "lib:slice:processed", title: "Срез: Обработано", icon: "check-circle", hint: "", enabled: true },
    { id: "lib:slice:unprocessed", title: "Срез: Не обработано", icon: "x", hint: "", enabled: true },
    { id: "lib:convert-selected", title: "Конвертировать выбранные в EPUB", icon: "convert", hint: "", enabled: libSelectedFb2 > 0 },
    { id: "lib:open", title: "Открыть FB2/EPUB в редакторе…", icon: "folder-open", hint: "Ctrl+O", enabled: !loading },
  ];
  const editorCommands = [
    { id: "back-lib", title: "← Библиотека", icon: "chev-left", hint: "", enabled: true },
    { id: "open", title: "Открыть другую книгу…", icon: "folder-open", hint: "Ctrl+O", enabled: !loading },
    { id: "export", title: "Собрать EPUB…", icon: "save", hint: "Ctrl+E", enabled: !!result && !loading },
    { id: "report", title: "Сохранить отчёт о правках…", icon: "doc", hint: "", enabled: !!result && !loading },
    { id: "check", title: "Проверить EPUB…", icon: "shield", hint: "", enabled: !checkBusy && !fixBusy },
    { id: "fix", title: "Исправить (пересобрать)", icon: "rotate", hint: "", enabled: fixable && !fix && !fixBusy },
    { id: "view:findings", title: "Раздел: Правки", icon: "list", hint: "1", enabled: !!result },
    { id: "view:preview", title: "Раздел: Превью", icon: "eye", hint: "2", enabled: !!result },
    { id: "view:cover", title: "Раздел: Обложка", icon: "image", hint: "3", enabled: !!result },
    { id: "view:meta", title: "Раздел: Метаданные", icon: "doc", hint: "4", enabled: !!result },
  ];
  $: allCommands = (mode === "library" ? libraryCommands : editorCommands).concat(themeCommands) as PaletteCommand[];
  $: palQuery = paletteQuery.trim().toLowerCase();
  $: palFiltered = allCommands.filter((c) => !palQuery || c.title.toLowerCase().includes(palQuery));
  $: palActive = palFiltered.filter((c) => c.enabled);
  $: palActiveId = palActive.length ? palActive[Math.min(paletteIdx, palActive.length - 1)].id : null;

  function togglePalette() {
    if (paletteOpen) {
      paletteOpen = false;
      return;
    }
    paletteOpen = true;
    helpOpen = false;
    paletteQuery = "";
    paletteIdx = 0;
  }

  function onPaletteQuery(q: string) {
    paletteQuery = q;
    paletteIdx = 0;
  }

  function movePalette(delta: number) {
    const n = palActive.length;
    if (!n) return;
    paletteIdx = (Math.min(paletteIdx, n - 1) + delta + n) % n;
  }

  function runCommand(id: string) {
    paletteOpen = false;
    if (id === "back-lib") {
      backToLibrary();
    } else if (id === "lib:add-files") {
      libraryRef?.addFiles();
    } else if (id === "lib:add-folder") {
      libraryRef?.addFolder();
    } else if (id === "lib:rescan") {
      libraryRef?.rescan();
    } else if (id === "lib:view-grid") {
      libraryRef?.setViewModeSpec("grid");
    } else if (id === "lib:view-list") {
      libraryRef?.setViewModeSpec("list");
    } else if (id.startsWith("lib:slice:")) {
      libraryRef?.setSliceSpec(id.slice("lib:slice:".length) as any);
    } else if (id === "lib:convert-selected") {
      libraryRef?.convertSelected();
    } else if (id === "lib:open") {
      openFile();
    } else if (id === "open") {
      openFile();
    } else if (id === "export") {
      exportEpub();
    } else if (id === "report") {
      exportReport();
    } else if (id === "check") {
      runEpubcheck();
    } else if (id === "fix") {
      runFix();
    } else if (id.startsWith("view:")) {
      setView(id.slice(5) as View);
    } else if (id.startsWith("theme:")) {
      setTheme(id.slice(6) as Theme);
    } else if (id === "help") {
      helpOpen = true;
    }
  }

  /* ================= горячие клавиши ================= */
  function isTyping(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    if (!el || !el.tagName) return false;
    return el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable;
  }

  function onKeydown(e: KeyboardEvent) {
    const key = e.key;
    const ctrl = e.ctrlKey || e.metaKey;

    if (ctrl && e.code === "KeyK") {
      e.preventDefault();
      togglePalette();
      return;
    }
    if (key === "Escape") {
      if (paletteOpen) {
        paletteOpen = false;
        return;
      }
      if (helpOpen) helpOpen = false;
      return;
    }
    if (paletteOpen) {
      if (key === "ArrowDown" || key === "ArrowUp") {
        e.preventDefault();
        movePalette(key === "ArrowDown" ? 1 : -1);
        return;
      }
      if (key === "Enter") {
        e.preventDefault();
        const cur = palActive[Math.min(paletteIdx, Math.max(palActive.length - 1, 0))];
        if (cur) runCommand(cur.id);
      }
      return;
    }
    if (helpOpen) return;
    if (ctrl && e.code === "KeyO") {
      e.preventDefault();
      openFile();
      return;
    }
    if (ctrl && e.code === "KeyE") {
      e.preventDefault();
      if (mode === "editor") exportEpub();
      return;
    }
    if (isTyping(e.target)) return;
    if (key === "?") {
      e.preventDefault();
      helpOpen = true;
      return;
    }
    if (mode !== "editor" || !result) return;
    if (key === "1" || key === "2" || key === "3" || key === "4") {
      setView((["findings", "preview", "cover", "meta"] as View[])[Number(key) - 1]);
      return;
    }
    if (key === "/" && view === "findings") {
      e.preventDefault();
      findingsRef?.focusSearch();
    }
  }

  onMount(async () => {
    EventsOn("epubcheck:done", (rep: CheckReport) => {
      check = rep;
      checkBusy = false;
    });
    EventsOn("epubcheck:failed", (msg: string) => {
      checkError = String(msg);
      checkBusy = false;
    });
    EventsOn("epubcheck:fixed", (res: FixReport) => {
      fix = res;
      fixBusy = false;
    });
    EventsOn("epubcheck:fixfailed", (msg: string) => {
      fixError = String(msg);
      fixBusy = false;
    });

    applyTheme(theme);
    unsubTheme = onSystemThemeChange(() => {
      if (theme === "auto") applyTheme("auto");
    });

    window.addEventListener("keydown", onKeydown);

    OnFileDrop(
      async (_x: number, _y: number, paths: string[]) => {
        if (!paths || paths.length === 0 || loading) return;
        if (mode === "library") {
          libraryRef?.importPaths(paths);
          return;
        }
        const folders = paths.filter((x) => !/\.(fb2|epub)$/i.test(x));
        const file = paths.find((x) => /\.(fb2|epub)$/i.test(x));
        if (folders.length) {
          mode = "library";
          libraryRef?.importPaths(folders);
        }
        if (file) {
          await openDropped(file);
        } else if (!folders.length) {
          pushToast("Поддерживаются папки и файлы .fb2/.epub", "err");
        }
      },
      true
    );

    try {
      appVersion = await Version();
    } catch (e) {
      // non-critical: leave appVersion empty
    }
  });

  onDestroy(() => {
    EventsOff("epubcheck:done", "epubcheck:failed", "epubcheck:fixed", "epubcheck:fixfailed");
    OnFileDropOff();
    window.removeEventListener("keydown", onKeydown);
    if (unsubTheme) unsubTheme();
  });
</script>

<LibraryView
  bind:this={libraryRef}
  active={mode === "library"}
  version={appVersion}
  {theme}
  modalOpen={paletteOpen || helpOpen}
  onTheme={setTheme}
  onHelp={() => (helpOpen = true)}
  onOpenBook={openLibraryBook}
  onSelectionChange={setLibSelectedFb2}
/>

{#if mode === "editor" && result}
  <div class="shell">
    <Rail
      version={appVersion}
      title={cardTitle}
      author={cardAuthor}
      lang={cardLang}
      chapters={result.meta.sections}
      total={result.total}
      processed={result.processed}
      {view}
      {theme}
      onView={setView}
      onTheme={setTheme}
      onHelp={() => (helpOpen = true)}
      onBack={backToLibrary}
    />

    <div class="workspace-main">
      <header class="topbar">
        <div class="topbar-title">
          <h1>{viewTitle}</h1>
          <div class="topbar-sub">{viewSub}</div>
        </div>
        <div class="topbar-actions">
          {#if loading}
            <span class="status"><span class="spinner"></span>обработка…</span>
          {/if}
          <button
            type="button"
            class="icon-btn"
            disabled={loading}
            aria-label="Открыть другую книгу"
            use:tip={"Открыть другую книгу · Ctrl+O"}
            on:click={openFile}
          ><Icon name="folder-open" /></button>
          <button
            type="button"
            class="btn"
            disabled={checkBusy || fixBusy}
            use:tip={"Выбрать EPUB-файл и проверить его официальным валидатором EPUBCheck 5.3.0"}
            on:click={runEpubcheck}
          >
            <Icon name="shield" />{checkBusy ? "Проверка…" : "Проверить EPUB…"}
          </button>
          <button
            type="button"
            class="btn btn-primary"
            disabled={loading}
            use:tip={"Собрать книгу в EPUB 3.3 и сохранить в выбранный файл · Ctrl+E"}
            on:click={exportEpub}
          >
            <Icon name="save" />Собрать EPUB…
          </button>
        </div>
      </header>

      <CheckPanel
        {check}
        {checkBusy}
        {checkError}
        {fix}
        {fixBusy}
        {fixError}
        {fixable}
        {fixTitle}
        {lastCheckedPath}
        closed={checkClosed}
        onFix={runFix}
        onOpenFixed={openFixed}
        onClose={() => (checkClosed = true)}
      />

      <main class="content">
        {#if view === "findings"}
          <FindingsView
            bind:this={findingsRef}
            {result}
            {enabled}
            {filterRule}
            {filterRuleName}
            {shown}
            {shownCapped}
            {selectedRuleCount}
            {allRulesOn}
            {rulesPartial}
            rulesSaved={!!result.ruleSetSaved}
            onToggleRule={toggleRule}
            onToggleAll={toggleAllRules}
            onSelectRule={selectRule}
            onClearFilter={() => (filterRule = null)}
            onReport={exportReport}
            onResetRules={resetRules}
          />
        {:else if view === "preview"}
          <PreviewView
            {previewPageCount}
            {previewIndex}
            {previewTitle}
            {previewHtmlPage}
            {previewToc}
            bind:previewJumpInput
            onOpenPage={openPreviewPage}
            onPrev={prevPage}
            onNext={nextPage}
            onJump={jumpToPage}
          />
        {:else if view === "cover"}
          <CoverView
            {coverInfo}
            {genCoverUri}
            {plateEnabled}
            {loading}
            onGenerate={generateCover}
            onTogglePlate={togglePlate}
            onToggleApply={toggleApply}
          />
        {:else}
          <MetaView {meta} onSave={saveMeta} onCleanTitle={cleanTitle} />
        {/if}
      </main>
    </div>
  </div>
{/if}

{#if paletteOpen}
  <CommandPalette
    commands={palFiltered}
    activeId={palActiveId}
    query={paletteQuery}
    onQuery={onPaletteQuery}
    onRun={runCommand}
    onClose={() => (paletteOpen = false)}
  />
{/if}

{#if helpOpen}
  <HelpOverlay mode={mode} onClose={() => (helpOpen = false)} />
{/if}

<Toasts />

<div class="drop-overlay">
  <div class="drop-card">
    <div class="glyph"><Icon name={mode === "library" ? "plus" : "book"} size={28} /></div>
    {#if mode === "library"}
      <b>Отпустите, чтобы добавить книги в библиотеку</b>
      <span>Файлы и папки с .fb2 и .epub будут скопированы и разложены по авторам</span>
    {:else}
      <b>Отпустите, чтобы открыть книгу</b>
      <span>Файл .fb2/.epub откроется в редакторе · папка будет импортирована в библиотеку</span>
    {/if}
  </div>
</div>

<div id="tip" class="tip" role="tooltip" use:tipLayer></div>

<style>
  .shell { display: grid; grid-template-columns: 212px 1fr; height: 100vh; }
  .workspace-main { display: flex; flex-direction: column; min-width: 0; min-height: 0; background: var(--bg); }
  .topbar {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 13px 24px;
    border-bottom: 1px solid var(--border);
    flex: none;
  }
  .topbar-title { min-width: 0; }
  .topbar h1 { font-size: 19px; margin: 0; letter-spacing: -.015em; font-weight: 700; }
  .topbar-sub { color: var(--muted); font-size: 12.5px; margin-top: 1px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .topbar-actions { margin-left: auto; display: flex; gap: 8px; align-items: center; flex: none; }
  .status { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); font-size: 12.5px; white-space: nowrap; }
  .content { flex: 1; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
</style>
