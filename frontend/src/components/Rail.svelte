<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import { tip } from "../lib/tooltip";
  import type { Theme } from "../lib/theme";
  import type { View } from "../lib/types";

  export let version: string;
  export let title: string;
  export let author: string;
  export let lang: string;
  export let chapters: number;
  export let total: number;
  export let view: View;
  export let theme: Theme;
  export let processed = "";
  export let onView: (v: View) => void;
  export let onTheme: (t: Theme) => void;
  export let onHelp: () => void;
  export let onBack: () => void;

  $: processedVer = processed ? processed.split(";")[0] : "";
  $: processedDate = processed && processed.includes(";") ? processed.split(";")[1] : "";

  const items: { view: View; icon: string; label: string; tip: string }[] = [
    {
      view: "findings",
      icon: "list",
      label: "Правки",
      tip: "Найденные правки по правилам: отключайте правила и смотрите диффы «было → стало»",
    },
    { view: "preview", icon: "eye", label: "Превью", tip: "Прочитать главы книги целиком так, как они попадут в EPUB" },
    { view: "cover", icon: "image", label: "Обложка", tip: "Сгенерировать обложку из шаблона или оставить исходную" },
    { view: "meta", icon: "doc", label: "Метаданные", tip: "Изменить название, авторов, серию и другие данные книги" },
  ];
</script>

<aside class="rail">
  <div class="brand">
    <span class="brand-mark"><Icon name="book" /></span>litagent
    {#if version}<span class="ver">{version}</span>{/if}
  </div>

  <button type="button" class="back-lib" use:tip={"Вернуться в библиотеку (срез, поиск и сортировка сохранятся)"} on:click={onBack}>
    <Icon name="chev-left" size={15} />Библиотека
  </button>

  <div class="book-card">
    <div class="bt">{title}</div>
    <div class="ba">{author}</div>
    <div class="chips">
      {#if lang}<span class="chip accent">{lang}</span>{/if}
      <span class="chip">глав {chapters}</span>
      <span class="chip">правок {total}</span>
      {#if processed}
        <span class="chip ok" use:tip={`Обработано в litagent ${processedVer}${processedDate ? " · " + processedDate : ""}`}>
          <Icon name="check" size={11} /> litagent {processedVer}
        </span>
      {/if}
    </div>
  </div>

  <nav class="nav" aria-label="Разделы">
    {#each items as it (it.view)}
      <button
        type="button"
        class="nav-item"
        aria-current={view === it.view ? "page" : undefined}
        use:tip={it.tip}
        on:click={() => onView(it.view)}
      >
        <Icon name={it.icon} />{it.label}
        {#if it.view === "findings" && total > 0}<span class="badge">{total}</span>{/if}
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
  }
  .brand { padding: 0 6px 2px; }
  .book-card {
    display: flex;
    flex-direction: column;
    gap: 5px;
    padding: 11px 12px;
    border-radius: 12px;
    background: var(--bg);
    border: 1px solid var(--border);
  }
  .bt {
    font-weight: 650;
    line-height: 1.3;
    font-size: 13px;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .ba { color: var(--muted); font-size: 12px; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 3px; }
  .nav { display: flex; flex-direction: column; gap: 2px; margin-top: 4px; }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 38px;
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
  .nav-item[aria-current="page"] .badge { background: var(--accent); color: var(--accent-ink); }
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
