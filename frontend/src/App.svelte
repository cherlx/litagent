<script lang="ts">
  import { Open, OpenPath, Reload, Export, PreviewInfo, PreviewPage, CoverInfo, GenerateCover, ApplyCover, ClearCover, GetMetadata, SetMetadata, CleanTitleTags, GetCoverPlate, SetCoverPlate, Version, CheckEPUB, FixEPUB } from "../wailsjs/go/main/App";
  import type { main } from "../wailsjs/go/models";
  import { onDestroy, onMount } from "svelte";
  import { EventsOff, EventsOn } from "../wailsjs/runtime/runtime";

  // Event payloads are not part of the generated bindings, so the EPUBCheck
  // report shape is declared here (mirrors epubcheck.Report in Go).
  type CheckIssue = { severity: string; id: string; message: string; path: string; line: number; column: number };
  type CheckReport = {
    version: string; file: string; fatal: number; error: number; warning: number; usage: number; issues: CheckIssue[];
  };
  // Payload of the "epubcheck:fixed" event (mirrors main.FixEPUBResult).
  type FixReport = { outPath: string; after: CheckReport | null; warnings: string[] };

  let result: main.LoadResult | null = null;
  let enabled = new Set<string>();
  let loading = false;
  let errorMsg = "";
  let statusMsg = "";
  let filterRule: string | null = null;
  let view: "findings" | "preview" | "cover" | "meta" = "findings";

  let previewPageCount = 0;
  let previewIndex = 0;
  let previewTitle = "";
  let previewHtmlPage = "";
  let previewJumpInput = "";
  let previewToc: main.PreviewTOCEntryView[] = [];
  let previewMode: "toc" | "page" = "toc";

  let coverInfo: main.CoverInfoView | null = null;
  let genCoverUri = "";
  let plateEnabled = true;

  let meta: main.MetaEdit | null = null;
  let appVersion = "";

  let checkBusy = false;
  let check: CheckReport | null = null;
  let checkError = "";
  let lastCheckedPath = "";

  let fixBusy = false;
  let fix: FixReport | null = null;
  let fixError = "";

  // The repair button is always rendered next to a report; it is enabled only
  // when EPUBCheck actually found something fixable.
  $: fixable = !!check && check.fatal + check.error + check.warning > 0;
  $: fixTitle = fix
    ? "Уже исправлено — результат ниже"
    : fixBusy
      ? "Идёт исправление…"
      : fixable
        ? "Пересобрать книгу по правилам litagent: файл ляжет рядом как <имя>.litagent-fixed.epub, исходник не изменится"
        : "EPUBCheck проблем не нашёл — пересобирать нечего";

  async function runEpubcheck() {
    checkError = "";
    check = null;
    fix = null;
    fixError = "";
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
    if (!lastCheckedPath || !fixable || fixBusy) return;
    fixError = "";
    fix = null;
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
    try {
      appVersion = await Version();
    } catch (e) {
      // non-critical: leave appVersion empty
    }
  });

  onDestroy(() => {
    EventsOff("epubcheck:done", "epubcheck:failed", "epubcheck:fixed", "epubcheck:fixfailed");
  });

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

  async function togglePlate() {
    errorMsg = "";
    statusMsg = "";
    try {
      await SetCoverPlate(plateEnabled);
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
      previewMode = "toc";
      applyPreviewPage(info.page);
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function loadPreviewPage(n: number) {
    if (n < 0 || n >= previewPageCount) return;
    previewMode = "page";
    try {
      applyPreviewPage(await PreviewPage(n));
    } catch (e) {
      errorMsg = String(e);
    }
  }

  async function openPreviewPage(n: number) {
    previewMode = "page";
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
    previewMode = "toc";
    check = null;
    checkError = "";
    fix = null;
    fixError = "";

    // подгрузить данные активной вкладки под новую книгу
    if (view === "meta") await showMeta();
    else if (view === "preview") await loadPreviewInfo();
    else if (view === "cover") await showCover();
    // view === "findings" использует result напрямую — доп. загрузка не нужна
  }

  async function openFile() {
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
        if (previewMode === "page") {
          const target = Math.min(previewIndex, Math.max(previewPageCount - 1, 0));
          if (target <= 0) applyPreviewPage(info.page);
          else await loadPreviewPage(target);
        }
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

  // indeterminate keeps the master checkbox in a "partially on" state when only
  // some rules are enabled.
  function indeterminate(node: HTMLInputElement, value: boolean) {
    node.indeterminate = value;
    return {
      update(v: boolean) {
        node.indeterminate = v;
      },
    };
  }

  $: allRulesOn = !!result && result.rules.length > 0 && result.rules.every((r) => enabled.has(r.id));
  $: rulesPartial =
    !!result &&
    result.rules.some((r) => enabled.has(r.id)) &&
    result.rules.some((r) => !enabled.has(r.id));

  async function exportEpub() {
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

  function ctxParts(ctx: string) {
    const a = ctx.indexOf("⟦");
    const b = ctx.indexOf("⟧");
    if (a < 0 || b < 0) return { pre: ctx, mid: "", post: "" };
    return { pre: ctx.slice(0, a), mid: ctx.slice(a + 1, b), post: ctx.slice(b + 1) };
  }

  $: shown = result
    ? filterRule
      ? result.findings.filter((f) => f.ruleId === filterRule)
      : result.findings
    : [];
  $: shownCapped = shown.slice(0, DISPLAY_CAP);
  $: selectedRuleCount = result && filterRule ? result.rules.find((r) => r.id === filterRule)?.count ?? 0 : 0;
</script>

<header>
  <div class="toolbar">
    <div class="brand">litagent {#if appVersion}<span class="ver">{appVersion}</span>{/if}</div>
    <button on:click={openFile} disabled={loading}>Открыть FB2/EPUB…</button>
    <button on:click={exportEpub} disabled={loading || !result}>Собрать EPUB…</button>
    <button on:click={runEpubcheck} disabled={checkBusy} title="Проверить EPUB официальным валидатором EPUBCheck 5.3.0">
      {checkBusy ? "Проверка…" : "Проверить EPUB…"}
    </button>
    {#if result}
      <span class="tabs">
        <button class:tab-active={view === "findings"} on:click={() => (view = "findings")}>Правки</button>
        <button class:tab-active={view === "preview"} on:click={showPreview}>Превью</button>
        <button class:tab-active={view === "cover"} on:click={showCover}>Обложка</button>
        <button class:tab-active={view === "meta"} on:click={showMeta}>Метаданные</button>
      </span>
    {/if}
    <div class="spacer"></div>
    {#if loading}<span class="status">обработка…</span>{/if}
    {#if statusMsg}<span class="status ok">{statusMsg}</span>{/if}
    {#if errorMsg}<span class="status err">{errorMsg}</span>{/if}
  </div>
  {#if result}<div class="file" title={result.name}>{result.name}</div>{/if}
</header>

{#if checkError}
  <div class="warnings">
    <b>EPUBCheck недоступен:</b> {checkError}
  </div>
{/if}

{#if check}
  <div class="warnings">
    <b>EPUBCheck {check.version}:</b>
    {check.fatal} fatal, {check.error} ошибок, {check.warning} предупреждений, {check.usage} замечаний
    {#if check.issues.length > 0}
      <ul>
        {#each check.issues.slice(0, 50) as issue}
          <li>[{issue.severity}] {issue.id}: {issue.message}{#if issue.path} — {issue.path}{#if issue.line} ({issue.line}){/if}{/if}</li>
        {/each}
      </ul>
      {#if check.issues.length > 50}
        <div>Показаны первые 50 из {check.issues.length}.</div>
      {/if}
    {/if}
  </div>
{/if}

{#if check}
  <div class="warnings">
    <button class="small" on:click={runFix} disabled={fixBusy || !!fix || !fixable} title={fixTitle}>
      {fixBusy ? "Исправление…" : "Исправить (пересобрать)"}
    </button>
    {#if fixable && !fix}
      Пересобрать книгу через litagent: результат ляжет рядом как
      <b>.litagent-fixed.epub</b>, исходный файл не изменится.
    {/if}
  </div>
{/if}

{#if fixError}
  <div class="warnings"><b>Не удалось исправить:</b> {fixError}</div>
{/if}

{#if fix}
  <div class="warnings">
    <b>Исправлено:</b> {fix.outPath}
    {#if fix.after}
      {#if fix.after.fatal + fix.after.error > 0}
        <div>
          После пересборки осталось {fix.after.fatal + fix.after.error} проблем — их воспроизводит сам сборщик,
          это баг litagent: сообщите о нём.
        </div>
        <ul>
          {#each fix.after.issues.slice(0, 20) as issue}
            <li>[{issue.severity}] {issue.id}: {issue.message}</li>
          {/each}
        </ul>
      {:else}
        <div>Повторная проверка: 0 ошибок, {fix.after.warning} предупреждений.</div>
      {/if}
    {:else}
      <div>Повторная проверка недоступна (нет Java/EPUBCheck) — файл просто собран заново.</div>
    {/if}
    {#if fix.warnings.length > 0}
      <div>Замечания модели: {fix.warnings.length}.</div>
    {/if}
    <button class="small" on:click={openFixed}>Открыть исправленный</button>
  </div>
{/if}

{#if !result}
  <div class="empty">
    <p>
      Откройте файл <b>.fb2</b> или <b>.epub</b>, чтобы проверить и исправить типографику,<br />
      а затем собрать чистый EPUB 3.3 для любой читалки.<br />
      Язык (русский или английский) и заголовки глав определяются автоматически.<br />
      EPUB с обфускацией шрифтов (например, Enhanced Editions) поддерживаются.
    </p>
  </div>
{:else}
  <div class="meta">
    <div><span class="k">Книга</span> {result.meta.title || "—"}</div>
    <div><span class="k">Автор</span> {result.meta.author || "—"}</div>
    <div><span class="k">Язык</span> {result.meta.lang || "—"}</div>
    <div title="Профиль правил типографики, выбранный по языку книги"><span class="k">Профиль</span> {result.profile || "—"}</div>
    <div><span class="k">Глав</span> {result.meta.sections}</div>
    <div><span class="k">Обложка</span> {result.meta.hasCover ? "да" : "нет"}</div>
    <div><span class="k">Правок</span> {result.total}</div>
    {#if result.guardRejected > 0}
      <div title="Слишком рискованные правки движок не применил">
        <span class="k">Отклонено</span> {result.guardRejected}
      </div>
    {/if}
  </div>

  {#if result.warnings && result.warnings.length > 0}
    <details class="warnings">
      <summary>Замечания ({result.warnings.length})</summary>
      <ul>
        {#each result.warnings as w}
          <li>{w}</li>
        {/each}
      </ul>
    </details>
  {/if}

  <main>
    <aside>
      <div class="aside-head">
        <label class="all-rules" title={allRulesOn ? "Снять все правки" : "Включить все правки"}>
          <input
            type="checkbox"
            checked={allRulesOn}
            use:indeterminate={rulesPartial}
            on:change={toggleAllRules}
          />
          Правила
        </label>
        <span class="rules-count">{enabled.size} / {result.rules.length}</span>
        {#if filterRule}<button class="link" on:click={() => (filterRule = null)}>сбросить фильтр</button>{/if}
      </div>
      <div class="legend">
        Галка у правила откатывает его; верхняя галка включает или выключает все правки сразу.
      </div>
      <ul class="rules">
        {#each result.rules as r}
          <li class:zero={r.count === 0} class:active={filterRule === r.id}>
            <input
              type="checkbox"
              checked={enabled.has(r.id)}
              on:change={() => toggleRule(r.id)}
              title="Включить/откатить правило"
            />
            <span class="lvl lvl-{r.level}">{r.level}</span>
            <button class="rname" on:click={() => selectRule(r.id)}>{r.name}</button>
            <span class="cnt">{r.count}</span>
          </li>
        {/each}
      </ul>
    </aside>

    {#if view === "preview"}
      <section class="preview-wrap">
        <div class="preview-bar toolbar">
          {#if previewMode === "page"}
            <button class="small" on:click={() => (previewMode = "toc")}>← Оглавление</button>
            <button class="small" on:click={prevPage} disabled={previewIndex <= 0}>‹ Пред.</button>
            <span class="page-indicator">
              Стр.
              <input
                class="page-input"
                type="number"
                min="1"
                max={previewPageCount}
                bind:value={previewJumpInput}
                on:change={jumpToPage}
                placeholder={String(previewIndex + 1)}
              />
              / {previewPageCount}
            </span>
            <button class="small" on:click={nextPage} disabled={previewIndex >= previewPageCount - 1}>След. ›</button>
            {#if previewTitle}<span class="page-title" title={previewTitle}>{previewTitle}</span>{/if}
          {:else}
            <span class="page-title">Оглавление</span>
            <span class="page-indicator">Глав: {previewToc.length}</span>
          {/if}
        </div>

        {#if previewMode === "toc"}
          <section class="preview-toc">
            {#if previewToc.length === 0}
              <div class="none">Оглавление пусто.</div>
            {:else}
              <ul class="toc-list">
                {#each previewToc as e}
                  <li>
                    <button
                      class="toc-item"
                      style={`padding-left: ${14 + e.level * 18}px`}
                      on:click={() => openPreviewPage(e.page)}
                    >
                      {e.title}
                    </button>
                  </li>
                {/each}
              </ul>
            {/if}
          </section>
        {:else}
          <section class="preview">{@html previewHtmlPage}</section>
        {/if}
      </section>
    {:else if view === "meta"}
      <section class="meta-tab">
        {#if meta}
          <div class="meta-hint">
            Правки применяются при «Собрать EPUB». Серию оставьте пустой, чтобы её не было в списке читалки.
          </div>
          <div class="form">
            <label class="wide">
              <span>Название</span>
              <div class="row">
                <input bind:value={meta.title} on:change={saveMeta} />
                <button class="small" on:click={cleanTitle} title="Убрать [теги] из названия">убрать теги</button>
              </div>
            </label>
            <label class="wide">
              <span>Авторы (по одному в строке)</span>
              <textarea rows="2" bind:value={meta.authors} on:change={saveMeta}></textarea>
            </label>
            <label class="wide">
              <span>Переводчики (по одному в строке)</span>
              <textarea rows="2" bind:value={meta.translators} on:change={saveMeta}></textarea>
            </label>
            <label>
              <span>Язык</span>
              <input bind:value={meta.lang} on:change={saveMeta} placeholder="ru" />
            </label>
            <label>
              <span>Издатель</span>
              <input bind:value={meta.publisher} on:change={saveMeta} />
            </label>
            <label>
              <span>Серия</span>
              <input bind:value={meta.seriesName} on:change={saveMeta} placeholder="(пусто — без серии)" />
            </label>
            <label>
              <span>№ в серии</span>
              <input bind:value={meta.seriesNumber} on:change={saveMeta} />
            </label>
            <label>
              <span>Дата / год</span>
              <input bind:value={meta.date} on:change={saveMeta} />
            </label>
            <label>
              <span>ISBN</span>
              <input bind:value={meta.isbn} on:change={saveMeta} />
            </label>
            <label class="wide">
              <span>Ключевые слова (через запятую)</span>
              <input bind:value={meta.keywords} on:change={saveMeta} />
            </label>
            <label class="wide">
              <span>Аннотация</span>
              <textarea rows="5" bind:value={meta.annotation} on:change={saveMeta}></textarea>
            </label>
          </div>
        {:else}
          <div class="meta-hint">Загрузка метаданных…</div>
        {/if}
      </section>
    {:else if view === "cover"}
      <section class="cover-tab">
        <div class="cover-bar">
          <label class="apply-toggle" title="Добавить название книги и автора на обложку">
            <input type="checkbox" bind:checked={plateEnabled} on:change={togglePlate} />
            Добавить название на обложку
          </label>
          <button on:click={() => generateCover(false)} disabled={loading}>Сгенерировать</button>
          <button on:click={() => generateCover(true)} disabled={loading || !genCoverUri}>Другой шаблон</button>
          {#if genCoverUri}
            <label class="apply-toggle" title="Снимите, чтобы оставить исходную обложку">
              <input type="checkbox" checked={coverInfo?.applied} on:change={toggleApply} />
              Использовать в EPUB
            </label>
          {/if}
          {#if coverInfo}
            <span class="cover-hint">
              Шаблонов: {coverInfo.templateCount}
              {#if coverInfo.applied}· <span class="ok">✓ будет в книге</span>{/if}
            </span>
          {/if}
        </div>
        <div class="cover-note">
          «Сгенерировать» сразу помечает обложку к сборке (галка «Использовать в EPUB» включена).
          Дальше — «Собрать EPUB…».
        </div>
        {#if coverInfo && coverInfo.templateCount === 0}
          <div class="cover-warn">
            В папке нет картинок. Положите изображения (.jpg/.png) в папку:<br />
            <code>{coverInfo.wallpaperDir}</code>
          </div>
        {/if}
        <div class="cover-cols">
          <div class="cover-col">
            <div class="cover-cap">Текущая обложка</div>
            {#if coverInfo?.originalDataUri}
              <img class="cover-img" src={coverInfo.originalDataUri} alt="текущая обложка" />
            {:else}
              <div class="cover-none">нет</div>
            {/if}
          </div>
          <div class="cover-col">
            <div class="cover-cap">Сгенерированная</div>
            {#if genCoverUri}
              <img class="cover-img" src={genCoverUri} alt="сгенерированная обложка" />
            {:else}
              <div class="cover-none">нажмите «Сгенерировать»</div>
            {/if}
          </div>
        </div>
      </section>
    {:else}
    <section class="findings">
      {#if shown.length === 0}
        <div class="none">Нет правок{filterRule ? " по этому правилу" : ""}.</div>
      {:else}
        <div class="findings-head">
          Показано {shownCapped.length} из {shown.length}
          {#if result.truncated && !filterRule}(всего {result.total}, список усечён){/if}
          {#if filterRule && selectedRuleCount > shown.length}(показаны первые {shown.length} из {selectedRuleCount}){/if}
        </div>
        <ul class="flist">
          {#each shownCapped as f}
            <li>
              <span class="badge">{f.ruleId}</span>
              {#if f.section}<span class="sec">#{f.section}</span>{/if}
              {#if ctxParts(f.context).mid}
                <code class="ctx">{ctxParts(f.context).pre}<mark>{ctxParts(f.context).mid}</mark>{ctxParts(f.context).post}</code>
              {/if}
              <span class="diff"><del>{f.before}</del><span class="arrow">→</span><ins>{f.after}</ins></span>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
    {/if}
  </main>
{/if}

<style>
  :global(html, body) {
    margin: 0;
    height: 100%;
    background: #1b2735;
    color: #e8edf2;
    font-family: "Nunito", -apple-system, Segoe UI, Roboto, sans-serif;
    font-size: 14px;
  }
  :global(#app) {
    height: 100vh;
    display: flex;
    flex-direction: column;
  }

  header {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 14px;
    background: #15202b;
    border-bottom: 1px solid #2c3a48;
  }
  .toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .brand {
    font-weight: 800;
    letter-spacing: 0.5px;
    color: #6cc6ff;
  }
  .brand .ver {
    font-weight: 400;
    font-size: 0.75em;
    color: #9fb3c8;
  }
  header .file {
    color: #9fb3c8;
    font-style: italic;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .spacer {
    flex: 1;
  }
  button {
    background: #2b3a4a;
    color: #e8edf2;
    border: 1px solid #3a4d60;
    border-radius: 6px;
    padding: 6px 12px;
    cursor: pointer;
  }
  button:hover:not(:disabled) {
    background: #34465a;
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .status {
    color: #9fb3c8;
  }
  .status.ok {
    color: #7fd18c;
  }
  .status.err {
    color: #ff8b8b;
  }

  .empty {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #9fb3c8;
    text-align: center;
    line-height: 1.7;
  }

  .meta {
    display: flex;
    gap: 22px;
    flex-wrap: wrap;
    padding: 10px 14px;
    background: #1e2c3a;
    border-bottom: 1px solid #2c3a48;
  }
  .meta .k {
    color: #7c93a8;
    margin-right: 6px;
    font-size: 12px;
    text-transform: uppercase;
  }

  .warnings {
    padding: 8px 14px;
    border-bottom: 1px solid #2c3a48;
    background: #18242f;
    font-size: 13px;
  }
  .warnings summary {
    cursor: pointer;
    color: #d8b46a;
  }
  .warnings ul {
    margin: 6px 0 0;
    padding-left: 18px;
    color: #c8d4de;
  }

  main {
    flex: 1;
    display: flex;
    min-height: 0;
  }
  aside {
    width: 340px;
    border-right: 1px solid #2c3a48;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .aside-head {
    padding: 10px 14px;
    color: #7c93a8;
    text-transform: uppercase;
    font-size: 12px;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .link {
    background: none;
    border: none;
    color: #6cc6ff;
    cursor: pointer;
    padding: 0;
    text-transform: none;
  }
  .all-rules {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    user-select: none;
  }
  .all-rules input {
    margin: 0;
    cursor: pointer;
  }
  .rules-count {
    color: #7c93a8;
    font-size: 12px;
    text-transform: none;
  }
  .legend {
    padding: 0 14px 8px;
    color: #7c93a8;
    font-size: 12px;
  }
  ul.rules {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow: auto;
  }
  ul.rules li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 14px;
    border-bottom: 1px solid #243341;
  }
  ul.rules li.active {
    background: #243646;
  }
  ul.rules li.zero {
    opacity: 0.45;
  }
  .lvl {
    font-weight: 700;
    width: 18px;
    text-align: center;
    border-radius: 4px;
    font-size: 12px;
  }
  .lvl-A {
    background: #1f4d2e;
    color: #8be0a0;
  }
  .lvl-B {
    background: #5a4a1e;
    color: #e6c879;
  }
  .rname {
    flex: 1;
    text-align: left;
    background: none;
    border: none;
    color: #e8edf2;
    cursor: pointer;
    padding: 0;
  }
  .rname:hover {
    color: #6cc6ff;
  }
  .cnt {
    color: #9fb3c8;
    font-variant-numeric: tabular-nums;
  }

  section.findings {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .findings-head,
  .none {
    padding: 10px 14px;
    color: #7c93a8;
  }
  ul.flist {
    list-style: none;
    margin: 0;
    padding: 0;
    overflow: auto;
  }
  ul.flist li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 14px;
    border-bottom: 1px solid #243341;
    flex-wrap: wrap;
  }
  .badge {
    background: #2b3a4a;
    color: #9fd0ff;
    border-radius: 4px;
    padding: 1px 6px;
    font-size: 12px;
  }
  .sec {
    color: #7c93a8;
    font-size: 12px;
  }
  code.ctx {
    background: #11191f;
    border-radius: 4px;
    padding: 2px 6px;
    white-space: pre-wrap;
  }
  mark {
    background: #4a3a12;
    color: #ffd479;
    border-radius: 2px;
  }
  .diff {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  del {
    color: #ff9a9a;
    text-decoration: line-through;
    white-space: pre;
  }
  ins {
    color: #8be0a0;
    text-decoration: none;
    white-space: pre;
  }
  .arrow {
    color: #7c93a8;
  }

  .tabs {
    display: flex;
    gap: 4px;
  }
  .tab-active {
    background: #34465a;
    border-color: #6cc6ff;
    color: #cfe8ff;
  }

  .preview-wrap {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .preview-bar {
    padding: 8px 14px;
    border-bottom: 1px solid #2c3a48;
    flex-wrap: wrap;
  }
  .page-indicator {
    color: #9fb3c8;
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .page-input {
    width: 52px;
    background: #1b2735;
    color: #e8edf2;
    border: 1px solid #3a4d60;
    border-radius: 6px;
    padding: 4px 6px;
    font: inherit;
  }
  .page-title {
    color: #6cc6ff;
    font-style: italic;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 30vw;
  }
  .preview-toc {
    flex: 1;
    overflow: auto;
    min-height: 0;
    background: #11191f;
    padding: 6px 0;
  }
  ul.toc-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  ul.toc-list li {
    border-bottom: 1px solid #243341;
  }
  .toc-item {
    display: block;
    width: 100%;
    background: none;
    border: none;
    color: #dfe7ee;
    font: inherit;
    text-align: left;
    padding: 10px 14px;
    cursor: pointer;
  }
  .toc-item:hover {
    background: #1e2c3a;
    color: #9fd0ff;
  }

  section.preview {
    flex: 1;
    overflow: auto;
    padding: 18px 9%;
    background: #11191f;
    line-height: 1.65;
    color: #dfe7ee;
  }
  section.preview :global(p) {
    margin: 0 0 0.15em;
    text-indent: 1.4em;
    text-align: justify;
  }
  section.preview :global(h1),
  section.preview :global(h2),
  section.preview :global(h3),
  section.preview :global(h4) {
    text-align: center;
    text-indent: 0;
    color: #9fd0ff;
  }
  section.preview :global(.v) {
    text-indent: 0;
    text-align: left;
  }
  section.preview :global(.el) {
    height: 0.9em;
  }
  section.preview :global(blockquote) {
    margin: 1em 2em;
    color: #c4d2df;
    font-style: italic;
  }
  section.preview :global(.author) {
    text-align: right;
    text-indent: 0;
    font-style: italic;
  }
  section.preview :global(.sub) {
    text-align: center;
    text-indent: 0;
    font-weight: bold;
  }
  section.meta-tab {
    flex: 1;
    overflow: auto;
    min-height: 0;
    background: #11191f;
    padding: 16px;
  }
  .meta-hint {
    color: #9fb3c8;
    margin-bottom: 14px;
    line-height: 1.5;
  }
  .meta-tab .apply-toggle {
    margin-bottom: 14px;
  }
  .form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px 18px;
    max-width: 900px;
  }
  .form label {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .form label.wide {
    grid-column: 1 / -1;
  }
  .form label span {
    color: #7c93a8;
    font-size: 12px;
    text-transform: uppercase;
  }
  .form input,
  .form textarea {
    background: #1b2735;
    color: #e8edf2;
    border: 1px solid #3a4d60;
    border-radius: 6px;
    padding: 7px 10px;
    font: inherit;
    resize: vertical;
  }
  .form input:focus,
  .form textarea:focus {
    outline: none;
    border-color: #6cc6ff;
  }
  .form .row {
    display: flex;
    gap: 8px;
  }
  .form .row input {
    flex: 1;
  }
  button.small {
    padding: 4px 10px;
    font-size: 12px;
    white-space: nowrap;
  }

  section.cover-tab {
    flex: 1;
    overflow: auto;
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: #11191f;
  }
  .cover-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    padding: 12px 16px;
    border-bottom: 1px solid #243341;
  }
  .cover-hint {
    color: #9fb3c8;
  }
  .cover-hint .ok {
    color: #7fd18c;
  }
  .cover-note {
    padding: 0 16px 4px;
    color: #7c93a8;
    font-size: 12px;
  }
  .apply-toggle {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: #cfe8ff;
    cursor: pointer;
    user-select: none;
  }
  .cover-warn {
    margin: 14px 16px;
    padding: 12px 14px;
    background: #2a2113;
    border: 1px solid #5a4a1e;
    border-radius: 6px;
    color: #e6c879;
    line-height: 1.6;
  }
  .cover-warn code {
    color: #ffd479;
  }
  .cover-cols {
    display: flex;
    gap: 28px;
    padding: 20px 16px;
    justify-content: center;
    flex-wrap: wrap;
  }
  .cover-col {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
  }
  .cover-cap {
    color: #7c93a8;
    text-transform: uppercase;
    font-size: 12px;
  }
  .cover-img {
    width: 280px;
    max-width: 40vw;
    border-radius: 6px;
    box-shadow: 0 6px 24px rgba(0, 0, 0, 0.5);
    background: #1b2735;
  }
  .cover-none {
    width: 280px;
    max-width: 40vw;
    aspect-ratio: 5 / 8;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px dashed #3a4d60;
    border-radius: 6px;
    color: #7c93a8;
    text-align: center;
    padding: 0 10px;
  }
</style>
