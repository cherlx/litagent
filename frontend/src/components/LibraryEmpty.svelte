<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import { tip } from "../lib/tooltip";
  import type { Theme } from "../lib/theme";

  export let version: string;
  export let theme: Theme;
  export let busy: boolean;
  export let root = "";
  export let onTheme: (t: Theme) => void;
  export let onAddFiles: () => void;
  export let onAddFolder: () => void;
</script>

<section class="fullscreen">
  <div class="fs-top">
    <div class="brand">
      <span class="brand-mark"><Icon name="book" /></span>litagent
      {#if version}<span class="ver">{version}</span>{/if}
    </div>
    <ThemeSeg {theme} {onTheme} />
  </div>
  <div class="fs-main">
    <div class="fs-card">
      <div class="fs-glyph"><Icon name="library" size={32} /></div>
      <h1>Ваша библиотека</h1>
      <p class="lead">
        Добавьте книги FB2 и EPUB — litagent скопирует их в библиотеку и разложит по папкам авторов.
        Оригиналы останутся на месте.
      </p>
      <div class="fs-actions">
        <button type="button" class="btn btn-primary btn-lg" disabled={busy} use:tip={"Выбрать файлы .fb2 и .epub для добавления в библиотеку"} on:click={onAddFiles}>
          <Icon name="plus" size={18} />{busy ? "Открытие…" : "Добавить файлы…"}
        </button>
        <button type="button" class="btn btn-lg" disabled={busy} use:tip={"Импортировать все книги .fb2 и .epub из папки"} on:click={onAddFolder}>
          <Icon name="folder-plus" size={18} />Добавить папку…
        </button>
      </div>
      <p class="hint">или перетащите файлы и папки с книгами в окно</p>
      <ol class="fs-steps">
        <li><span class="n">1</span>Добавьте файлы или папку</li>
        <li><span class="n">2</span>Книги разложатся по авторам</li>
        <li><span class="n">3</span>Откройте в редакторе или конвертируйте в EPUB</li>
      </ol>
    </div>
  </div>
  <div class="fs-foot">
    {#if root}<span class="fs-root" use:tip={root}>Библиотека: {root}</span> · {/if}один .exe · книги хранятся в папке библиотеки
  </div>
</section>
