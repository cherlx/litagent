<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import type { PaletteCommand } from "../lib/types";

  export let commands: PaletteCommand[];
  export let activeId: string | null;
  export let query: string;
  export let onQuery: (q: string) => void;
  export let onRun: (id: string) => void;
  export let onClose: () => void;

  function focus(node: HTMLElement) {
    node.focus();
  }
</script>

<div class="overlay">
  <button type="button" class="overlay-back" aria-label="Закрыть палитру команд" on:click={onClose}></button>
  <div class="modal" role="dialog" aria-modal="true" aria-label="Палитра команд">
    <div class="pal-input">
      <Icon name="search" />
      <input
        type="text"
        placeholder="Команда или раздел…"
        aria-label="Команда или раздел"
        autocomplete="off"
        spellcheck="false"
        value={query}
        on:input={(e) => onQuery(e.currentTarget.value)}
        use:focus
      />
      <kbd>Esc</kbd>
    </div>
    <ul class="pal-list">
      {#each commands as c (c.id)}
        <li>
          <button
            type="button"
            class="pal-item"
            class:active={c.enabled && c.id === activeId}
            class:disabled={!c.enabled}
            disabled={!c.enabled}
            on:click={() => onRun(c.id)}
          >
            <Icon name={c.icon} />
            <span>{c.title}</span>
            {#if c.hint}<span class="phint"><kbd>{c.hint}</kbd></span>{/if}
          </button>
        </li>
      {:else}
        <li class="pal-empty">Ничего не найдено</li>
      {/each}
    </ul>
    <div class="pal-foot">
      <span><kbd>↑</kbd> <kbd>↓</kbd> выбрать</span><span><kbd>Enter</kbd> выполнить</span>
    </div>
  </div>
</div>

<style>
  .pal-input {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 16px;
    border-bottom: 1px solid var(--border);
    color: var(--muted);
  }
  .pal-input input { flex: 1; min-width: 0; border: 0; background: transparent; font-size: 15px; outline: none; color: var(--text); }
  .pal-list { list-style: none; margin: 0; padding: 6px; max-height: 360px; overflow: auto; }
  .pal-item {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 9px 10px;
    border: 0;
    border-radius: 9px;
    background: transparent;
    font-size: 13.5px;
    text-align: left;
    color: var(--text);
  }
  .pal-item.active { background: var(--accent-soft); color: var(--accent); }
  .pal-item.disabled { opacity: .38; cursor: default; }
  .pal-item.disabled.active { background: transparent; color: var(--text); }
  .phint { margin-left: auto; color: var(--muted); font-size: 11.5px; }
  .pal-item.active .phint { color: inherit; }
  .pal-empty { padding: 22px; text-align: center; color: var(--muted); font-size: 13px; }
  .pal-foot { display: flex; gap: 14px; padding: 9px 14px; border-top: 1px solid var(--border); color: var(--muted); font-size: 11.5px; }
</style>
