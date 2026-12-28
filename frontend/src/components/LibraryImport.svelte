<script lang="ts">
  import Icon from "../lib/Icon.svelte";
  import ThemeSeg from "./ThemeSeg.svelte";
  import type { Theme } from "../lib/theme";
  import type { ImportProgress } from "../lib/library";

  export let version: string;
  export let theme: Theme;
  export let progress: ImportProgress | null;
  export let onTheme: (t: Theme) => void;
  export let onCancel: () => void;

  $: total = progress?.total || 0;
  $: cur = progress?.done || 0;
  $: pct = total > 0 ? Math.min(100, Math.round((cur / total) * 100)) : 0;

  function statusLabel(s: string): string {
    switch (s) {
      case "added": return "добавлена";
      case "format": return "добавлен формат";
      case "skipped": return "дубликат — пропущена";
      case "error": return "ошибка";
      default: return s;
    }
  }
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
    <div class="scan-card">
      <div class="scan-glyph"><Icon name="folder-plus" size={28} /></div>
      <h2>Добавляю книги в библиотеку…</h2>
      <div class="progress"><i style="width: {pct}%"></i></div>
      <div class="scan-line">
        <span>{total > 0 ? `Обработано ${cur} из ${total}` : "Подготовка…"}</span>
        <span>{pct}%</span>
      </div>
      <div class="scan-file">{progress?.title || "…"}{#if progress?.status} · {statusLabel(progress.status)}{/if}</div>
      <button type="button" class="btn" on:click={onCancel}>Отменить</button>
    </div>
  </div>
  <div class="fs-foot">Файлы копируются в библиотеку и раскладываются по авторам — оригиналы не изменяются</div>
</section>
