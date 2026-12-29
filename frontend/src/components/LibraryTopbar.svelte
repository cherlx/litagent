<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";
  import type { SortDir, SortKey } from "../lib/library";

  export let title: string;
  export let subtitle: string;
  export let search: string;
  export let sort: SortKey;
  export let sortDir: SortDir;
  export let viewMode: "grid" | "list";
  export let showBooksControls: boolean;
  export let scanning: boolean;
  export let onSearch: (v: string) => void;
  export let onSort: (v: SortKey) => void;
  export let onSortDir: () => void;
  export let onViewMode: (v: "grid" | "list") => void;
  export let onRescan: () => void;
  export let onAddFiles: () => void;
  export let onAddFolder: () => void;
  export let searchInput: HTMLInputElement | null = null;

  const sorts: { value: SortKey; label: string }[] = [
    { value: "title", label: "по названию" },
    { value: "author", label: "по автору" },
    { value: "series", label: "по серии" },
    { value: "format", label: "по формату" },
    { value: "processed", label: "по обработке" },
    { value: "lang", label: "по языку" },
    { value: "mtime", label: "по дате файла" },
    { value: "added", label: "недавние поступления" },
    { value: "size", label: "по размеру" },
  ];

  function onSortChange(e: Event) {
    const value = (e.currentTarget as HTMLSelectElement).value as SortKey;
    onSort(value);
  }
</script>

<header class="topbar">
  <div class="topbar-title">
    <h1>{title}</h1>
    <div class="topbar-sub">{subtitle}</div>
  </div>
  <div class="topbar-actions">
    <div class="search-box">
      <Icon name="search" size={15} />
      <input
        bind:this={searchInput}
        type="text"
        placeholder="Поиск по книгам"
        aria-label="Поиск по библиотеке"
        autocomplete="off"
        spellcheck="false"
        use:tip={"Поиск по названию, автору и серии (/)"}
        value={search}
        on:input={(e) => onSearch(e.currentTarget.value)}
      />
      {#if search}
        <button type="button" class="clear" aria-label="Очистить поиск" use:tip={"Очистить поиск"} on:click={() => onSearch("")}>
          <Icon name="x" size={13} />
        </button>
      {:else}
        <span class="slash"><kbd>/</kbd></span>
      {/if}
    </div>
    {#if showBooksControls}
      <div class="sort-box">
        <label for="libSort">Сортировка</label>
        <select id="libSort" aria-label="Сортировка" use:tip={"Сортировка списка книг"} value={sort} on:change={onSortChange}>
          {#each sorts as o (o.value)}
            <option value={o.value}>{o.label}</option>
          {/each}
        </select>
        <button
          type="button"
          class="icon-btn bordered sort-dir"
          aria-label={sortDir === "asc" ? "Сортировка по возрастанию" : "Сортировка по убыванию"}
          use:tip={sortDir === "asc" ? "По возрастанию · нажмите для убывания" : "По убыванию · нажмите для возрастания"}
          on:click={onSortDir}
        >{sortDir === "asc" ? "↑" : "↓"}</button>
      </div>
      <div class="seg" role="group" aria-label="Вид">
        <button type="button" aria-pressed={viewMode === "grid"} aria-label="Сетка" use:tip={"Показывать обложками"} on:click={() => onViewMode("grid")}>
          <Icon name="grid" size={15} />
        </button>
        <button type="button" aria-pressed={viewMode === "list"} aria-label="Список" use:tip={"Показывать списком"} on:click={() => onViewMode("list")}>
          <Icon name="list" size={15} />
        </button>
      </div>
    {/if}
    <button type="button" class="icon-btn bordered" disabled={scanning} aria-label="Обновить библиотеку" use:tip={"Обновить библиотеку: пересканировать хранилище"} on:click={onRescan}>
      <Icon name="rotate" size={16} />
    </button>
    <button type="button" class="icon-btn bordered" disabled={scanning} aria-label="Добавить папку с книгами" use:tip={"Импортировать все книги .fb2 и .epub из папки"} on:click={onAddFolder}>
      <Icon name="folder-plus" size={16} />
    </button>
    <button type="button" class="btn btn-primary" disabled={scanning} use:tip={"Добавить файлы .fb2 и .epub: они будут скопированы в библиотеку"} on:click={onAddFiles}>
      <Icon name="plus" size={16} />Добавить файлы…
    </button>
  </div>
</header>
