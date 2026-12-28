<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import {
    Open,
    OpenPath,
    Reload,
    Export,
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
  import EmptyState from "./components/EmptyState.svelte";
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
        ? "Пересобрать книгу по правилам litagent: файл ляжет рядом как <имя>.litagent-fixed.epub, исходник не изменится"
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

  async function runEpubcheck() {
    checkError = "";
    check = null;
    fix = null;
    fixError = "";
    checkClosed = false;
    try {
      // CheckEPUB returns the chosen path at once; the report arrives as an
      // event so the window stays responsive during the run.
      const path = await CheckEPUB("");
      if (!path) return; // cancelled
      lastCheckedPath = path;
      checkBusy = true;
    } catch (e) {
      checkError = String(e);
      checkBusy = false;
    }
  }

  // runFix rebuilds the checked file through the model (written next to it as
  // <name>.litagent-fixed.epub) and re-checks it; results arrive as events.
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
      if (r) await applyLoaded(r);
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
      if (r) await applyLoaded(r);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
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

  async function exportEpub() {
    if (loading || !result) return;
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const out = await Export();
      if (out) statusMsg = "Сохранено: " + out;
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
  $: allCommands = [
    { id: "open", title: result ? "Открыть другую книгу…" : "Открыть FB2/EPUB…", icon: "folder-open", hint: "Ctrl+O", enabled: !loading },
    { id: "export", title: "Собрать EPUB…", icon: "save", hint: "Ctrl+E", enabled: !!result && !loading },
    { id: "check", title: "Проверить EPUB…", icon: "shield", hint: "", enabled: !checkBusy && !fixBusy },
    { id: "fix", title: "Исправить (пересобрать)", icon: "rotate", hint: "", enabled: fixable && !fix && !fixBusy },
    { id: "view:findings", title: "Раздел: Правки", icon: "list", hint: "1", enabled: !!result },
    { id: "view:preview", title: "Раздел: Превью", icon: "eye", hint: "2", enabled: !!result },
    { id: "view:cover", title: "Раздел: Обложка", icon: "image", hint: "3", enabled: !!result },
    { id: "view:meta", title: "Раздел: Метаданные", icon: "doc", hint: "4", enabled: !!result },
    { id: "theme:auto", title: "Тема: как в системе", icon: "monitor", hint: "", enabled: true },
    { id: "theme:light", title: "Тема: светлая «Бумага»", icon: "sun", hint: "", enabled: true },
    { id: "theme:dark", title: "Тема: тёмная", icon: "moon", hint: "", enabled: true },
    { id: "help", title: "Горячие клавиши", icon: "help", hint: "?", enabled: true },
  ] as PaletteCommand[];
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
    if (id === "open") {
      openFile();
    } else if (id === "export") {
      exportEpub();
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
      exportEpub();
      return;
    }
    if (isTyping(e.target)) return;
    if (key === "?") {
      e.preventDefault();
      helpOpen = true;
      return;
    }
    if (!result) return;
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
      (_x: number, _y: number, paths: string[]) => {
        if (!paths || paths.length === 0 || loading) return;
        const p = paths.find((x) => /\.(fb2|epub)$/i.test(x));
        if (!p) {
          pushToast("Поддерживаются только .fb2 и .epub", "err");
          return;
        }
        openDropped(p);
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

{#if !result}
  <EmptyState {loading} version={appVersion} {theme} onOpen={openFile} onTheme={setTheme} />
{:else}
  <div class="shell">
    <Rail
      version={appVersion}
      title={cardTitle}
      author={cardAuthor}
      lang={cardLang}
      chapters={result.meta.sections}
      total={result.total}
      {view}
      {theme}
      onView={setView}
      onTheme={setTheme}
      onHelp={() => (helpOpen = true)}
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
            onToggleRule={toggleRule}
            onToggleAll={toggleAllRules}
            onSelectRule={selectRule}
            onClearFilter={() => (filterRule = null)}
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
  <HelpOverlay onClose={() => (helpOpen = false)} />
{/if}

<Toasts />

<div class="drop-overlay">
  <div class="drop-card">
    <div class="glyph"><Icon name="book" size={28} /></div>
    <b>Отпустите, чтобы открыть книгу</b>
    <span>Поддерживаются .fb2 и .epub</span>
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
