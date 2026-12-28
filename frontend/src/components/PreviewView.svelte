<script lang="ts">
  import type { main } from "../../wailsjs/go/models";
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";

  export let previewPageCount: number;
  export let previewIndex: number;
  export let previewTitle: string;
  export let previewHtmlPage: string;
  export let previewJumpInput: string;
  export let previewToc: main.PreviewTOCEntryView[];
  export let onOpenPage: (n: number) => void;
  export let onPrev: () => void;
  export let onNext: () => void;
  export let onJump: () => void;
</script>

<section class="preview-view">
  <aside class="preview-side">
    <div class="side-head">
      <span>Оглавление</span>
      <span class="toc-count">{previewToc.length} глав</span>
    </div>
    <ul class="toc-list">
      {#each previewToc as e (e.page)}
        <li>
          <button
            type="button"
            class="toc-btn"
            class:active={e.page === previewIndex}
            style={`padding-left: ${10 + e.level * 16}px`}
            use:tip={`Открыть главу целиком: «${e.title}»`}
            on:click={() => onOpenPage(e.page)}
          >{e.title}</button>
        </li>
      {:else}
        <li class="empty-note">Оглавление пусто.</li>
      {/each}
    </ul>
  </aside>

  <div class="preview-stage">
    <div class="preview-bar">
      <button type="button" class="btn btn-sm" disabled={previewIndex <= 0} use:tip={"Предыдущая глава"} on:click={onPrev}>
        <Icon name="chev-left" size={14} />Пред.
      </button>
      <span class="page-ind">
        Стр.
        <input
          class="page-input"
          type="number"
          min="1"
          max={previewPageCount}
          bind:value={previewJumpInput}
          on:change={onJump}
          placeholder={String(previewIndex + 1)}
          aria-label="Номер страницы"
        />
        / {previewPageCount}
      </span>
      <button
        type="button"
        class="btn btn-sm"
        disabled={previewIndex >= previewPageCount - 1}
        use:tip={"Следующая глава"}
        on:click={onNext}
      >
        След.<Icon name="chev-right" size={14} />
      </button>
      {#if previewTitle}<span class="preview-chapter">{previewTitle}</span>{/if}
    </div>
    <div class="paper-scroll">
      <article class="paper">{@html previewHtmlPage}</article>
    </div>
  </div>
</section>

<style>
  .preview-view { flex: 1; min-height: 0; display: flex; gap: 20px; padding: 20px 24px 0; overflow: hidden; }
  .preview-side {
    width: 272px;
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
    margin-bottom: 20px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    overflow: hidden;
  }
  .side-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 12px 14px;
    border-bottom: 1px solid var(--border);
    font-weight: 700;
    font-size: 11.5px;
    letter-spacing: .06em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .toc-count { font-weight: 500; letter-spacing: 0; text-transform: none; }
  .toc-list { list-style: none; margin: 0; padding: 6px; overflow: auto; flex: 1; width: 100%; }
  .toc-btn {
    display: block;
    width: 100%;
    text-align: left;
    border: 0;
    background: transparent;
    border-radius: 8px;
    padding: 8px 10px;
    color: var(--text);
    font-size: 13px;
    line-height: 1.35;
  }
  .toc-btn:hover { background: var(--surface-2); color: var(--accent); }
  .toc-btn.active { background: var(--accent-soft); color: var(--accent); font-weight: 600; }
  .empty-note { padding: 14px 10px; color: var(--muted); font-size: 12.5px; }
  .preview-stage { flex: 1; min-width: 0; display: flex; flex-direction: column; min-height: 0; }
  .preview-bar { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; flex: none; }
  .page-ind { display: inline-flex; align-items: center; gap: 6px; color: var(--muted); font-size: 12.5px; }
  .page-input {
    width: 46px;
    height: 30px;
    text-align: center;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--surface);
    font-size: 12.5px;
  }
  .page-input:focus { outline: none; border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-ring); }
  .preview-chapter {
    margin-left: auto;
    color: var(--muted);
    font-size: 12.5px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 40%;
  }
  .paper-scroll { flex: 1; overflow: auto; min-height: 0; padding: 4px 4px 28px; }
  .paper {
    max-width: 740px;
    margin: 0 auto;
    padding: 44px 56px 52px;
    background: var(--paper);
    border: 1px solid var(--paper-border);
    border-radius: 14px;
    box-shadow: var(--shadow);
    font-family: var(--serif);
    font-size: 17px;
    line-height: 1.68;
    color: var(--text);
  }
  .paper :global(h2) {
    margin: 0 0 24px;
    font-size: 23px;
    font-weight: 700;
    line-height: 1.3;
    text-align: center;
    letter-spacing: -.01em;
  }
  .paper :global(h1),
  .paper :global(h3),
  .paper :global(h4) { text-align: center; }
  .paper :global(p) { margin: 0 0 .25em; text-indent: 1.5em; text-align: justify; hyphens: auto; }
  .paper :global(p:first-of-type) { text-indent: 0; }
  :global(.paper p:first-of-type::first-letter) {
    float: left;
    font-size: 3.1em;
    line-height: .9;
    font-weight: 700;
    color: var(--accent);
    padding: 3px 6px 0 0;
  }
  .paper :global(.v) { text-indent: 0; text-align: left; }
  .paper :global(.el) { height: .9em; }
  .paper :global(blockquote) { margin: 1em 2em; color: var(--muted); font-style: italic; }
  .paper :global(.author) { text-align: right; text-indent: 0; font-style: italic; }
  .paper :global(.sub) { text-align: center; text-indent: 0; font-weight: bold; }
  .paper :global(img) { max-width: 100%; height: auto; display: block; margin: 0 auto; }
  .paper :global(table) { margin: 0 auto; border-collapse: collapse; }
  .paper :global(td),
  .paper :global(th) { padding: 3px 8px; vertical-align: top; }
</style>
