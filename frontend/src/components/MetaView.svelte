<script lang="ts">
  import type { main } from "../../wailsjs/go/models";
  import { tip } from "../lib/tooltip";

  export let meta: main.MetaEdit | null;
  export let onSave: () => void;
  export let onCleanTitle: () => void;
</script>

<section class="meta-view">
  <div class="meta-card">
    {#if meta}
      <p class="meta-hint">Правки применяются при «Собрать EPUB». Серию оставьте пустой, чтобы её не было в списке читалки.</p>
      <div class="form-grid">
        <label class="field wide">
          <span>Название</span>
          <div class="row">
            <input bind:value={meta.title} on:change={onSave} />
            <button
              type="button"
              class="btn btn-sm"
              use:tip={"Убрать теги вроде [litres] из названия и сохранить"}
              on:click={onCleanTitle}
            >убрать теги</button>
          </div>
        </label>
        <label class="field wide">
          <span>Авторы (по одному в строке)</span>
          <textarea rows="2" bind:value={meta.authors} on:change={onSave}></textarea>
        </label>
        <label class="field wide">
          <span>Переводчики (по одному в строке)</span>
          <textarea rows="2" bind:value={meta.translators} on:change={onSave}></textarea>
        </label>
        <label class="field"><span>Язык</span><input bind:value={meta.lang} on:change={onSave} placeholder="ru" /></label>
        <label class="field"><span>Издатель</span><input bind:value={meta.publisher} on:change={onSave} /></label>
        <label class="field">
          <span>Серия</span>
          <input bind:value={meta.seriesName} on:change={onSave} placeholder="(пусто — без серии)" />
        </label>
        <label class="field"><span>№ в серии</span><input bind:value={meta.seriesNumber} on:change={onSave} /></label>
        <label class="field"><span>Дата / год</span><input bind:value={meta.date} on:change={onSave} /></label>
        <label class="field"><span>ISBN</span><input bind:value={meta.isbn} on:change={onSave} /></label>
        <label class="field wide">
          <span>Ключевые слова (через запятую)</span>
          <input bind:value={meta.keywords} on:change={onSave} />
        </label>
        <label class="field wide">
          <span>Аннотация</span>
          <textarea rows="5" bind:value={meta.annotation} on:change={onSave}></textarea>
        </label>
      </div>
    {:else}
      <p class="meta-hint">Загрузка метаданных…</p>
    {/if}
  </div>
</section>

<style>
  .meta-view { flex: 1; min-height: 0; overflow: auto; padding: 20px 24px 28px; }
  .meta-card {
    max-width: 920px;
    margin: 0 auto;
    padding: 22px 24px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 14px;
    box-shadow: var(--shadow);
  }
  .meta-hint { color: var(--muted); font-size: 12.5px; line-height: 1.5; margin: 0 0 18px; }
  .form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 14px 18px; }
  .field { display: flex; flex-direction: column; gap: 5px; font-size: 12.5px; font-weight: 600; color: var(--muted); }
  .field.wide { grid-column: 1 / -1; }
  .field input,
  .field textarea {
    padding: 8px 10px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    color: var(--text);
    font-size: 13.5px;
    font-weight: 400;
  }
  .field input:focus,
  .field textarea:focus { outline: none; border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-ring); }
  .field textarea { resize: vertical; line-height: 1.5; }
  .row { display: flex; gap: 8px; }
  .row input { flex: 1; min-width: 0; }
</style>
