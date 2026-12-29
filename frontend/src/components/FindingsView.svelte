<script lang="ts">
  import type { main } from "../../wailsjs/go/models";
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";

  export let result: main.LoadResult;
  export let enabled: Set<string>;
  export let filterRule: string | null;
  export let filterRuleName: string | null;
  export let shown: main.FindingView[];
  export let shownCapped: main.FindingView[];
  export let selectedRuleCount: number;
  export let allRulesOn: boolean;
  export let rulesPartial: boolean;
  export let rulesSaved = false;
  export let onToggleRule: (id: string) => void;
  export let onToggleAll: () => void;
  export let onSelectRule: (id: string) => void;
  export let onClearFilter: () => void;
  export let onReport: () => void;
  export let onResetRules: () => void;

  let ruleQuery = "";
  let searchInput: HTMLInputElement;

  $: q = ruleQuery.trim().toLowerCase();
  $: visibleRules = result.rules.filter(
    (r) => !q || r.name.toLowerCase().includes(q) || r.id.toLowerCase().includes(q)
  );
  $: headText =
    `Показано ${shownCapped.length} из ${shown.length}` +
    (result.truncated && !filterRule ? ` (всего ${result.total}, список усечён)` : "") +
    (filterRule && selectedRuleCount > shown.length ? ` (показаны первые ${shown.length} из ${selectedRuleCount})` : "");

  export function focusSearch() {
    if (!searchInput) return;
    searchInput.focus();
    searchInput.select();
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

  function ctxParts(ctx: string) {
    const a = ctx.indexOf("⟦");
    const b = ctx.indexOf("⟧");
    if (a < 0 || b < 0) return { pre: ctx, mid: "", post: ctx };
    return { pre: ctx.slice(0, a), mid: ctx.slice(a + 1, b), post: ctx.slice(b + 1) };
  }
</script>

<section class="findings-view">
  <aside class="rules-pane">
    <div class="rules-head">
      <div class="rules-top">
        <label class="check-label" use:tip={"Включить или отключить сразу все правила (книга пересчитается)"}>
          <input type="checkbox" checked={allRulesOn} use:indeterminate={rulesPartial} on:change={onToggleAll} />
          Правила
        </label>
        <span class="rules-count">{enabled.size} / {result.rules.length}</span>
      </div>
      <div class="rule-search">
        <Icon name="search" size={14} />
        <input
          bind:this={searchInput}
          bind:value={ruleQuery}
          type="text"
          placeholder="Найти правило"
          aria-label="Найти правило"
          autocomplete="off"
          spellcheck="false"
        />
      </div>
    </div>
    {#if rulesSaved}
      <div class="rules-saved">
        <span>Набор правил сохранён для этой книги</span>
        <button type="button" class="reset-link" on:click={onResetRules}>Сбросить к стандартным</button>
      </div>
    {/if}
    <div class="rules-actions">
      <button type="button" class="btn btn-sm" use:tip={"Сохранить Markdown-отчёт о правках текущего прогона"} on:click={onReport}>
        <Icon name="doc" size={14} />Отчёт…
      </button>
    </div>
    <div class="legend">Галка у правила откатывает его. Клик по названию — показать только его правки.</div>
    <ul class="rules-list">
      {#each visibleRules as r (r.id)}
        {@const on = enabled.has(r.id)}
        <li class:off={!on} class:active={filterRule === r.id}>
          <input
            type="checkbox"
            checked={on}
            aria-label={`Правило: ${r.name}`}
            use:tip={on
              ? `Откатить правило «${r.name}»: книга пересчитается без его правок`
              : `Включить правило «${r.name}»: книга пересчитается с его правками`}
            on:change={() => onToggleRule(r.id)}
          />
          <span
            class="lvl lvl-{r.level}"
            use:tip={r.level === "A" ? "Уровень A — безопасные правки" : "Уровень B — эвристика: проверяется словарём и guard’ом"}
          >{r.level}</span>
          <button
            type="button"
            class="rule-name"
            use:tip={filterRule === r.id ? "Сбросить фильтр по правилу" : `Показать только правки правила «${r.name}»`}
            on:click={() => onSelectRule(r.id)}
          >{r.name}</button>
          <span class="cnt">{r.count}</span>
        </li>
      {:else}
        <li class="empty-note small">Ничего не найдено.</li>
      {/each}
    </ul>
  </aside>

  <section class="findings-pane">
    {#if result.warnings && result.warnings.length > 0}
      <details class="warnings-box">
        <summary>Замечания ({result.warnings.length})</summary>
        <ul>
          {#each result.warnings as w}
            <li>{w}</li>
          {/each}
        </ul>
      </details>
    {/if}

    {#if shown.length === 0}
      <div class="empty-note">Нет правок{filterRule ? " по этому правилу" : ""}.</div>
    {:else}
      <div class="findings-top">
        <span>{headText}</span>
        {#if filterRule}
          <span class="filter-chip">
            {filterRuleName || filterRule}
            <button type="button" aria-label="Сбросить фильтр" use:tip={"Сбросить фильтр"} on:click={onClearFilter}>
              <Icon name="x" size={12} />
            </button>
          </span>
        {/if}
        <span class="nbsp-hint">␣ — неразрывный пробел</span>
      </div>
      <ul class="flist">
        {#each shownCapped as f, i (i)}
          {@const c = ctxParts(f.context)}
          {@const a = f.afterContext ? ctxParts(f.afterContext) : null}
          <li class="finding">
            <span class="rid">{f.ruleId}</span>
            {#if f.section}<span class="sec">#{f.section}</span>{/if}
            <div class="clips">
              {#if c.mid}
                <code class="ctx">{c.pre}<mark>{c.mid}</mark>{c.post}</code>
              {/if}
              {#if a}
                <code class="ctx fixed">{a.pre}<mark class="fix">{a.mid}</mark>{a.post}</code>
              {/if}
            </div>
            <span class="diff"><del>{f.before}</del><span class="arrow">→</span><ins>{f.after}</ins></span>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</section>

<style>
  .findings-view { flex: 1; min-height: 0; display: flex; overflow: hidden; }
  .rules-pane {
    width: 304px;
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--surface);
    border-right: 1px solid var(--border);
  }
  .rules-head { padding: 14px 14px 10px; display: flex; flex-direction: column; gap: 10px; }
  .rules-top { display: flex; align-items: center; gap: 8px; }
  .check-label {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    user-select: none;
    font-weight: 700;
    font-size: 11.5px;
    letter-spacing: .06em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .rules-count { margin-left: auto; font-size: 12px; color: var(--muted); font-variant-numeric: tabular-nums; }
  .rule-search { position: relative; }
  .rule-search :global(svg) { position: absolute; left: 9px; top: 50%; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .rule-search input {
    width: 100%;
    height: 32px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--bg);
    padding: 0 10px 0 30px;
    font-size: 12.5px;
  }
  .rule-search input:focus { outline: none; border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-ring); }
  .legend { padding: 0 14px 8px; color: var(--muted); font-size: 11.5px; line-height: 1.45; }
  .rules-saved {
    margin: 0 14px 8px;
    padding: 7px 9px;
    border-radius: 8px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 11.5px;
    line-height: 1.4;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .reset-link {
    align-self: flex-start;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font-size: 11.5px;
    text-decoration: underline;
    cursor: pointer;
  }
  .reset-link:hover { color: var(--text); }
  .rules-actions { padding: 0 14px 10px; }
  .rules-list { list-style: none; margin: 0; padding: 0 6px 12px; overflow: auto; flex: 1; }
  .rules-list li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 8px;
    border-radius: 8px;
  }
  .rules-list li:hover { background: var(--surface-2); }
  .rules-list li.active { background: var(--accent-soft); }
  .rules-list li.off .lvl,
  .rules-list li.off .rule-name,
  .rules-list li.off .cnt { opacity: .42; }
  .rules-list input[type="checkbox"] { accent-color: var(--accent); width: 15px; height: 15px; margin: 0; cursor: pointer; flex: none; }
  .lvl {
    width: 18px;
    height: 18px;
    border-radius: 5px;
    display: grid;
    place-items: center;
    font-size: 10.5px;
    font-weight: 750;
    flex: none;
  }
  .lvl-A { background: var(--ok-soft); color: var(--ok); }
  .lvl-B { background: var(--warn-soft); color: var(--warn); }
  .rule-name {
    flex: 1;
    text-align: left;
    background: none;
    border: 0;
    padding: 0;
    color: var(--text);
    font-size: 13px;
    line-height: 1.3;
  }
  .active .rule-name { color: var(--accent); font-weight: 600; }
  .cnt { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }

  .findings-pane { flex: 1; min-width: 0; overflow: auto; padding: 18px 24px 28px; }
  .warnings-box {
    margin-bottom: 12px;
    padding: 8px 12px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    font-size: 12.5px;
  }
  .warnings-box summary { cursor: pointer; color: var(--warn); font-weight: 600; }
  .warnings-box ul { margin: 6px 0 0; padding-left: 18px; color: var(--muted); line-height: 1.6; }
  .findings-top { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin-bottom: 12px; color: var(--muted); font-size: 12.5px; }
  .filter-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 4px 3px 10px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
    font-size: 12px;
  }
  .filter-chip button {
    border: 0;
    background: transparent;
    color: inherit;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    padding: 0;
  }
  .filter-chip button:hover { background: var(--accent); color: var(--accent-ink); }
  .nbsp-hint { margin-left: auto; }
  .flist { list-style: none; margin: 0; padding: 0; }
  .finding {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    margin-bottom: 7px;
    padding: 9px 12px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    font-size: 13px;
  }
  .rid {
    flex: none;
    margin-top: 1px;
    font-family: var(--mono);
    font-size: 11px;
    font-weight: 600;
    color: var(--accent);
    background: var(--accent-soft);
    padding: 2px 6px;
    border-radius: 5px;
  }
  .sec { flex: none; margin-top: 2px; color: var(--muted); font-size: 11.5px; }
  .clips { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; align-items: flex-start; }
  .ctx {
    font-family: var(--mono);
    font-size: 12.5px;
    background: var(--code-bg);
    border-radius: 6px;
    padding: 2px 7px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-width: 100%;
  }
  .ctx mark { background: var(--mark); color: var(--mark-ink); border-radius: 3px; padding: 0 1px; }
  .ctx.fixed { background: var(--fix-bg); }
  .ctx.fixed mark { background: var(--fix-mark); color: var(--fix-ink); font-weight: 600; }
  .diff {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    margin-left: auto;
    padding-top: 2px;
    font-family: var(--mono);
    font-size: 12.5px;
  }
  del { color: var(--danger); text-decoration: line-through; background: var(--danger-soft); border-radius: 4px; padding: 1px 5px; white-space: pre; }
  ins { color: var(--ok); text-decoration: none; background: var(--ok-soft); border-radius: 4px; padding: 1px 5px; white-space: pre; }
  .arrow { color: var(--muted); }
  .empty-note { padding: 36px 20px; text-align: center; color: var(--muted); }
  .empty-note.small { padding: 18px 8px; font-size: 12.5px; }
</style>
