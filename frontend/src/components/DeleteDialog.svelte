<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import BookCover from "./BookCover.svelte";
  import { authorOf, formatLabels, hasFormat, plural, type DeleteChoice, type LibBook } from "../lib/library";

  export let books: LibBook[];
  export let busy: boolean;
  export let onCancel: () => void;
  export let onConfirm: (choice: DeleteChoice) => void;

  let mode: "all" | "formats" = "all";
  let pickFb2 = false;
  let pickEpub = false;

  $: fb2Count = books.filter((b) => hasFormat(b, "fb2")).length;
  $: epubCount = books.filter((b) => hasFormat(b, "epub")).length;
  $: kinds = [
    ...(pickFb2 && fb2Count > 0 ? ["fb2"] : []),
    ...(pickEpub && epubCount > 0 ? ["epub"] : []),
  ];
  $: canConfirm = mode === "all" || kinds.length > 0;

  function confirm(): void {
    if (busy || !canConfirm) return;
    onConfirm(mode === "all" ? { mode: "all", kinds: [] } : { mode: "formats", kinds });
  }

  function booksWord(n: number): string {
    return plural(n, ["книги", "книг", "книг"]);
  }
</script>

<div class="overlay">
  <button type="button" class="overlay-back" aria-label="Отмена" on:click={busy ? undefined : onCancel}></button>
  <div class="modal delete-modal" role="alertdialog" aria-modal="true" aria-label={mode === "all" ? "Удаление книг из библиотеки" : "Удаление файлов из книг"}>
    <div class="cm-head">
      <div class="cm-ico danger"><Icon name="trash" size={20} /></div>
      <div>
        <h2>{mode === "all"
          ? (books.length === 1 ? "Удалить книгу из библиотеки?" : "Удалить книги из библиотеки?")
          : (books.length === 1 ? "Удалить файлы книги?" : "Удалить файлы выбранных книг?")}</h2>
        <p>
          {#if mode === "all"}
            {#if books.length === 1}
              Папка книги (FB2, EPUB, metadata.opf, cover.jpg) будет удалена из библиотеки.
            {:else}
              Папки выбранных книг (FB2, EPUB, metadata.opf, cover.jpg) будут удалены из библиотеки.
            {/if}
            В Windows они перемещаются в корзину — книги можно восстановить.
          {:else}
            Выбранные файлы будут перемещены в корзину Windows, остальные форматы книг останутся на месте.
            Если у книги не останется ни FB2, ни EPUB, её папка и карточка тоже будут удалены.
          {/if}
          Оригиналы, из которых книги добавлялись, не затрагиваются.
        </p>
      </div>
    </div>
    <div class="cm-body">
      <div class="del-opts" role="radiogroup" aria-label="Что удалять">
        <label class="del-opt">
          <input type="radio" name="delMode" checked={mode === "all"} on:change={() => (mode = "all")} />
          <span>
            <b>Все файлы {books.length === 1 ? "книги" : "выбранных книг"}</b>
            <small>Папка книги целиком: FB2, EPUB, metadata.opf, cover.jpg</small>
          </span>
        </label>
        <label class="del-opt">
          <input
            type="radio"
            name="delMode"
            checked={mode === "formats"}
            disabled={fb2Count === 0 && epubCount === 0}
            on:change={() => (mode = "formats")}
          />
          <span>
            <b>Только выбранные типы файлов</b>
            <small>Остальные форматы и служебные файлы останутся в папке книги</small>
          </span>
        </label>
        {#if mode === "formats"}
          <div class="fmt-picks">
            <label class:off={fb2Count === 0}>
              <input type="checkbox" bind:checked={pickFb2} disabled={fb2Count === 0 || busy} />
              <span class="fmt fmt-fb2">FB2</span>
              <span class="pick-meta">есть у {fb2Count} {booksWord(fb2Count)}</span>
            </label>
            <label class:off={epubCount === 0}>
              <input type="checkbox" bind:checked={pickEpub} disabled={epubCount === 0 || busy} />
              <span class="fmt fmt-epub">EPUB</span>
              <span class="pick-meta">есть у {epubCount} {booksWord(epubCount)}</span>
            </label>
          </div>
        {/if}
      </div>
      {#each books as b (b.id)}
        <div class="cm-book">
          <div class="thumb"><BookCover entry={b} mini /></div>
          <div class="cb-txt">
            <div class="cb-title">{b.title}</div>
            <div class="cb-sub">{authorOf(b)}</div>
          </div>
          <span class="cb-state">{formatLabels(b).join(" + ") || "-"}</span>
        </div>
      {/each}
    </div>
    <div class="cm-foot">
      <button type="button" class="btn" disabled={busy} on:click={onCancel}>Отмена</button>
      <button type="button" class="btn btn-danger" disabled={busy || !canConfirm} on:click={confirm}>
        {#if busy}
          <span class="spinner" style="width:12px;height:12px"></span>Удаление…
        {:else}
          <Icon name="trash" size={15} />{mode === "all"
            ? `Удалить${books.length > 1 ? ` (${books.length})` : ""}`
            : `Удалить файлы${kinds.length === 1 ? ` (${kinds[0].toUpperCase()})` : ""}`}
        {/if}
      </button>
    </div>
  </div>
</div>

<style>
  .del-opts { display: flex; flex-direction: column; gap: 8px; margin-bottom: 12px; }
  .del-opt {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    padding: 9px 11px;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    cursor: pointer;
    font-size: 13px;
  }
  .del-opt input { margin-top: 2px; accent-color: var(--accent); flex: none; }
  .del-opt b { display: block; font-weight: 650; }
  .del-opt small { display: block; margin-top: 2px; color: var(--muted); font-size: 11.5px; line-height: 1.35; }
  .fmt-picks {
    display: flex;
    gap: 14px;
    flex-wrap: wrap;
    padding: 2px 4px 2px 12px;
  }
  .fmt-picks label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    cursor: pointer;
  }
  .fmt-picks label.off { opacity: .45; cursor: default; }
  .fmt-picks input { accent-color: var(--accent); }
  .pick-meta { color: var(--muted); font-size: 11.5px; }
</style>
