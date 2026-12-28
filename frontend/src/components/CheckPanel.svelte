<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";
  import type { CheckReport, FixReport } from "../lib/types";

  export let check: CheckReport | null;
  export let checkBusy: boolean;
  export let checkError: string;
  export let fix: FixReport | null;
  export let fixBusy: boolean;
  export let fixError: string;
  export let fixable: boolean;
  export let fixTitle: string;
  export let lastCheckedPath: string;
  export let closed: boolean;
  export let onFix: () => void;
  export let onOpenFixed: () => void;
  export let onClose: () => void;

  $: visible = !closed && (!!checkError || checkBusy || !!check || fixBusy || !!fix || !!fixError);
  $: showClose = !checkBusy && !fixBusy && (!!check || !!fix || !!fixError);

  function plural(n: number, forms: [string, string, string]): string {
    const a = Math.abs(n) % 100;
    const b = a % 10;
    if (a > 10 && a < 20) return forms[2];
    if (b > 1 && b < 5) return forms[1];
    if (b === 1) return forms[0];
    return forms[2];
  }

  function sevClass(sev: string): string {
    const s = sev.toUpperCase();
    if (s === "FATAL" || s === "ERROR") return "error";
    if (s === "WARNING") return "warning";
    return "usage";
  }

  function baseName(p: string): string {
    const parts = p.split(/[\\/]/);
    return parts[parts.length - 1] || p;
  }

  function issueWhere(issue: { path: string; line: number }): string {
    return issue.line ? ` — ${issue.path} (${issue.line})` : ` — ${issue.path}`;
  }
</script>

{#if visible}
  <div class="check-panel">
    {#if checkError}
      <div class="check-head">
        <span class="check-title err"><Icon name="alert" size={17} />EPUBCheck недоступен</span>
      </div>
      <p class="check-error-text">{checkError}</p>
    {:else}
      <div class="check-head">
        <span class="check-title">
          {#if checkBusy}
            <span class="spinner"></span>Проверка EPUB…
          {:else}
            <Icon name="shield" size={17} />{#if check}EPUBCheck {check.version}{:else}EPUBCheck{/if}
          {/if}
        </span>
        {#if check}
          {#if check.fatal > 0}<span class="chip err">fatal: {check.fatal}</span>{/if}
          <span class="chip" class:err={check.error > 0} class:ok={check.error === 0}>
            {check.error} {plural(check.error, ["ошибка", "ошибки", "ошибок"])}
          </span>
          <span class="chip" class:warn={check.warning > 0}>
            {check.warning} {plural(check.warning, ["предупреждение", "предупреждения", "предупреждений"])}
          </span>
          <span class="chip">{check.usage} {plural(check.usage, ["замечание", "замечания", "замечаний"])}</span>
        {/if}
        {#if checkBusy && lastCheckedPath}<span class="chip">{baseName(lastCheckedPath)}</span>{/if}
        {#if showClose}
          <button
            type="button"
            class="icon-btn check-close"
            aria-label="Скрыть отчёт"
            use:tip={"Скрыть отчёт проверки"}
            on:click={onClose}
          ><Icon name="x" size={15} /></button>
        {/if}
      </div>

      {#if check && check.issues.length > 0}
        <ul class="check-issues">
          {#each check.issues.slice(0, 50) as issue, i (i)}
            <li>
              <span class="sev {sevClass(issue.severity)}">{issue.severity}</span>
              <b class="mono">{issue.id}:</b>
              <span>{issue.message}{#if issue.path}<span class="path">{issueWhere(issue)}</span>{/if}</span>
            </li>
          {/each}
        </ul>
        {#if check.issues.length > 50}
          <div class="more">Показаны первые 50 из {check.issues.length}.</div>
        {/if}
      {/if}

      {#if check && !fix}
        <div class="check-actions">
          <button
            type="button"
            class="btn btn-sm"
            disabled={fixBusy || !fixable}
            title={fixTitle}
            use:tip={fixTitle}
            on:click={onFix}
          >
            {#if fixBusy}
              <span class="spinner sm"></span>Исправление…
            {:else}
              <Icon name="rotate" size={14} />Исправить (пересобрать)
            {/if}
          </button>
          {#if fixable && !fixBusy}
            <span>
              Пересобрать книгу через litagent: результат ляжет рядом как
              <b class="mono">.litagent-fixed.epub</b>, исходный файл не изменится.
            </span>
          {/if}
        </div>
      {/if}

      {#if fixError}
        <p class="check-err"><b>Не удалось исправить:</b> {fixError}</p>
      {/if}

      {#if fix}
        <div class="check-fixed">
          <Icon name="check" size={16} />
          <div class="fixed-body">
            <div><b>Исправлено:</b> <span class="mono">{fix.outPath}</span></div>
            {#if fix.after}
              {#if fix.after.fatal + fix.after.error > 0}
                <div>
                  После пересборки осталось {fix.after.fatal + fix.after.error} проблем — их воспроизводит сам сборщик,
                  это баг litagent: сообщите о нём.
                </div>
                <ul class="fixed-issues">
                  {#each fix.after.issues.slice(0, 20) as issue, i (i)}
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
          </div>
          <button
            type="button"
            class="btn btn-sm btn-primary"
            use:tip={"Загрузить исправленный EPUB в litagent для дальнейшей работы"}
            on:click={onOpenFixed}
          >Открыть исправленный</button>
        </div>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .check-panel {
    flex: none;
    margin: 14px 24px 0;
    padding: 14px 16px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 12px;
    box-shadow: var(--shadow);
  }
  .check-head { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .check-title { display: flex; align-items: center; gap: 8px; font-weight: 650; margin-right: 4px; }
  .check-title.err { color: var(--danger); }
  .check-close { margin-left: auto; }
  .check-error-text { margin: 8px 0 0; color: var(--muted); font-size: 12.5px; line-height: 1.5; overflow-wrap: anywhere; }
  .check-issues {
    list-style: none;
    margin: 10px 0 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12.5px;
    color: var(--muted);
    max-height: 170px;
    overflow: auto;
  }
  .check-issues li { display: flex; align-items: baseline; gap: 6px; flex-wrap: wrap; }
  .sev {
    font-family: var(--mono);
    font-size: 10.5px;
    font-weight: 700;
    padding: 1px 6px;
    border-radius: 5px;
    flex: none;
  }
  .sev.error { background: var(--danger-soft); color: var(--danger); }
  .sev.warning { background: var(--warn-soft); color: var(--warn); }
  .sev.usage { background: var(--surface-2); color: var(--muted); }
  .mono { font-family: var(--mono); }
  .path { opacity: .8; }
  .more { margin-top: 6px; color: var(--muted); font-size: 12.5px; }
  .check-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    margin-top: 12px;
    font-size: 12.5px;
    color: var(--muted);
  }
  .check-err { margin: 10px 0 0; color: var(--danger); font-size: 12.5px; }
  .check-fixed {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    flex-wrap: wrap;
    margin-top: 12px;
    padding: 11px 13px;
    border-radius: 10px;
    background: var(--ok-soft);
    color: var(--ok);
    font-size: 13px;
    line-height: 1.5;
  }
  .check-fixed > :global(svg) { margin-top: 2px; }
  .fixed-body { flex: 1; min-width: 220px; }
  .fixed-body .mono { overflow-wrap: anywhere; }
  .fixed-issues { margin: 6px 0 0; padding-left: 18px; }
  .spinner.sm { width: 12px; height: 12px; }
</style>
