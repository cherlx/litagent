<script lang="ts">
  import type { main } from "../../wailsjs/go/models";
  import Icon from "../lib/Icon.svelte";
  import { tip } from "../lib/tooltip";

  export let coverInfo: main.CoverInfoView | null;
  export let genCoverUri: string;
  export let plateEnabled: boolean;
  export let loading: boolean;
  export let onGenerate: (reshuffle: boolean) => void;
  export let onTogglePlate: (enabled: boolean) => void;
  export let onToggleApply: () => void;
</script>

<section class="cover-view">
  <div class="cover-panel">
    <div class="cover-toolbar">
      <label class="switch" use:tip={"Показывать плашку с названием и автором на сгенерированной обложке"}>
        <input
          type="checkbox"
          checked={plateEnabled}
          on:change={(e) => onTogglePlate(e.currentTarget.checked)}
        />
        Добавить название на обложку
      </label>
      <button
        type="button"
        class="btn btn-sm"
        disabled={loading}
        use:tip={"Взять случайный шаблон из папки wallpaper и нарисовать обложку — она сразу пойдёт в книгу"}
        on:click={() => onGenerate(false)}
      >
        <Icon name="sparkles" size={14} />Сгенерировать
      </button>
      <button
        type="button"
        class="btn btn-sm"
        disabled={loading || !genCoverUri}
        use:tip={"Выбрать другой случайный шаблон"}
        on:click={() => onGenerate(true)}
      >
        <Icon name="rotate" size={14} />Другой шаблон
      </button>
      {#if genCoverUri}
        <label class="switch" use:tip={"Подставлять сгенерированную обложку при сборке EPUB"}>
          <input type="checkbox" checked={!!coverInfo?.applied} on:change={onToggleApply} />
          Использовать в EPUB
        </label>
      {/if}
      {#if coverInfo}
        <span class="cover-status">
          Шаблонов: {coverInfo.templateCount}{#if coverInfo.applied} · <b>✓ будет в книге</b>{/if}
        </span>
      {/if}
    </div>
    <p class="note">
      «Сгенерировать» сразу помечает обложку к сборке (галка «Использовать в EPUB» включена). Дальше — «Собрать EPUB…».
    </p>
    {#if coverInfo && coverInfo.templateCount === 0}
      <div class="cover-warn">
        В папке нет картинок. Положите изображения (.jpg/.png) в папку:<br />
        <code>{coverInfo.wallpaperDir}</code>
      </div>
    {/if}
    <div class="cover-grid">
      <figure class="cover-card">
        {#if coverInfo?.originalDataUri}
          <img class="cover-img" src={coverInfo.originalDataUri} alt="текущая обложка" />
        {:else}
          <div class="cover-placeholder">нет</div>
        {/if}
        <figcaption class="cover-cap">Текущая обложка</figcaption>
      </figure>
      <figure class="cover-card">
        {#if genCoverUri}
          <img class="cover-img" src={genCoverUri} alt="сгенерированная обложка" />
        {:else}
          <div class="cover-placeholder">нажмите «Сгенерировать»<br />— здесь появится обложка из шаблона</div>
        {/if}
        <figcaption class="cover-cap">Сгенерированная</figcaption>
      </figure>
    </div>
  </div>
</section>

<style>
  .cover-view { flex: 1; min-height: 0; overflow: auto; padding: 20px 24px 28px; }
  .cover-panel { max-width: 980px; margin: 0 auto; }
  .cover-toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    padding: 12px 14px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 12px;
  }
  .switch { display: inline-flex; align-items: center; gap: 7px; font-size: 13px; cursor: pointer; user-select: none; }
  .switch input { accent-color: var(--accent); width: 15px; height: 15px; margin: 0; cursor: pointer; flex: none; }
  .cover-status { margin-left: auto; color: var(--muted); font-size: 12.5px; }
  .cover-status b { color: var(--ok); font-weight: 600; }
  .note { color: var(--muted); font-size: 12.5px; line-height: 1.5; margin: 10px 2px 18px; }
  .cover-warn {
    margin: 0 0 16px;
    padding: 12px 14px;
    background: var(--warn-soft);
    border: 1px solid var(--border);
    border-radius: 10px;
    color: var(--warn);
    line-height: 1.6;
  }
  .cover-warn code { font-family: var(--mono); }
  .cover-grid { display: flex; gap: 32px; justify-content: center; flex-wrap: wrap; }
  .cover-card { display: flex; flex-direction: column; align-items: center; gap: 10px; margin: 0; }
  .cover-cap { color: var(--muted); font-size: 11.5px; letter-spacing: .06em; text-transform: uppercase; font-weight: 700; }
  .cover-img {
    width: 280px;
    max-width: 60vw;
    aspect-ratio: 5 / 8;
    object-fit: cover;
    border-radius: 10px;
    box-shadow: 0 12px 32px rgba(30, 20, 12, .22);
    background: var(--surface-2);
  }
  .cover-placeholder {
    width: 280px;
    max-width: 60vw;
    aspect-ratio: 5 / 8;
    border-radius: 10px;
    border: 1.5px dashed var(--border);
    background: var(--surface);
    display: grid;
    place-items: center;
    text-align: center;
    color: var(--muted);
    font-size: 13px;
    padding: 0 32px;
    line-height: 1.5;
  }
</style>
