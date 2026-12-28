<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import { tip } from "../lib/tooltip";
  import type { Theme } from "../lib/theme";
  import { SLICES, isBookSlice, sliceCount, type LibStats, type SliceKey } from "../lib/library";

  export let version: string;
  export let stats: LibStats;
  export let slice: SliceKey;
  export let filterAuthor: string | null;
  export let filterSeries: string | null;
  export let theme: Theme;
  export let onSlice: (key: SliceKey) => void;
  export let onTheme: (t: Theme) => void;
  export let onHelp: () => void;

  const libItems: SliceKey[] = ["all", "authors", "series", "storage"];
  const checkItems: SliceKey[] = ["need-convert", "no-cover", "warned", "processed", "unprocessed"];

  function active(s: SliceKey): boolean {
    return slice === s && (isBookSlice(s) ? !filterAuthor && !filterSeries : true);
  }
  function warn(s: SliceKey): boolean {
    return s === "need-convert" || s === "no-cover" || s === "warned";
  }
</script>

<aside class="rail">
  <div class="brand">
    <span class="brand-mark"><Icon name="book" /></span>litagent
    {#if version}<span class="ver">{version}</span>{/if}
  </div>

  <div class="lib-card">
    <div class="lt">Моя библиотека</div>
    <div class="ls">
      <span>книг {stats.total}</span>
      <span>авторов {stats.authors}</span>
      <span>серий {stats.series}</span>
    </div>
  </div>

  <div class="rail-label">Библиотека</div>
  <nav class="nav" aria-label="Библиотека">
    {#each libItems as key (key)}
      <button
        type="button"
        class="nav-item"
        aria-current={active(key) ? "page" : undefined}
        use:tip={SLICES[key].tip}
        on:click={() => onSlice(key)}
      >
        <Icon name={SLICES[key].icon} />{SLICES[key].title}
        {#if key !== "authors" && key !== "series" && key !== "storage" && (sliceCount(key, stats) ?? 0) > 0}
          <span class="badge">{sliceCount(key, stats)}</span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="rail-label">Проверка</div>
  <nav class="nav" aria-label="Проверка">
    {#each checkItems as key (key)}
      <button
        type="button"
        class="nav-item"
        aria-current={active(key) ? "page" : undefined}
        use:tip={SLICES[key].tip}
        on:click={() => onSlice(key)}
      >
        <Icon name={SLICES[key].icon} />{SLICES[key].title}
        {#if (sliceCount(key, stats) ?? 0) > 0}
          <span class="badge" class:warn={warn(key)}>{sliceCount(key, stats)}</span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="rail-foot">
    <ThemeSeg {theme} {onTheme} />
    <button type="button" class="icon-btn" aria-label="Горячие клавиши" use:tip={"Горячие клавиши (?)"} on:click={onHelp}>
      <Icon name="help" />
    </button>
  </div>
</aside>

<style>
  .rail {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-height: 0;
    padding: 16px 12px 12px;
    background: var(--surface);
    border-right: 1px solid var(--border);
    overflow: auto;
  }
  .brand { padding: 0 6px 2px; }
  .lib-card {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 11px 12px;
    border-radius: 12px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .lib-card .lt { font-weight: 650; font-size: 13px; }
  .lib-card .ls { color: var(--muted); font-size: 11.5px; display: flex; flex-wrap: wrap; gap: 4px 10px; }
  .rail-label { padding: 8px 10px 2px; font-size: 10.5px; font-weight: 700; letter-spacing: .07em; text-transform: uppercase; color: var(--muted); }
  .nav { display: flex; flex-direction: column; gap: 2px; }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 10px;
    width: 100%;
    border: 0;
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    font-weight: 550;
    text-align: left;
    transition: background .15s, color .15s;
  }
  .nav-item:hover { background: var(--surface-2); color: var(--text); }
  .nav-item[aria-current="page"] { background: var(--accent-soft); color: var(--accent); }
  .badge {
    margin-left: auto;
    font-size: 11.5px;
    font-weight: 700;
    padding: 1px 7px;
    border-radius: 999px;
    background: var(--surface-2);
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .badge.warn { background: var(--warn-soft); color: var(--warn); }
  .nav-item[aria-current="page"] .badge { background: var(--accent); color: var(--accent-ink); }
  .nav-item[aria-current="page"] .badge.warn { background: var(--warn); color: var(--accent-ink); }
  .rail-foot {
    margin-top: auto;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }
</style>
